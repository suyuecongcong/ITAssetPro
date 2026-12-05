package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type RequestAssetReturnInput struct {
	AssetID         int64
	DepartmentID    *int64
	Remark          string
	ResourceVersion string
}

type AssignAssetInput struct {
	AssetID         int64
	TargetUserID    int64
	DepartmentID    *int64
	Location        string
	Ownership       string
	Remark          string
	ResourceVersion string
}

type AssetActionResult struct {
	AssetID        int64
	AssetNo        string
	WorkflowID     string
	NewStatus      string
	ForcedRecall   bool
	OperationLogID int64
}

type ActionPreview struct {
	Action           string
	Title            string
	ResourceType     string
	ResourceID       string
	ResourceVersion  string
	NormalizedParams map[string]any
	Summary          map[string]any
}

// AssetActionAfterCommit must be invoked only after the transaction which
// produced it has committed successfully.
type AssetActionAfterCommit func()

type AssetActionService struct {
	DB                  *gorm.DB
	EnqueueNotification func(func())
}

func NewAssetActionService(db *gorm.DB) *AssetActionService {
	return &AssetActionService{DB: db}
}

type validatedReturnAction struct {
	asset              model.ITAsset
	departmentID       int64
	remark             string
	boundAllocationIDs []int64
	workflow           actionWorkflowShape
}

type validatedAssignAction struct {
	asset                   model.ITAsset
	targetUser              model.User
	previousResponsibleUser *model.User
	departmentID            int64
	departmentName          string
	location                string
	ownership               string
	remark                  string
	workflow                actionWorkflowShape
}

type assetActionValidationOptions struct {
	lockAsset              bool
	requireResourceVersion bool
}

type actionWorkflowShape struct {
	totalSteps  int
	pendingStep int
	firstRole   string
	pendingRole string
}

func (s *AssetActionService) PreviewReturn(ctx context.Context, actor ActorContext, input RequestAssetReturnInput) (ActionPreview, error) {
	db, err := s.actionDB(ctx, actor)
	if err != nil {
		return ActionPreview{}, err
	}
	validated, err := s.validateReturn(db, actor, input, assetActionValidationOptions{})
	if err != nil {
		return ActionPreview{}, err
	}
	return returnActionPreview(validated), nil
}

func (s *AssetActionService) RequestReturn(ctx context.Context, actor ActorContext, input RequestAssetReturnInput) (AssetActionResult, error) {
	return s.requestReturn(ctx, actor, input, true)
}

// RequestReturnTrustedHTTP preserves the legacy authenticated HTTP contract.
// AI/shared callers must use RequestReturn and provide the preview version.
func (s *AssetActionService) RequestReturnTrustedHTTP(ctx context.Context, actor ActorContext, input RequestAssetReturnInput) (AssetActionResult, error) {
	return s.requestReturn(ctx, actor, input, false)
}

func (s *AssetActionService) requestReturn(ctx context.Context, actor ActorContext, input RequestAssetReturnInput, requireResourceVersion bool) (AssetActionResult, error) {
	db, err := s.actionDB(ctx, actor)
	if err != nil {
		return AssetActionResult{}, err
	}
	var result AssetActionResult
	var afterCommit AssetActionAfterCommit
	err = db.Transaction(func(tx *gorm.DB) error {
		var txErr error
		result, afterCommit, txErr = s.requestReturnWithTx(ctx, tx, actor, input, requireResourceVersion)
		return txErr
	})
	if err != nil {
		return AssetActionResult{}, normalizeAssetActionError("request asset return", err)
	}
	if afterCommit != nil {
		afterCommit()
	}
	return result, nil
}

// RequestReturnWithTx performs all business writes on tx. The caller owns the
// transaction and must invoke the returned callback only after a successful commit.
func (s *AssetActionService) RequestReturnWithTx(ctx context.Context, tx *gorm.DB, actor ActorContext, input RequestAssetReturnInput) (AssetActionResult, AssetActionAfterCommit, error) {
	return s.requestReturnWithTx(ctx, tx, actor, input, true)
}

func (s *AssetActionService) requestReturnWithTx(ctx context.Context, tx *gorm.DB, actor ActorContext, input RequestAssetReturnInput, requireResourceVersion bool) (AssetActionResult, AssetActionAfterCommit, error) {
	if tx == nil {
		return AssetActionResult{}, nil, NewInvalidArgumentAIError(errors.New("transaction is required"))
	}
	if err := validateAssetActionActor(actor); err != nil {
		return AssetActionResult{}, nil, err
	}
	validated, err := s.validateReturn(tx.WithContext(nonNilContext(ctx)), actor, input, assetActionValidationOptions{
		lockAsset: true, requireResourceVersion: requireResourceVersion,
	})
	if err != nil {
		return AssetActionResult{}, nil, err
	}
	asset := validated.asset
	now := time.Now()
	asset.Status = model.ITAssetStatusPendingReturn
	asset.ReturnRequestedByID = asset.ResponsibleUserID
	asset.ReturnRequestRemark = validated.remark
	asset.ReturnRequestedAt = &now
	if saveErr := tx.WithContext(nonNilContext(ctx)).Save(&asset).Error; saveErr != nil {
		return AssetActionResult{}, nil, normalizeAssetActionError("save returned asset", saveErr)
	}
	flow := model.ITAssetFlow{
		ID: util.GenerateID(), AssetID: asset.ID, FlowType: model.ITFlowTypeReturn,
		FromUserID: asset.ResponsibleUserID, OperatorID: actor.UserID,
		Reason: "发起归还申请", Remark: validated.remark,
	}
	if createErr := tx.WithContext(nonNilContext(ctx)).Create(&flow).Error; createErr != nil {
		return AssetActionResult{}, nil, normalizeAssetActionError("create return flow", createErr)
	}
	workflowID, err := model.GenerateWorkflowID(tx.WithContext(nonNilContext(ctx)))
	if err != nil {
		return AssetActionResult{}, nil, normalizeAssetActionError("generate return workflow id", err)
	}
	workflow := model.WorkflowInstance{
		ID: workflowID, AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeReturn,
		BusinessID: asset.ID, CurrentStep: 1, CurrentRole: validated.workflow.firstRole,
		TotalSteps: validated.workflow.totalSteps, Status: model.WorkflowStatusPending, InitiatorID: *asset.ResponsibleUserID,
		FormData: model.FormData{
			"asset_id": asset.ID, "department_id": strconv.FormatInt(validated.departmentID, 10),
			"asset_no": asset.AssetNo, "remark": validated.remark,
			"return_operator_id":             actor.UserID,
			"bound_component_allocation_ids": validated.boundAllocationIDs,
		},
	}
	if createErr := tx.WithContext(nonNilContext(ctx)).Create(&workflow).Error; createErr != nil {
		return AssetActionResult{}, nil, normalizeAssetActionError("create return workflow", createErr)
	}
	stepTime := time.Now()
	step := model.WorkflowStep{
		ID: util.GenerateID(), InstanceID: workflow.ID, StepNo: 1, Role: validated.workflow.firstRole,
		HandlerID: &actor.UserID, Action: model.StepActionApprove, Comment: "提交归还申请", HandledAt: &stepTime,
		FormData: model.FormData{"remark": validated.remark},
	}
	if createErr := tx.WithContext(nonNilContext(ctx)).Create(&step).Error; createErr != nil {
		return AssetActionResult{}, nil, normalizeAssetActionError("create return workflow step", createErr)
	}
	workflow.CurrentStep = validated.workflow.pendingStep
	workflow.CurrentRole = validated.workflow.pendingRole
	if saveErr := tx.WithContext(nonNilContext(ctx)).Save(&workflow).Error; saveErr != nil {
		return AssetActionResult{}, nil, normalizeAssetActionError("advance return workflow", saveErr)
	}
	detail := map[string]any{
		"workflow_id": workflow.ID, "asset_id": asset.ID, "asset_no": asset.AssetNo,
		"remark": validated.remark, "new_status": asset.Status,
		"requester_id": *asset.ResponsibleUserID, "operator_id": actor.UserID,
	}
	logID, err := (&OperationLogWriter{DB: tx}).Write(ctx, actor, model.OpTypeAssetReturn, "workflow", workflow.ID,
		fmt.Sprintf("流程#%s", workflow.DisplayNo()),
		fmt.Sprintf("发起归还申请（流程#%s）：%s（备注：%s）", workflow.DisplayNo(), asset.AssetNo, validated.remark), detail)
	if err != nil {
		return AssetActionResult{}, nil, normalizeAssetActionError("write return operation log", err)
	}
	result := AssetActionResult{
		AssetID: asset.ID, AssetNo: asset.AssetNo, WorkflowID: workflow.ID,
		NewStatus: asset.Status, OperationLogID: logID,
	}
	afterCommit := func() {
		s.enqueueNotification(func() {
			if notifier := GetTodoNotifier(); notifier != nil {
				notifier.NotifyWorkflowAssigned(context.Background(), workflow.ID)
			}
		})
	}
	return result, afterCommit, nil
}

func (s *AssetActionService) PreviewAssign(ctx context.Context, actor ActorContext, input AssignAssetInput) (ActionPreview, error) {
	db, err := s.actionDB(ctx, actor)
	if err != nil {
		return ActionPreview{}, err
	}
	validated, err := s.validateAssign(db, actor, input, assetActionValidationOptions{})
	if err != nil {
		return ActionPreview{}, err
	}
	return assignActionPreview(validated), nil
}

func (s *AssetActionService) Assign(ctx context.Context, actor ActorContext, input AssignAssetInput) (AssetActionResult, error) {
	return s.assign(ctx, actor, input, true)
}

// AssignTrustedHTTP preserves the legacy authenticated HTTP contract. AI/shared
// callers must use Assign and provide the preview version.
func (s *AssetActionService) AssignTrustedHTTP(ctx context.Context, actor ActorContext, input AssignAssetInput) (AssetActionResult, error) {
	return s.assign(ctx, actor, input, false)
}

func (s *AssetActionService) assign(ctx context.Context, actor ActorContext, input AssignAssetInput, requireResourceVersion bool) (AssetActionResult, error) {
	db, err := s.actionDB(ctx, actor)
	if err != nil {
		return AssetActionResult{}, err
	}
	var result AssetActionResult
	var afterCommit AssetActionAfterCommit
	err = db.Transaction(func(tx *gorm.DB) error {
		var txErr error
		result, afterCommit, txErr = s.assignWithTx(ctx, tx, actor, input, requireResourceVersion)
		return txErr
	})
	if err != nil {
		return AssetActionResult{}, normalizeAssetActionError("assign asset", err)
	}
	if afterCommit != nil {
		afterCommit()
	}
	return result, nil
}

// AssignWithTx performs all business writes on tx. The caller owns the
// transaction and must invoke the returned callback only after a successful commit.
func (s *AssetActionService) AssignWithTx(ctx context.Context, tx *gorm.DB, actor ActorContext, input AssignAssetInput) (AssetActionResult, AssetActionAfterCommit, error) {
	return s.assignWithTx(ctx, tx, actor, input, true)
}

func (s *AssetActionService) assignWithTx(ctx context.Context, tx *gorm.DB, actor ActorContext, input AssignAssetInput, requireResourceVersion bool) (AssetActionResult, AssetActionAfterCommit, error) {
	if tx == nil {
		return AssetActionResult{}, nil, NewInvalidArgumentAIError(errors.New("transaction is required"))
	}
	if err := validateAssetActionActor(actor); err != nil {
		return AssetActionResult{}, nil, err
	}
	ctx = nonNilContext(ctx)
	validated, err := s.validateAssign(tx.WithContext(ctx), actor, input, assetActionValidationOptions{
		lockAsset: true, requireResourceVersion: requireResourceVersion,
	})
	if err != nil {
		return AssetActionResult{}, nil, err
	}
	asset := validated.asset
	originalStatus := asset.Status
	fromUserID := asset.ResponsibleUserID
	fromDeptID := asset.ResponsibleDepartmentID
	if asset.Status == model.ITAssetStatusInUse || asset.Status == model.ITAssetStatusPendingAccept {
		reason := "强制回收（重新分配）"
		remark := "资产被管理员强制回收以重新分配给其他用户"
		if asset.Status == model.ITAssetStatusPendingAccept {
			fromUserID = asset.PendingUserID
			fromDeptID = asset.PendingDepartmentID
			reason = "取消领用（重新分配）"
			remark = "资产待领用状态被重新分配，原领用记录取消"
		}
		recall := model.ITAssetFlow{
			ID: util.GenerateID(), AssetID: asset.ID, FlowType: model.ITFlowTypeReturn,
			FromUserID: fromUserID, FromDeptID: fromDeptID, OperatorID: actor.UserID,
			Reason: reason, Remark: remark,
		}
		if createErr := tx.WithContext(ctx).Create(&recall).Error; createErr != nil {
			return AssetActionResult{}, nil, normalizeAssetActionError("create assignment recall flow", createErr)
		}
		if asset.Status == model.ITAssetStatusPendingAccept {
			asset.PendingUserID = nil
			asset.PendingDepartmentID = nil
			asset.PendingLocation = ""
		} else {
			asset.ResponsibleUserID = nil
			asset.ResponsibleDepartmentID = nil
			asset.ReturnRequestedByID = nil
			asset.ReturnRequestRemark = ""
			asset.ReturnRequestedAt = nil
		}
	}
	asset.PendingUserID = &validated.targetUser.ID
	asset.PendingDepartmentID = &validated.departmentID
	asset.PendingLocation = validated.location
	asset.Status = model.ITAssetStatusPendingAccept
	asset.Ownership = validated.ownership
	if saveErr := tx.WithContext(ctx).Save(&asset).Error; saveErr != nil {
		return AssetActionResult{}, nil, normalizeAssetActionError("save assigned asset", saveErr)
	}
	if syncAssigneesErr := SyncPendingInventoryTaskAssigneesTx(tx.WithContext(ctx), asset.ID); syncAssigneesErr != nil {
		return AssetActionResult{}, nil, normalizeAssetActionError("sync inventory assignee", syncAssigneesErr)
	}
	outbound := model.ITAssetFlow{
		ID: util.GenerateID(), AssetID: asset.ID, FlowType: model.ITFlowTypeOutbound,
		FromUserID: fromUserID, ToUserID: &validated.targetUser.ID,
		FromDeptID: fromDeptID, ToDeptID: &validated.departmentID,
		OperatorID: actor.UserID, Reason: "发起资产分配", Remark: validated.remark,
	}
	if createErr := tx.WithContext(ctx).Create(&outbound).Error; createErr != nil {
		return AssetActionResult{}, nil, normalizeAssetActionError("create assignment flow", createErr)
	}
	workflow, created, err := upsertReceiveWorkflow(ctx, tx, actor, asset, validated)
	if err != nil {
		return AssetActionResult{}, nil, err
	}
	if created && validated.workflow.pendingStep > 1 {
		now := time.Now()
		step := model.WorkflowStep{
			ID: util.GenerateID(), InstanceID: workflow.ID, StepNo: 1,
			Role: operationLogActorRole(actor), HandlerID: &actor.UserID,
			Action: model.StepActionApprove, Comment: "发起资产分配", HandledAt: &now,
		}
		if createErr := tx.WithContext(ctx).Create(&step).Error; createErr != nil {
			return AssetActionResult{}, nil, normalizeAssetActionError("create assignment workflow step", createErr)
		}
	}
	targetName := strings.TrimSpace(validated.targetUser.RealName)
	if targetName == "" {
		targetName = strings.TrimSpace(validated.targetUser.Username)
	}
	detail := map[string]any{
		"workflow_id": workflow.ID, "asset_id": asset.ID, "asset_no": asset.AssetNo,
		"to_user_id":       validated.targetUser.ID,
		"to_user":          map[string]any{"id": validated.targetUser.ID, "username": validated.targetUser.Username, "real_name": validated.targetUser.RealName},
		"to_department_id": validated.departmentID, "to_department_name": validated.departmentName, "location": validated.location,
		"remark": validated.remark, "forced_recall": originalStatus == model.ITAssetStatusInUse,
		"original_status": originalStatus, "previous_responsible_user_id": fromUserID,
		"previous_responsible_user": actionAuditUser(validated.previousResponsibleUser),
		"previous_department_id":    fromDeptID, "new_status": asset.Status, "operator_id": actor.UserID,
	}
	logID, err := (&OperationLogWriter{DB: tx}).Write(ctx, actor, model.OpTypeAssetAllocate, "workflow", workflow.ID,
		fmt.Sprintf("流程#%s", workflow.ID), fmt.Sprintf("发起资产分配：%s -> %s（位置：%s）", asset.AssetNo, targetName, validated.location), detail)
	if err != nil {
		return AssetActionResult{}, nil, normalizeAssetActionError("write assignment operation log", err)
	}
	result := AssetActionResult{
		AssetID: asset.ID, AssetNo: asset.AssetNo, WorkflowID: workflow.ID,
		NewStatus: asset.Status, ForcedRecall: originalStatus == model.ITAssetStatusInUse, OperationLogID: logID,
	}
	notifyAsset := asset
	notifyAsset.ResponsibleUserID = &validated.targetUser.ID
	afterCommit := func() {
		s.enqueueNotification(func() {
			if notifier := GetTodoNotifier(); notifier != nil {
				notifier.NotifyWorkflowAssigned(context.Background(), workflow.ID)
				notifier.NotifyAssetAssigned(context.Background(), &notifyAsset, workflow.ID)
			}
		})
	}
	return result, afterCommit, nil
}

func (s *AssetActionService) actionDB(ctx context.Context, actor ActorContext) (*gorm.DB, error) {
	if s == nil || s.DB == nil {
		return nil, NewDependencyBadGatewayAIError(errors.New("asset action database is unavailable"))
	}
	if err := validateAssetActionActor(actor); err != nil {
		return nil, err
	}
	return s.DB.WithContext(nonNilContext(ctx)), nil
}

func (s *AssetActionService) enqueueNotification(fn func()) {
	if s != nil && s.EnqueueNotification != nil {
		s.EnqueueNotification(fn)
		return
	}
	EnqueueNotify(fn)
}

func validateAssetActionActor(actor ActorContext) error {
	if actor.UserID <= 0 || actor.AuthenticatedAt.IsZero() {
		return NewUnauthenticatedAIError(errors.New("active authenticated actor is required"))
	}
	return nil
}

func (s *AssetActionService) validateReturn(db *gorm.DB, actor ActorContext, input RequestAssetReturnInput, options assetActionValidationOptions) (validatedReturnAction, error) {
	if input.AssetID <= 0 {
		return validatedReturnAction{}, NewInvalidArgumentAIError(errors.New("asset id must be positive"))
	}
	var asset model.ITAsset
	assetQuery := db.Preload("ResponsibleUser")
	if options.lockAsset {
		assetQuery = assetQuery.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	if err := assetQuery.First(&asset, input.AssetID).Error; err != nil {
		return validatedReturnAction{}, assetActionLoadError("load return asset", err)
	}
	if err := validateAssetResourceVersion(asset, input.ResourceVersion, options.requireResourceVersion); err != nil {
		return validatedReturnAction{}, err
	}
	if asset.Status != model.ITAssetStatusInUse {
		return validatedReturnAction{}, NewConflictAIError(errors.New("仅在用资产可申请归还"))
	}
	if asset.ResponsibleUserID == nil || *asset.ResponsibleUserID != actor.UserID {
		if err := authorizeDepartedOwnerReturn(db, actor, asset); err != nil {
			return validatedReturnAction{}, err
		}
	}
	workflow, err := loadActionWorkflowShape(db, model.BusinessTypeReturn, model.RoleEmployee, model.RoleITEngineer)
	if err != nil {
		return validatedReturnAction{}, err
	}
	departmentID, err := resolveReturnDepartmentID(db, *asset.ResponsibleUserID, asset.ResponsibleDepartmentID, input.DepartmentID)
	if err != nil {
		return validatedReturnAction{}, err
	}
	components, err := NewGeneralInventoryService(db).ListITBoundComponents(asset.ID)
	if err != nil {
		return validatedReturnAction{}, normalizeAssetActionError("load bound components", err)
	}
	boundIDs := make([]int64, 0, len(components))
	for _, component := range components {
		boundIDs = append(boundIDs, component.ID)
	}
	return validatedReturnAction{
		asset: asset, departmentID: departmentID, remark: strings.TrimSpace(input.Remark),
		boundAllocationIDs: boundIDs, workflow: workflow,
	}, nil
}

func (s *AssetActionService) validateAssign(db *gorm.DB, actor ActorContext, input AssignAssetInput, options assetActionValidationOptions) (validatedAssignAction, error) {
	allowed, err := actorCanAssignAsset(db, actor)
	if err != nil {
		return validatedAssignAction{}, err
	}
	if !allowed {
		return validatedAssignAction{}, NewForbiddenAIError(errors.New("无权限分配资产"))
	}
	if input.AssetID <= 0 || input.TargetUserID <= 0 {
		return validatedAssignAction{}, NewInvalidArgumentAIError(errors.New("asset and target user are required"))
	}
	location := strings.TrimSpace(input.Location)
	if location == "" {
		return validatedAssignAction{}, NewInvalidArgumentAIError(errors.New("请填写存放位置"))
	}
	var asset model.ITAsset
	assetQuery := db
	if options.lockAsset {
		assetQuery = assetQuery.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	if firstErr := assetQuery.First(&asset, input.AssetID).Error; firstErr != nil {
		return validatedAssignAction{}, assetActionLoadError("load assignment asset", firstErr)
	}
	if resourceVersionErr := validateAssetResourceVersion(asset, input.ResourceVersion, options.requireResourceVersion); resourceVersionErr != nil {
		return validatedAssignAction{}, resourceVersionErr
	}
	previousResponsibleUser, err := loadPreviousActionResponsibleUser(db, asset)
	if err != nil {
		return validatedAssignAction{}, err
	}
	switch asset.Status {
	case model.ITAssetStatusScrapped, model.ITAssetStatusDisposed:
		return validatedAssignAction{}, NewConflictAIError(errors.New("已报废的资产不能分配"))
	case model.ITAssetStatusMaintenance:
		return validatedAssignAction{}, NewConflictAIError(errors.New("维修中的资产不能分配，请先完成维修"))
	case model.ITAssetStatusPendingReturn:
		return validatedAssignAction{}, NewConflictAIError(errors.New("资产正在回收流程中，请先完成回收后再分配"))
	}
	var returnWorkflow model.WorkflowInstance
	err = db.Select("id").Where("business_type = ? AND business_id = ? AND status = ?", model.BusinessTypeReturn, asset.ID, model.WorkflowStatusPending).Order("created_at ASC").First(&returnWorkflow).Error
	if err == nil {
		return validatedAssignAction{}, NewConflictAIError(fmt.Errorf("资产存在进行中的回收流程 %s，请先处理后再分配", returnWorkflow.ID))
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return validatedAssignAction{}, normalizeAssetActionError("check pending return workflow", err)
	}
	var target model.User
	if firstErr := db.First(&target, input.TargetUserID).Error; firstErr != nil {
		if errors.Is(firstErr, gorm.ErrRecordNotFound) {
			return validatedAssignAction{}, NewInvalidArgumentAIError(errors.New("指定的用户不存在"))
		}
		return validatedAssignAction{}, normalizeAssetActionError("load assignment target", firstErr)
	}
	if !target.IsActive() {
		return validatedAssignAction{}, NewConflictAIError(errors.New("指定的用户已停用"))
	}
	if target.WeComDepartedAt != nil {
		return validatedAssignAction{}, NewConflictAIError(errors.New("指定的用户已离职，请选择在职员工"))
	}
	departmentID, err := resolveAssignmentDepartmentID(db, target, input.DepartmentID, actor)
	if err != nil {
		return validatedAssignAction{}, err
	}
	var department model.Department
	if firstErr := db.Select("id", "name").First(&department, departmentID).Error; firstErr != nil {
		return validatedAssignAction{}, assetActionLoadError("load assignment department", firstErr)
	}
	hasPositionManager, isPositionManager, err := AssetAssignmentPositionAuthority(db, asset.Location, actor.UserID)
	if err != nil {
		return validatedAssignAction{}, normalizeAssetActionError("resolve asset position manager", err)
	}
	if !actor.GlobalDepartmentScope && hasPositionManager && !isPositionManager {
		return validatedAssignAction{}, NewForbiddenAIError(errors.New("仅允许操作自己负责存放位置的资产"))
	}
	if !actor.GlobalDepartmentScope && !hasPositionManager {
		if len(actor.DepartmentScopes) == 0 || !containsActionID(actor.DepartmentScopes, departmentID) {
			return validatedAssignAction{}, NewForbiddenAIError(errors.New("仅可选择被管理部门范围内的目标用户"))
		}
		belongs, belongsErr := userBelongsToActionDepartments(db, target.ID, target.DepartmentID, actor.DepartmentScopes)
		if belongsErr != nil {
			return validatedAssignAction{}, normalizeAssetActionError("authorize target department scope", belongsErr)
		}
		if !belongs {
			return validatedAssignAction{}, NewForbiddenAIError(errors.New("仅可选择被管理部门范围内的目标用户"))
		}
		companyWide, scopeErr := actorDepartmentScopeIsCompanyWide(db, actor.DepartmentScopes)
		if scopeErr != nil {
			return validatedAssignAction{}, normalizeAssetActionError("load actor department scope", scopeErr)
		}
		if !companyWide {
			inScope, scopeErr := assetInActionDepartmentScope(db, asset, actor.DepartmentScopes)
			if scopeErr != nil {
				return validatedAssignAction{}, normalizeAssetActionError("authorize asset department scope", scopeErr)
			}
			if !inScope {
				return validatedAssignAction{}, NewForbiddenAIError(errors.New("仅允许操作被管理部门人员资产"))
			}
		}
	}
	if !actor.GlobalLocationScope && !actionLocationMatches(location, actor.LocationScopes) {
		return validatedAssignAction{}, NewForbiddenAIError(errors.New("仅允许选择自己负责的存放位置"))
	}
	workflow, err := loadActionWorkflowShape(db, model.BusinessTypeAssetReceive, model.RoleAssetAdmin, model.RoleEmployee)
	if err != nil {
		return validatedAssignAction{}, err
	}
	return validatedAssignAction{
		asset: asset, targetUser: target, previousResponsibleUser: previousResponsibleUser,
		departmentID: departmentID, departmentName: strings.TrimSpace(department.Name), location: location,
		ownership: normalizeAssetOwnership(input.Ownership), remark: strings.TrimSpace(input.Remark), workflow: workflow,
	}, nil
}

// AssetAssignmentPositionAuthority resolves the active managers of an asset's current position.
func AssetAssignmentPositionAuthority(db *gorm.DB, location string, userID int64) (hasManager, isManager bool, err error) {
	for _, role := range []string{model.RoleAssetAdmin, model.RoleITEngineer} {
		ids, _, resolveErr := model.ResolveLocationRoleUserIDsWithDB(db, location, role)
		if resolveErr != nil {
			return false, false, resolveErr
		}
		if len(ids) > 0 {
			hasManager = true
		}
		for _, id := range ids {
			if id == userID {
				isManager = true
			}
		}
	}
	return hasManager, isManager, nil
}

func returnActionPreview(validated validatedReturnAction) ActionPreview {
	responsibleUser := map[string]any{}
	if validated.asset.ResponsibleUser != nil {
		responsibleUser = map[string]any{
			"id":       strconv.FormatInt(validated.asset.ResponsibleUser.ID, 10),
			"username": validated.asset.ResponsibleUser.Username,
			"name":     actionUserName(*validated.asset.ResponsibleUser),
		}
	}
	return ActionPreview{
		Action: "asset.return.request", Title: "申请归还资产", ResourceType: "it_asset",
		ResourceID: strconv.FormatInt(validated.asset.ID, 10), ResourceVersion: actionAssetVersion(validated.asset),
		NormalizedParams: map[string]any{
			"asset_id": strconv.FormatInt(validated.asset.ID, 10), "department_id": strconv.FormatInt(validated.departmentID, 10), "remark": validated.remark,
		},
		Summary: map[string]any{
			"asset_no": validated.asset.AssetNo, "asset_name": validated.asset.Name,
			"department_id": strconv.FormatInt(validated.departmentID, 10), "remark": validated.remark,
			"current_status": validated.asset.Status, "responsible_user": responsibleUser,
			"workflow": actionWorkflowPreview(model.BusinessTypeReturn, validated.workflow),
		},
	}
}

func assignActionPreview(validated validatedAssignAction) ActionPreview {
	return ActionPreview{
		Action: "asset.assign", Title: "分配资产", ResourceType: "it_asset",
		ResourceID: strconv.FormatInt(validated.asset.ID, 10), ResourceVersion: actionAssetVersion(validated.asset),
		NormalizedParams: map[string]any{
			"asset_id": strconv.FormatInt(validated.asset.ID, 10), "target_user_id": strconv.FormatInt(validated.targetUser.ID, 10),
			"department_id": strconv.FormatInt(validated.departmentID, 10), "location": validated.location,
			"ownership": validated.ownership, "remark": validated.remark,
		},
		Summary: map[string]any{
			"asset_no": validated.asset.AssetNo, "asset_name": validated.asset.Name,
			"target_user_id": strconv.FormatInt(validated.targetUser.ID, 10), "target_user_name": actionUserName(validated.targetUser),
			"department_id": strconv.FormatInt(validated.departmentID, 10), "department_name": validated.departmentName, "location": validated.location,
			"ownership": validated.ownership, "remark": validated.remark,
			"current_status": validated.asset.Status, "forced_recall": validated.asset.Status == model.ITAssetStatusInUse,
			"workflow": actionWorkflowPreview(model.BusinessTypeAssetReceive, validated.workflow),
		},
	}
}

func actionWorkflowPreview(businessType string, workflow actionWorkflowShape) map[string]any {
	return map[string]any{
		"business_type": businessType,
		"total_steps":   workflow.totalSteps,
		"pending_step":  workflow.pendingStep,
		"pending_role":  workflow.pendingRole,
	}
}

func actionAuditUser(user *model.User) any {
	if user == nil {
		return map[string]any{}
	}
	return map[string]any{"id": user.ID, "username": user.Username, "real_name": user.RealName}
}

func loadPreviousActionResponsibleUser(db *gorm.DB, asset model.ITAsset) (*model.User, error) {
	userID := asset.ResponsibleUserID
	if asset.Status == model.ITAssetStatusPendingAccept {
		userID = asset.PendingUserID
	}
	if userID == nil || *userID <= 0 {
		return nil, nil
	}
	var user model.User
	if err := db.Unscoped().First(&user, *userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, normalizeAssetActionError("load previous responsible user", err)
	}
	return &user, nil
}

func upsertReceiveWorkflow(ctx context.Context, tx *gorm.DB, actor ActorContext, asset model.ITAsset, validated validatedAssignAction) (model.WorkflowInstance, bool, error) {
	var workflow model.WorkflowInstance
	err := tx.WithContext(ctx).Where("business_type = ? AND business_id = ? AND status = ?", model.BusinessTypeAssetReceive, asset.ID, model.WorkflowStatusPending).Order("updated_at DESC").First(&workflow).Error
	created := false
	if errors.Is(err, gorm.ErrRecordNotFound) {
		id, idErr := model.GenerateWorkflowID(tx.WithContext(ctx))
		if idErr != nil {
			return workflow, false, normalizeAssetActionError("generate assignment workflow id", idErr)
		}
		workflow = model.WorkflowInstance{ID: id, CurrentStep: validated.workflow.pendingStep, TotalSteps: validated.workflow.totalSteps, CurrentRole: validated.workflow.pendingRole}
		created = true
	} else if err != nil {
		return workflow, false, normalizeAssetActionError("load assignment workflow", err)
	}
	workflow.AssetType = model.AssetTypeIT
	workflow.BusinessType = model.BusinessTypeAssetReceive
	workflow.BusinessID = asset.ID
	workflow.Status = model.WorkflowStatusPending
	workflow.InitiatorID = actor.UserID
	workflow.FormData = model.FormData{
		"asset_id": asset.ID, "asset_no": asset.AssetNo, "asset_name": asset.Name,
		"asset_model": asset.Model, "asset_brand": asset.Brand, "asset_sn": asset.SN,
		"asset_category": asset.Category, "asset_location": asset.Location,
		"pending_user_id": validated.targetUser.ID, "pending_department": validated.departmentID,
		"pending_location": validated.location, "asset_ownership": validated.ownership,
		"asset_list": []map[string]any{{
			"name": asset.Name, "category": asset.Category, "quantity": 1,
			"price": asset.PurchasePrice, "brand": asset.Brand, "model": asset.Model,
			"sn": asset.SN, "location": validated.location,
		}},
	}
	if err := tx.WithContext(ctx).Save(&workflow).Error; err != nil {
		return workflow, false, normalizeAssetActionError("save assignment workflow", err)
	}
	return workflow, created, nil
}

func loadActionWorkflowShape(db *gorm.DB, businessType, defaultFirstRole, defaultPendingRole string) (actionWorkflowShape, error) {
	shape := actionWorkflowShape{totalSteps: 2, pendingStep: 2, firstRole: defaultFirstRole, pendingRole: defaultPendingRole}
	var template model.WorkflowTemplate
	err := db.Where("asset_type = ? AND business_type = ?", model.AssetTypeIT, businessType).First(&template).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return shape, nil
	}
	if err != nil {
		return shape, normalizeAssetActionError("load workflow template", err)
	}
	if !template.Enabled {
		return shape, NewConflictAIError(fmt.Errorf("%s已停用，不能发起新流程", template.Name))
	}
	if err := model.ValidateWorkflowTemplateSteps(template.Steps); err != nil {
		return shape, NewConflictAIError(err)
	}
	shape.totalSteps = len(template.Steps)
	shape.pendingStep = 2
	if shape.totalSteps < 2 {
		shape.pendingStep = 1
	}
	shape.firstRole = strings.TrimSpace(template.Steps[0].Role)
	shape.pendingRole = shape.firstRole
	for _, step := range template.Steps {
		if step.StepNo == shape.pendingStep {
			shape.pendingRole = strings.TrimSpace(step.Role)
			break
		}
	}
	return shape, nil
}

func resolveReturnDepartmentID(db *gorm.DB, userID int64, assetDepartmentID, requested *int64) (int64, error) {
	userDepartments, primary, err := loadActionUserDepartments(db, userID)
	if err != nil {
		return 0, normalizeAssetActionError("load return departments", err)
	}
	if requested != nil && *requested > 0 && containsActionID(userDepartments, *requested) {
		return *requested, nil
	}
	if assetDepartmentID != nil && *assetDepartmentID > 0 {
		return *assetDepartmentID, nil
	}
	return primary, nil
}

func resolveAssignmentDepartmentID(db *gorm.DB, target model.User, requested *int64, actor ActorContext) (int64, error) {
	departments, primary, err := loadActionUserDepartments(db, target.ID)
	if err != nil {
		return 0, normalizeAssetActionError("load target departments", err)
	}
	if requested != nil && *requested > 0 {
		if !containsActionID(departments, *requested) {
			return 0, NewForbiddenAIError(errors.New("目标部门不属于指定用户"))
		}
		return *requested, nil
	}
	if primary > 0 && (actor.GlobalDepartmentScope || containsActionID(actor.DepartmentScopes, primary)) {
		return primary, nil
	}
	for _, departmentID := range departments {
		if actor.GlobalDepartmentScope || containsActionID(actor.DepartmentScopes, departmentID) {
			return departmentID, nil
		}
	}
	if primary > 0 {
		return primary, nil
	}
	return 0, NewConflictAIError(errors.New("该用户未分配部门，请先在用户管理中同步企业微信数据"))
}

func loadActionUserDepartments(db *gorm.DB, userID int64) ([]int64, int64, error) {
	var user model.User
	if err := db.Select("id", "department_id").First(&user, userID).Error; err != nil {
		return nil, 0, err
	}
	set := map[int64]struct{}{}
	primary := int64(0)
	if user.DepartmentID != nil && *user.DepartmentID > 0 {
		primary = *user.DepartmentID
		set[primary] = struct{}{}
	}
	var assigned []int64
	if err := db.Model(&model.UserDepartmentAssignment{}).Where("user_id = ?", userID).Pluck("department_id", &assigned).Error; err != nil {
		return nil, 0, err
	}
	for _, id := range assigned {
		if id > 0 {
			set[id] = struct{}{}
		}
	}
	result := make([]int64, 0, len(set))
	for id := range set {
		result = append(result, id)
	}
	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result, primary, nil
}

func actorCanAssignAsset(db *gorm.DB, actor ActorContext) (bool, error) {
	allowed := map[string]bool{
		model.RoleAdmin: true, model.RoleAssetAdmin: true, model.RoleITEngineer: true, "scoped_it_engineer": true,
	}
	var setting model.AppSetting
	err := db.Where("key = ?", "permission.assign_roles").First(&setting).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return false, normalizeAssetActionError("load assignment permission config", err)
	}
	if err == nil {
		parsed, decodeErr := decodeStringList(setting.Value)
		if decodeErr != nil {
			return false, NewDependencyBadGatewayAIError(errors.New("assignment permission configuration is invalid"))
		}
		allowed = map[string]bool{}
		for _, role := range parsed {
			allowed[role] = true
		}
	}
	for _, role := range actor.EffectiveRoles {
		if allowed[role] {
			return true, nil
		}
	}
	return actor.ScopedITEngineer && allowed["scoped_it_engineer"], nil
}

func userBelongsToActionDepartments(db *gorm.DB, userID int64, primary *int64, departments []int64) (bool, error) {
	if primary != nil && containsActionID(departments, *primary) {
		return true, nil
	}
	var count int64
	if err := db.Model(&model.UserDepartmentAssignment{}).Where("user_id = ? AND department_id IN ?", userID, departments).Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

func actorDepartmentScopeIsCompanyWide(db *gorm.DB, departments []int64) (bool, error) {
	var count int64
	err := db.Model(&model.Department{}).Where("id IN ? AND (parent_id IS NULL OR parent_id = 0)", departments).Count(&count).Error
	return count > 0, err
}

func assetInActionDepartmentScope(db *gorm.DB, asset model.ITAsset, departments []int64) (bool, error) {
	if asset.ResponsibleDepartmentID != nil && containsActionID(departments, *asset.ResponsibleDepartmentID) {
		return true, nil
	}
	if asset.PendingDepartmentID != nil && containsActionID(departments, *asset.PendingDepartmentID) {
		return true, nil
	}
	users := make([]int64, 0, 2)
	if asset.ResponsibleUserID != nil {
		users = append(users, *asset.ResponsibleUserID)
	}
	if asset.PendingUserID != nil {
		users = append(users, *asset.PendingUserID)
	}
	if len(users) == 0 {
		return false, nil
	}
	var primaryCount int64
	if err := db.Model(&model.User{}).Where("id IN ? AND department_id IN ?", users, departments).Count(&primaryCount).Error; err != nil {
		return false, err
	}
	if primaryCount > 0 {
		return true, nil
	}
	var assignedCount int64
	if err := db.Model(&model.UserDepartmentAssignment{}).Where("user_id IN ? AND department_id IN ?", users, departments).Count(&assignedCount).Error; err != nil {
		return false, err
	}
	return assignedCount > 0, nil
}

func actionLocationMatches(location string, scopes []model.LocationAccessScope) bool {
	location = strings.ToLower(strings.TrimSpace(location))
	for _, scope := range scopes {
		name := strings.ToLower(strings.TrimSpace(scope.Name))
		if name == "" || (location != name && !strings.HasPrefix(location, name+"-")) {
			continue
		}
		excluded := false
		for _, child := range scope.Exclude {
			child = strings.ToLower(strings.TrimSpace(child))
			if child != "" && (location == child || strings.HasPrefix(location, child+"-")) {
				excluded = true
				break
			}
		}
		if !excluded {
			return true
		}
	}
	return false
}

func validateAssetResourceVersion(asset model.ITAsset, expected string, required bool) error {
	expected = strings.TrimSpace(expected)
	if required && expected == "" {
		return NewInvalidArgumentAIError(errors.New("asset resource version is required"))
	}
	if expected != "" && expected != actionAssetVersion(asset) {
		return NewConflictAIError(errors.New("asset resource version changed"))
	}
	return nil
}

func actionAssetVersion(asset model.ITAsset) string {
	return fmt.Sprintf("%d:%s", asset.ID, asset.UpdatedAt.UTC().Format(time.RFC3339Nano))
}

func normalizeAssetOwnership(value string) string {
	if strings.EqualFold(strings.TrimSpace(value), model.ITAssetOwnershipPersonal) {
		return model.ITAssetOwnershipPersonal
	}
	return model.ITAssetOwnershipPublic
}

func actionUserName(user model.User) string {
	if name := strings.TrimSpace(user.RealName); name != "" {
		return name
	}
	return strings.TrimSpace(user.Username)
}

func containsActionID(values []int64, target int64) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func nonNilContext(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return ctx
}

func assetActionLoadError(operation string, err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return NewNotFoundAIError(fmt.Errorf("%s: %w", operation, err))
	}
	return normalizeAssetActionError(operation, err)
}

func normalizeAssetActionError(operation string, err error) error {
	if err == nil {
		return nil
	}
	var aiErr *AIError
	if errors.As(err, &aiErr) {
		return err
	}
	return NewDependencyBadGatewayAIError(fmt.Errorf("%s: %w", operation, err))
}

// authorizeDepartedOwnerReturn permits a manager to start the existing recovery
// workflow for a confirmed departed owner, retaining both owner and operator audit.
func authorizeDepartedOwnerReturn(db *gorm.DB, actor ActorContext, asset model.ITAsset) error {
	denied := func() error {
		return NewForbiddenAIError(errors.New("仅当前责任人或有管理权限的离职设备处理人可以申请归还"))
	}
	if asset.ResponsibleUserID == nil || asset.ResponsibleUser == nil || asset.ResponsibleUser.WeComDepartedAt == nil {
		return denied()
	}
	roleAllowed := false
	for _, role := range actor.EffectiveRoles {
		if role == model.RoleAdmin || role == model.RoleAssetAdmin || role == model.RoleITEngineer {
			roleAllowed = true
		}
	}
	if !roleAllowed {
		return denied()
	}
	if !actor.GlobalDepartmentScope {
		companyWide, err := actorDepartmentScopeIsCompanyWide(db, actor.DepartmentScopes)
		if err != nil {
			return normalizeAssetActionError("check recovery scope", err)
		}
		inScope, err := assetInActionDepartmentScope(db, asset, actor.DepartmentScopes)
		if err != nil {
			return normalizeAssetActionError("check recovery asset scope", err)
		}
		if !companyWide && !inScope {
			return denied()
		}
	}
	if !actor.GlobalLocationScope && !actionLocationMatches(asset.Location, actor.LocationScopes) {
		return denied()
	}
	return nil
}
