package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"ITAssetPro/internal/license"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type WorkflowActionInput struct {
	WorkflowID      string
	Action          string
	Comment         string
	FormData        model.FormData
	ResourceVersion string
}

type WorkflowActionResult struct {
	WorkflowID     string
	DisplayNo      string
	Status         string
	CurrentStep    int
	StepID         int64
	OperationLogID int64
}

type WorkflowActionAfterCommit func()

const (
	WorkflowActionNotificationAssetAssigned     = "asset_assigned"
	WorkflowActionNotificationWorkflowAssigned  = "workflow_assigned"
	WorkflowActionNotificationPurchaseCompleted = "purchase_completed"
	WorkflowActionNotificationTransferCompleted = "transfer_completed"
)

type WorkflowActionNotification struct {
	Kind       string
	WorkflowID string
	Asset      *model.ITAsset
}

type workflowActionEffects struct {
	notifications []WorkflowActionNotification
}

type WorkflowActionService struct {
	DB                  *gorm.DB
	EnqueueNotification func(func())
	DeliverNotification func(context.Context, WorkflowActionNotification)
	CheckAssetQuota     func(int) error
}

type workflowActionValidationOptions struct {
	lock                   bool
	requireResourceVersion bool
	authorizationOnly      bool
}

type validatedWorkflowAction struct {
	workflow        model.WorkflowInstance
	action          string
	comment         string
	formData        model.FormData
	handlerRole     string
	delegated       bool
	explicitHandler bool
	expectedRole    string
}

func NewWorkflowActionService(db *gorm.DB) *WorkflowActionService {
	return &WorkflowActionService{DB: db, CheckAssetQuota: license.CheckAssetQuotaBatch}
}

func (s *WorkflowActionService) Preview(ctx context.Context, actor ActorContext, input WorkflowActionInput) (ActionPreview, error) {
	db, err := s.workflowDB(ctx)
	if err != nil {
		return ActionPreview{}, err
	}
	validated, err := s.validate(db, actor, input, workflowActionValidationOptions{})
	if err != nil {
		return ActionPreview{}, err
	}
	if err := s.preflightPurchaseQuota(validated); err != nil {
		return ActionPreview{}, err
	}
	if err := s.validateBusinessPreconditions(db, validated, false); err != nil {
		return ActionPreview{}, err
	}
	return workflowPreview(validated), nil
}

func (s *WorkflowActionService) Handle(ctx context.Context, actor ActorContext, input WorkflowActionInput) (WorkflowActionResult, error) {
	return s.handle(ctx, actor, input, true)
}

// HandleTrustedHTTP preserves the existing authenticated HTTP request body.
// Shared/AI callers must use Handle and pass the version returned by Preview.
func (s *WorkflowActionService) HandleTrustedHTTP(ctx context.Context, actor ActorContext, input WorkflowActionInput) (WorkflowActionResult, error) {
	return s.handle(ctx, actor, input, false)
}

// AuthorizeTrustedHTTP preserves the legacy handler's authorization-before-bind
// behavior. Handle still locks the workflow and repeats full validation.
func (s *WorkflowActionService) AuthorizeTrustedHTTP(ctx context.Context, actor ActorContext, workflowID string) error {
	db, err := s.workflowDB(ctx)
	if err != nil {
		return err
	}
	_, err = s.validate(db, actor, WorkflowActionInput{WorkflowID: workflowID}, workflowActionValidationOptions{authorizationOnly: true})
	return err
}

func (s *WorkflowActionService) handle(ctx context.Context, actor ActorContext, input WorkflowActionInput, requireResourceVersion bool) (WorkflowActionResult, error) {
	db, err := s.workflowDB(ctx)
	if err != nil {
		return WorkflowActionResult{}, err
	}
	validated, err := s.validate(db, actor, input, workflowActionValidationOptions{requireResourceVersion: requireResourceVersion})
	if err != nil {
		return WorkflowActionResult{}, err
	}
	if preflightPurchaseQuotaErr := s.preflightPurchaseQuota(validated); preflightPurchaseQuotaErr != nil {
		return WorkflowActionResult{}, preflightPurchaseQuotaErr
	}
	if validated.action == model.StepActionApprove && validated.workflow.BusinessType == model.BusinessTypeReturn && validated.workflow.CurrentStep >= validated.workflow.TotalSteps {
		invalidated, invalidationErr := s.invalidateStaleReturn(ctx, db, actor, input, requireResourceVersion)
		if invalidationErr != nil {
			return WorkflowActionResult{}, invalidationErr
		}
		if invalidated {
			return WorkflowActionResult{}, NewInvalidArgumentAIError(errors.New("回收流程已失效：资产状态已变化"))
		}
	}
	if preconditionsErr := s.validateBusinessPreconditions(db, validated, false); preconditionsErr != nil {
		return WorkflowActionResult{}, preconditionsErr
	}
	var result WorkflowActionResult
	var afterCommit WorkflowActionAfterCommit
	err = db.Transaction(func(tx *gorm.DB) error {
		var txErr error
		result, afterCommit, txErr = s.handleWithTx(ctx, tx, actor, input, requireResourceVersion)
		return txErr
	})
	if err != nil {
		return WorkflowActionResult{}, normalizeWorkflowActionError("handle workflow", err)
	}
	if afterCommit != nil {
		afterCommit()
	}
	return result, nil
}

func (s *WorkflowActionService) invalidateStaleReturn(ctx context.Context, db *gorm.DB, actor ActorContext, input WorkflowActionInput, requireResourceVersion bool) (bool, error) {
	invalidated := false
	err := db.Transaction(func(tx *gorm.DB) error {
		validated, err := s.validate(tx.WithContext(nonNilContext(ctx)), actor, input, workflowActionValidationOptions{lock: true, requireResourceVersion: requireResourceVersion})
		if err != nil {
			return err
		}
		workflow := validated.workflow
		assetID := workflow.BusinessID
		if assetID <= 0 {
			assetID = workflowFormInt64(workflow.FormData["asset_id"])
		}
		var asset model.ITAsset
		assetErr := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&asset, assetID).Error
		reason := ""
		switch {
		case assetID <= 0:
			reason = "关联资产不存在"
		case errors.Is(assetErr, gorm.ErrRecordNotFound):
			reason = "关联资产不存在"
		case assetErr != nil:
			return assetErr
		default:
			reason = workflowReturnStateIssue(&workflow, &asset)
		}
		if reason == "" {
			return nil
		}
		now := time.Now().UTC()
		if workflow.FormData == nil {
			workflow.FormData = model.FormData{}
		}
		workflow.FormData["invalidated_reason"] = reason
		workflow.FormData["invalidated_at"] = now.Format(time.RFC3339)
		workflow.FormData["invalidated_by_user_id"] = actor.UserID
		role := strings.TrimSpace(workflow.GetCurrentStepRoleWithDB(tx))
		if role == "" {
			role = model.RoleITEngineer
		}
		step := model.WorkflowStep{
			ID: util.GenerateID(), InstanceID: workflow.ID, StepNo: workflow.CurrentStep,
			Role: role, HandlerID: &actor.UserID, Action: model.StepActionReject,
			Comment: "系统终止失效回收流程：" + reason, HandledAt: &now,
		}
		claim := tx.Model(&model.WorkflowInstance{}).
			Where("id = ? AND status = ? AND current_step = ?", workflow.ID, model.WorkflowStatusPending, workflow.CurrentStep).
			Updates(map[string]any{"status": model.WorkflowStatusRejected, "current_role": "", "form_data": workflow.FormData, "updated_at": now})
		if claim.Error != nil {
			return claim.Error
		}
		if claim.RowsAffected != 1 {
			return NewConflictAIError(errors.New("workflow step already handled"))
		}
		if err := tx.Create(&step).Error; err != nil {
			return err
		}
		detail := map[string]any{
			"workflow_id": workflow.ID, "business_type": workflow.BusinessType,
			"asset_id": assetID, "operator_id": actor.UserID,
			"invalid_reason": reason, "workflow_status": model.WorkflowStatusRejected,
		}
		if asset.ID > 0 {
			detail["asset_no"] = asset.AssetNo
		}
		if _, err := (&OperationLogWriter{DB: tx}).Write(ctx, actor, model.OpTypeWorkflowHandle, "workflow", workflow.ID,
			fmt.Sprintf("流程#%s", workflow.DisplayNo()), fmt.Sprintf("系统终止失效回收流程（流程#%s）：%s", workflow.DisplayNo(), reason), detail); err != nil {
			return err
		}
		invalidated = true
		return nil
	})
	if err != nil {
		return false, normalizeWorkflowActionError("invalidate stale return workflow", err)
	}
	return invalidated, nil
}

func workflowReturnStateIssue(workflow *model.WorkflowInstance, asset *model.ITAsset) string {
	if workflow == nil || asset == nil {
		return "流程或资产不存在"
	}
	if asset.Status != model.ITAssetStatusPendingReturn {
		return "资产不再是待归还状态"
	}
	if workflow.InitiatorID <= 0 {
		return "流程缺少归还申请人"
	}
	if asset.ReturnRequestedByID == nil {
		return "资产已没有对应的归还申请"
	}
	if *asset.ReturnRequestedByID != workflow.InitiatorID {
		return "资产归还申请人已发生变化"
	}
	if asset.ResponsibleUserID == nil || *asset.ResponsibleUserID != workflow.InitiatorID {
		return "资产责任人已发生变化"
	}
	if asset.PendingUserID != nil || asset.PendingDepartmentID != nil || strings.TrimSpace(asset.PendingLocation) != "" {
		return "资产已有新的待领用分配"
	}
	return ""
}

// HandleWithTx performs all writes on tx. The caller owns commit/rollback and
// invokes the returned callback only after a successful commit.
func (s *WorkflowActionService) HandleWithTx(ctx context.Context, tx *gorm.DB, actor ActorContext, input WorkflowActionInput) (WorkflowActionResult, WorkflowActionAfterCommit, error) {
	return s.handleWithTx(ctx, tx, actor, input, true)
}

func (s *WorkflowActionService) handleWithTx(ctx context.Context, tx *gorm.DB, actor ActorContext, input WorkflowActionInput, requireResourceVersion bool) (WorkflowActionResult, WorkflowActionAfterCommit, error) {
	if tx == nil {
		return WorkflowActionResult{}, nil, NewInvalidArgumentAIError(errors.New("transaction is required"))
	}
	db := tx.WithContext(nonNilContext(ctx))
	validated, err := s.validate(db, actor, input, workflowActionValidationOptions{lock: true, requireResourceVersion: requireResourceVersion})
	if err != nil {
		return WorkflowActionResult{}, nil, err
	}
	if preflightPurchaseQuotaErr := s.preflightPurchaseQuota(validated); preflightPurchaseQuotaErr != nil {
		return WorkflowActionResult{}, nil, preflightPurchaseQuotaErr
	}
	if preconditionsErr := s.validateBusinessPreconditions(db, validated, true); preconditionsErr != nil {
		return WorkflowActionResult{}, nil, preconditionsErr
	}

	workflow := validated.workflow
	allEffects := workflowActionEffects{}
	stepNo := workflow.CurrentStep
	now := time.Now().UTC()
	step := model.WorkflowStep{
		ID: util.GenerateID(), InstanceID: workflow.ID, StepNo: stepNo,
		Role: validated.handlerRole, HandlerID: &actor.UserID, Action: validated.action,
		Comment: validated.comment, FormData: validated.formData, HandledAt: &now,
	}
	if createErr := db.Create(&step).Error; createErr != nil {
		return WorkflowActionResult{}, nil, normalizeWorkflowActionError("create workflow step", createErr)
	}

	if workflow.FormData == nil {
		workflow.FormData = model.FormData{}
	}
	for key, value := range validated.formData {
		workflow.FormData[key] = value
	}
	if validated.action == model.StepActionReject {
		if workflow.BusinessType == model.BusinessTypeAssetReceive && workflow.CurrentStep == 3 {
			workflow.Status = model.WorkflowStatusPending
			workflow.CurrentStep = 2
			workflow.CurrentRole = strings.TrimSpace(workflow.GetStepRoleWithDB(db, 2))
			if workflow.CurrentRole == "" {
				workflow.CurrentRole = model.RoleEmployee
			}
			delete(workflow.FormData, "asset_receive_correction")
			delete(workflow.FormData, "asset_receive_correction_submitted_by")
			delete(workflow.FormData, "asset_receive_correction_submitted_at")
		} else {
			workflow.Status = model.WorkflowStatusRejected
			workflow.CurrentRole = ""
			if terminateLinkedErr := s.terminateLinkedWorkflow(db, &workflow); terminateLinkedErr != nil {
				return WorkflowActionResult{}, nil, terminateLinkedErr
			}
		}
	} else {
		correctionPending := false
		if workflow.BusinessType == model.BusinessTypeAssetReceive && workflow.CurrentStep == 2 {
			correction := normalizeAssetReceiveCorrectionFormData(validated.formData)
			if len(correction) > 0 {
				workflow.FormData["asset_receive_correction"] = correction
				workflow.FormData["asset_receive_correction_submitted_by"] = actor.UserID
				workflow.FormData["asset_receive_correction_submitted_at"] = now.Format(time.RFC3339)
				if workflow.InitiatorID > 0 {
					workflow.FormData["asset_receive_reviewer_user_id"] = workflow.InitiatorID
				}
				if workflow.TotalSteps < 3 {
					workflow.TotalSteps = 3
				}
				workflow.CurrentStep = 3
				workflow.CurrentRole = model.RoleEmployee
				correctionPending = true
			} else {
				delete(workflow.FormData, "asset_receive_correction")
				delete(workflow.FormData, "asset_receive_correction_submitted_by")
				delete(workflow.FormData, "asset_receive_correction_submitted_at")
				delete(workflow.FormData, "asset_receive_reviewer_user_id")
				if workflow.TotalSteps > 2 {
					workflow.TotalSteps = 2
				}
			}
		}
		if !correctionPending {
			if workflow.BusinessType == model.BusinessTypeAssetReceive && workflow.CurrentStep >= 3 {
				reviewedCorrection := normalizeAssetReceiveCorrectionFormData(validated.formData)
				if len(reviewedCorrection) > 0 {
					workflow.FormData["asset_receive_correction"] = reviewedCorrection
				} else {
					delete(workflow.FormData, "asset_receive_correction")
				}
				workflow.FormData["asset_receive_correction_reviewed_by"] = actor.UserID
				workflow.FormData["asset_receive_correction_reviewed_at"] = now.Format(time.RFC3339)
			}
			completing := workflow.CurrentStep >= workflow.TotalSteps
			if completing {
				workflow.Status = model.WorkflowStatusCompleted
				workflow.CurrentRole = ""
			}
			if applyBusinessEffectsErr := s.applyBusinessEffects(ctx, db, actor, &workflow, validated.formData, completing); applyBusinessEffectsErr != nil {
				return WorkflowActionResult{}, nil, normalizeWorkflowActionError("apply workflow effects", applyBusinessEffectsErr)
			}
			if workflow.BusinessType == model.BusinessTypePurchaseEntry && workflow.CurrentStep == 3 {
				assetIDs := toInt64Slice(workflow.FormData["created_asset_ids"])
				var assignedAssets []model.ITAsset
				if len(assetIDs) > 0 {
					if findErr := db.Where("id IN ?", assetIDs).Find(&assignedAssets).Error; findErr != nil {
						return WorkflowActionResult{}, nil, normalizeWorkflowActionError("load assigned purchase assets", findErr)
					}
				}
				for i := range assignedAssets {
					if assignedAssets[i].ResponsibleUserID == nil {
						continue
					}
					asset := assignedAssets[i]
					allEffects.notifications = append(allEffects.notifications, WorkflowActionNotification{Kind: WorkflowActionNotificationAssetAssigned, WorkflowID: workflow.ID, Asset: &asset})
				}
			}
			if !completing {
				workflow.CurrentStep++
				workflow.CurrentRole = strings.TrimSpace(workflow.GetStepRoleWithDB(db, workflow.CurrentStep))
			} else {
				if completeLinkedWorkflowErr := s.completeLinkedWorkflow(ctx, db, actor, &workflow, validated.formData); completeLinkedWorkflowErr != nil {
					return WorkflowActionResult{}, nil, completeLinkedWorkflowErr
				}
			}
		}
	}

	claim := db.Model(&model.WorkflowInstance{}).
		Where("id = ? AND status = ? AND current_step = ?", validated.workflow.ID, model.WorkflowStatusPending, stepNo).
		Updates(map[string]any{
			"status": workflow.Status, "current_step": workflow.CurrentStep,
			"current_role": workflow.CurrentRole, "total_steps": workflow.TotalSteps,
			"form_data": workflow.FormData, "updated_at": now,
		})
	if claim.Error != nil {
		return WorkflowActionResult{}, nil, normalizeWorkflowActionError("claim workflow step", claim.Error)
	}
	if claim.RowsAffected != 1 {
		return WorkflowActionResult{}, nil, NewConflictAIError(errors.New("workflow step already handled"))
	}
	workflow.UpdatedAt = now

	detail := map[string]any{
		"workflow_id": workflow.ID, "business_type": workflow.BusinessType,
		"action": validated.action, "step_no": stepNo, "comment": validated.comment,
		"operator_id": strconv.FormatInt(actor.UserID, 10), "workflow_status": workflow.Status,
	}
	logID, err := (&OperationLogWriter{DB: db}).Write(ctx, actor, model.OpTypeWorkflowHandle, "workflow", workflow.ID,
		fmt.Sprintf("流程#%s", workflow.DisplayNo()), workflowActionDescription(validated.action, workflow.ID, stepNo, validated.comment), detail)
	if err != nil {
		return WorkflowActionResult{}, nil, normalizeWorkflowActionError("write workflow operation log", err)
	}
	result := WorkflowActionResult{
		WorkflowID: workflow.ID, DisplayNo: workflow.DisplayNo(), Status: workflow.Status,
		CurrentStep: workflow.CurrentStep, StepID: step.ID, OperationLogID: logID,
	}
	if workflow.Status == model.WorkflowStatusPending {
		allEffects.notifications = append(allEffects.notifications, WorkflowActionNotification{Kind: WorkflowActionNotificationWorkflowAssigned, WorkflowID: workflow.ID})
	} else if workflow.Status == model.WorkflowStatusCompleted {
		switch workflow.BusinessType {
		case model.BusinessTypePurchaseEntry:
			allEffects.notifications = append(allEffects.notifications, WorkflowActionNotification{Kind: WorkflowActionNotificationPurchaseCompleted, WorkflowID: workflow.ID})
		case model.BusinessTypeTransfer:
			allEffects.notifications = append(allEffects.notifications, WorkflowActionNotification{Kind: WorkflowActionNotificationTransferCompleted, WorkflowID: workflow.ID})
		}
	}
	afterCommit := func() {
		for _, notification := range allEffects.notifications {
			notification := notification
			s.enqueueNotification(func() { s.deliverWorkflowActionNotification(context.Background(), notification) })
		}
	}
	return result, afterCommit, nil
}

func (s *WorkflowActionService) preflightPurchaseQuota(validated validatedWorkflowAction) error {
	if validated.action != model.StepActionApprove || validated.workflow.BusinessType != model.BusinessTypePurchaseEntry || validated.workflow.CurrentStep != 2 || s.CheckAssetQuota == nil {
		return nil
	}
	formData := cloneWorkflowFormData(validated.workflow.FormData)
	for key, value := range validated.formData {
		formData[key] = value
	}
	total := 0
	if assets, ok := formData["asset_list"].([]interface{}); ok {
		for _, raw := range assets {
			asset, ok := raw.(map[string]interface{})
			if !ok {
				continue
			}
			quantity := 1
			if value := formDataFloat64(asset, "quantity"); value > 0 {
				quantity = int(value)
			}
			total += quantity
		}
	}
	if err := s.CheckAssetQuota(total); err != nil {
		return NewInvalidArgumentAIError(err)
	}
	return nil
}

func (s *WorkflowActionService) validateBusinessPreconditions(db *gorm.DB, validated validatedWorkflowAction, lock bool) error {
	workflow := validated.workflow
	formData := cloneWorkflowFormData(workflow.FormData)
	for key, value := range validated.formData {
		formData[key] = value
	}
	if validated.action != model.StepActionApprove {
		return nil
	}
	switch workflow.BusinessType {
	case model.BusinessTypeReturn:
		if workflow.CurrentStep < workflow.TotalSteps {
			return nil
		}
		assetID := workflow.BusinessID
		if assetID <= 0 {
			assetID = workflowFormInt64(workflow.FormData["asset_id"])
		}
		if assetID <= 0 {
			return NewInvalidArgumentAIError(errors.New("回收流程已失效：关联资产不存在"))
		}
		query := db
		if lock {
			query = query.Clauses(clause.Locking{Strength: "UPDATE"})
		}
		var asset model.ITAsset
		if err := query.First(&asset, assetID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return NewInvalidArgumentAIError(errors.New("回收流程已失效：关联资产不存在"))
			}
			return normalizeWorkflowActionError("validate return asset", err)
		}
		if reason := workflowReturnStateIssue(&workflow, &asset); reason != "" {
			return NewInvalidArgumentAIError(errors.New("回收流程已失效：" + reason))
		}
	case model.BusinessTypePurchaseEntry:
		switch workflow.CurrentStep {
		case 2:
			if err := validatePurchaseReceiveAssetDepartments(formData); err != nil {
				return NewInvalidArgumentAIError(err)
			}
			if err := validatePurchaseReceiveAssetNos(db, formData, workflow.ID); err != nil {
				return NewInvalidArgumentAIError(err)
			}
		case 4:
			if err := validateWorkflowReimbursementForm(formData); err != nil {
				return NewInvalidArgumentAIError(err)
			}
		}
	}
	return nil
}

func (s *WorkflowActionService) workflowDB(ctx context.Context) (*gorm.DB, error) {
	if s == nil || s.DB == nil {
		return nil, NewDependencyBadGatewayAIError(errors.New("workflow action database is unavailable"))
	}
	return s.DB.WithContext(nonNilContext(ctx)), nil
}

func (s *WorkflowActionService) enqueueNotification(fn func()) {
	if fn == nil {
		return
	}
	if s != nil && s.EnqueueNotification != nil {
		s.EnqueueNotification(fn)
		return
	}
	EnqueueNotify(fn)
}

func (s *WorkflowActionService) deliverWorkflowActionNotification(ctx context.Context, notification WorkflowActionNotification) {
	if s != nil && s.DeliverNotification != nil {
		s.DeliverNotification(ctx, notification)
		return
	}
	notifier := GetTodoNotifier()
	if notifier == nil {
		return
	}
	switch notification.Kind {
	case WorkflowActionNotificationAssetAssigned:
		notifier.NotifyAssetAssigned(ctx, notification.Asset, notification.WorkflowID)
	case WorkflowActionNotificationWorkflowAssigned:
		notifier.NotifyWorkflowAssigned(ctx, notification.WorkflowID)
	case WorkflowActionNotificationPurchaseCompleted:
		notifier.NotifyPurchaseEntryCompleted(ctx, notification.WorkflowID)
	case WorkflowActionNotificationTransferCompleted:
		notifier.NotifyTransferCompleted(ctx, notification.WorkflowID)
	}
}

func (s *WorkflowActionService) validate(db *gorm.DB, actor ActorContext, input WorkflowActionInput, options workflowActionValidationOptions) (validatedWorkflowAction, error) {
	if actor.UserID <= 0 || actor.AuthenticatedAt.IsZero() {
		return validatedWorkflowAction{}, NewUnauthenticatedAIError(errors.New("active authenticated actor is required"))
	}
	input.WorkflowID = strings.TrimSpace(input.WorkflowID)
	if input.WorkflowID == "" {
		return validatedWorkflowAction{}, NewInvalidArgumentAIError(errors.New("workflow id is required"))
	}
	action := strings.ToLower(strings.TrimSpace(input.Action))
	comment := strings.TrimSpace(input.Comment)
	if !options.authorizationOnly {
		if action != model.StepActionApprove && action != model.StepActionReject {
			return validatedWorkflowAction{}, NewInvalidArgumentAIError(errors.New("action must be approve or reject"))
		}
		if action == model.StepActionReject && comment == "" {
			return validatedWorkflowAction{}, NewInvalidArgumentAIError(errors.New("拒绝理由不能为空"))
		}
	}
	query := db
	if options.lock {
		query = query.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var workflow model.WorkflowInstance
	if err := query.Where("id = ?", input.WorkflowID).First(&workflow).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return validatedWorkflowAction{}, NewNotFoundAIError(errors.New("workflow not found"))
		}
		return validatedWorkflowAction{}, normalizeWorkflowActionError("load workflow", err)
	}
	if workflow.Status != model.WorkflowStatusPending {
		return validatedWorkflowAction{}, NewConflictAIError(errors.New("workflow has ended"))
	}
	if err := validateWorkflowResourceVersion(workflow, input.ResourceVersion, options.requireResourceVersion); err != nil {
		return validatedWorkflowAction{}, err
	}
	if !options.authorizationOnly && action == model.StepActionApprove && workflow.BusinessType == model.BusinessTypeReturn && workflow.CurrentStep >= workflow.TotalSteps {
		returnLocation := strings.TrimSpace(workflowFormString(input.FormData["return_location"]))
		if returnLocation == "" {
			returnLocation = strings.TrimSpace(workflowFormString(workflow.FormData["return_location"]))
		}
		if returnLocation == "" {
			return validatedWorkflowAction{}, NewInvalidArgumentAIError(errors.New("请选择归库位置"))
		}
	}

	expectedRole := strings.TrimSpace(workflow.GetCurrentStepRoleWithDB(db))
	delegatedTo, err := loadWorkflowDelegatedUserID(db, workflow.ID, workflow.CurrentStep, expectedRole)
	if err != nil {
		return validatedWorkflowAction{}, err
	}
	assigned, restricted, err := resolveWorkflowAssignedUsers(db, &workflow)
	if err != nil {
		return validatedWorkflowAction{}, err
	}
	delegated := delegatedTo > 0
	explicitHandler := restricted && len(assigned) > 0
	if delegated {
		if actor.UserID != delegatedTo {
			return validatedWorkflowAction{}, NewForbiddenAIError(errors.New("该步骤已转办，仅转办目标人可处理"))
		}
	} else if restricted {
		if !containsInt64(assigned, actor.UserID) {
			return validatedWorkflowAction{}, NewForbiddenAIError(errors.New("无权限处理此步骤"))
		}
	} else if !workflowRoleAdmission(&workflow, actor, expectedRole, db) {
		return validatedWorkflowAction{}, NewForbiddenAIError(errors.New("actor is not a current workflow handler"))
	}

	if !delegated && !containsInt64(assigned, actor.UserID) {
		if err := validateWorkflowActorScope(db, actor, &workflow, expectedRole); err != nil {
			return validatedWorkflowAction{}, err
		}
	}
	handlerRole := expectedRole
	if handlerRole == "" {
		handlerRole = firstActorRole(actor)
	}
	if isWorkflowEmployeeConfirmation(&workflow) {
		handlerRole = model.RoleEmployee
	}
	formData := cloneWorkflowFormData(input.FormData)
	return validatedWorkflowAction{
		workflow: workflow, action: action, comment: comment, formData: formData,
		handlerRole: handlerRole, delegated: delegated, explicitHandler: explicitHandler, expectedRole: expectedRole,
	}, nil
}

func loadWorkflowDelegatedUserID(db *gorm.DB, workflowID string, stepNo int, role string) (int64, error) {
	var delegation model.WorkflowDelegation
	err := db.Where("workflow_id = ? AND step_no = ?", workflowID, stepNo).
		Order("created_at DESC").Order("id DESC").First(&delegation).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, nil
	}
	if err != nil {
		return 0, normalizeWorkflowActionError("load workflow delegation", err)
	}
	if role != "" && strings.TrimSpace(delegation.Role) != role {
		return 0, nil
	}
	return delegation.ToUserID, nil
}

func resolveWorkflowAssignedUsers(db *gorm.DB, workflow *model.WorkflowInstance) ([]int64, bool, error) {
	if workflow == nil {
		return nil, false, nil
	}
	facts := model.WorkflowAssignmentFacts{}
	switch workflow.BusinessType {
	case model.BusinessTypeAssetReceive:
		if workflow.CurrentStep == 2 && workflowFormInt64(workflow.FormData["pending_user_id"]) <= 0 {
			assetID := workflow.BusinessID
			if assetID <= 0 {
				assetID = workflowFormInt64(workflow.FormData["asset_id"])
			}
			if assetID > 0 {
				var asset model.ITAsset
				if err := db.Select("pending_user_id").First(&asset, assetID).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
					return nil, false, normalizeWorkflowActionError("load workflow asset assignee", err)
				} else if err == nil && asset.PendingUserID != nil {
					facts.AssetPendingUserID = *asset.PendingUserID
				}
			}
		}
	case model.BusinessTypeInventory:
		taskID := workflow.BusinessID
		if taskID <= 0 {
			taskID = workflowFormInt64(workflow.FormData["task_id"])
		}
		if taskID > 0 {
			var task model.InventoryTask
			if err := db.Select("assignee_id").First(&task, taskID).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, false, normalizeWorkflowActionError("load inventory assignee", err)
			} else if err == nil {
				facts.InventoryAssigneeID = task.AssigneeID
			}
		}
	case model.BusinessTypeIntangibleAssign:
		if workflow.CurrentStep == 2 && workflowFormInt64(workflow.FormData["target_user_id"]) <= 0 {
			departmentID := workflowFormInt64(workflow.FormData["target_department_id"])
			if departmentID > 0 {
				if err := db.Model(&model.User{}).Where("department_id = ? AND status = ?", departmentID, model.UserStatusActive).Order("id ASC").Pluck("id", &facts.TargetDepartmentUserIDs).Error; err != nil {
					return nil, false, normalizeWorkflowActionError("load department assignees", err)
				}
			}
		}
	}
	ids, restricted := model.ResolveWorkflowStepAssigneeUserIDsWithFactsAndDB(db, workflow, facts)
	return ids, restricted, nil
}

func workflowRoleAdmission(workflow *model.WorkflowInstance, actor ActorContext, expectedRole string, db *gorm.DB) bool {
	if workflow == nil {
		return false
	}
	if workflow.BusinessType == model.BusinessTypePurchaseEntry || workflow.BusinessType == model.BusinessTypePurchaseEntryGeneral || workflow.BusinessType == model.BusinessTypePurchaseEntryLowValue {
		if workflow.CurrentStep == 4 && actor.UserID == workflow.InitiatorID {
			return true
		}
	}
	if workflow.BusinessType == model.BusinessTypeInventory {
		taskID := workflow.BusinessID
		if taskID <= 0 {
			taskID = workflowFormInt64(workflow.FormData["task_id"])
		}
		if taskID > 0 {
			var task model.InventoryTask
			if err := db.Select("assignee_id").First(&task, taskID).Error; err == nil && task.AssigneeID == actor.UserID {
				return true
			}
		}
	}
	if workflow.BusinessType == model.BusinessTypeReturn && workflow.CurrentStep == 2 {
		if actorHasRole(actor.EffectiveRoles, model.RoleAdmin) {
			return true
		}
		allowed := workflowReturnApproveRoles(db)
		for _, role := range actor.EffectiveRoles {
			if allowed[strings.TrimSpace(role)] {
				return true
			}
		}
		return false
	}
	allowedRoles := model.ResolveWorkflowPendingRolesWithDB(db, workflow)
	if expectedRole != "" {
		allowedRoles = append(allowedRoles, expectedRole)
	}
	if workflow.BusinessType == model.BusinessTypeAssetReceive && workflow.CurrentStep == 1 {
		allowedRoles = append(allowedRoles, model.RolePurchase)
	}
	if actorHasRole(actor.EffectiveRoles, model.RoleAdmin) {
		return true
	}
	for _, role := range actor.EffectiveRoles {
		if containsString(allowedRoles, strings.TrimSpace(role)) {
			return true
		}
	}
	return false
}

func workflowReturnApproveRoles(db *gorm.DB) map[string]bool {
	defaults := map[string]bool{model.RoleAdmin: true, model.RoleAssetAdmin: true, model.RoleITEngineer: true}
	value, err := model.GetSettingValueWithDB(db, "permission.return_approve_roles")
	if err != nil || strings.TrimSpace(value) == "" {
		return defaults
	}
	var roles []string
	if err := json.Unmarshal([]byte(value), &roles); err != nil {
		return defaults
	}
	configured := make(map[string]bool, len(roles))
	for _, role := range roles {
		if role = strings.TrimSpace(role); role != "" {
			configured[role] = true
		}
	}
	if len(configured) == 0 {
		return defaults
	}
	return configured
}

func validateWorkflowActorScope(db *gorm.DB, actor ActorContext, workflow *model.WorkflowInstance, expectedRole string) error {
	if workflow == nil || expectedRole == model.RoleEmployee {
		return nil
	}
	location, err := resolveWorkflowActionLocation(db, workflow)
	if err != nil {
		return err
	}
	departments := workflowDepartmentIDs(workflow)
	departmentRestricted := actor.ScopedITEngineer || (!actor.GlobalDepartmentScope && len(actor.DepartmentScopes) > 0)
	departmentAllowed := !departmentRestricted || len(departments) == 0 || intersectsInt64(departments, actor.DepartmentScopes)
	locationAssignments, err := loadWorkflowLocationAssignments(db, workflow, location)
	if err != nil {
		return err
	}
	if len(locationAssignments) > 0 {
		if workflowLocationAssignedToActor(locationAssignments, actor) {
			return nil
		}
		message := "无权限处理此步骤"
		if departmentAllowed {
			message = "无权限处理此存放位置的流程"
		}
		return NewForbiddenAIError(errors.New(message))
	}
	locationAssigned := location != "" && matchesLocationScopes(location, actor.LocationScopes)
	if locationAssigned {
		return nil
	}
	if !departmentAllowed {
		return NewForbiddenAIError(errors.New("无权限处理此步骤"))
	}
	if !actor.GlobalLocationScope && len(actor.LocationScopes) > 0 {
		if location != "" && !matchesLocationScopes(location, actor.LocationScopes) {
			return NewForbiddenAIError(errors.New("无权限处理此步骤"))
		}
	}
	return nil
}

func loadWorkflowLocationAssignments(db *gorm.DB, workflow *model.WorkflowInstance, location string) (map[string][]int64, error) {
	if db == nil || workflow == nil || strings.TrimSpace(location) == "" {
		return nil, nil
	}
	var setting model.AppSetting
	err := db.Where("key = ?", model.PersonnelStorageLocationSettingKey).First(&setting).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, normalizeWorkflowActionError("load workflow location assignments", err)
	}
	var locations []model.PersonnelStorageLocation
	if err := json.Unmarshal([]byte(setting.Value), &locations); err != nil {
		var legacy []string
		if legacyErr := json.Unmarshal([]byte(setting.Value), &legacy); legacyErr == nil {
			return nil, nil
		}
		return nil, normalizeWorkflowActionError("decode workflow location assignments", err)
	}
	byName := make(map[string]model.PersonnelStorageLocation, len(locations))
	var best model.PersonnelStorageLocation
	for _, candidate := range locations {
		candidate.Name = strings.TrimSpace(candidate.Name)
		candidate.ParentName = strings.TrimSpace(candidate.ParentName)
		if candidate.Name == "" {
			continue
		}
		byName[strings.ToLower(candidate.Name)] = candidate
		if workflowLocationMatches(location, candidate.Name) && len([]rune(candidate.Name)) > len([]rune(best.Name)) {
			best = candidate
		}
	}
	if best.Name == "" {
		return nil, nil
	}
	assignments := make(map[string][]int64)
	allCandidates := make([]int64, 0)
	for _, role := range model.ResolveWorkflowPendingRolesWithDB(db, workflow) {
		current := best
		seen := map[string]struct{}{}
		for current.Name != "" {
			key := strings.ToLower(strings.TrimSpace(current.Name))
			if _, exists := seen[key]; exists {
				break
			}
			seen[key] = struct{}{}
			if ids := uniquePositiveInt64Values(current.RoleAssignments[role]); len(ids) > 0 {
				assignments[role] = ids
				allCandidates = append(allCandidates, ids...)
				break
			}
			parentName := strings.TrimSpace(current.ParentName)
			if parentName == "" {
				parentName = workflowLocationParent(current.Name)
			}
			current = byName[strings.ToLower(parentName)]
		}
	}
	allCandidates = uniquePositiveInt64Values(allCandidates)
	if len(allCandidates) == 0 {
		return nil, nil
	}
	var activeIDs []int64
	if err := db.Model(&model.User{}).Where("id IN ? AND status = ?", allCandidates, model.UserStatusActive).Pluck("id", &activeIDs).Error; err != nil {
		return nil, normalizeWorkflowActionError("load active workflow location assignees", err)
	}
	active := make(map[int64]struct{}, len(activeIDs))
	for _, id := range activeIDs {
		active[id] = struct{}{}
	}
	for role, candidates := range assignments {
		filtered := candidates[:0]
		for _, id := range candidates {
			if _, ok := active[id]; ok {
				filtered = append(filtered, id)
			}
		}
		if len(filtered) == 0 {
			delete(assignments, role)
		} else {
			assignments[role] = filtered
		}
	}
	return assignments, nil
}

func workflowLocationAssignedToActor(assignments map[string][]int64, actor ActorContext) bool {
	for role, ids := range assignments {
		if actorHasRole(actor.EffectiveRoles, role) && containsInt64(ids, actor.UserID) {
			return true
		}
	}
	return false
}

func workflowLocationMatches(location, name string) bool {
	location = strings.ToLower(strings.TrimSpace(location))
	name = strings.ToLower(strings.TrimSpace(name))
	return location != "" && name != "" && (location == name || strings.HasPrefix(location, name+"-"))
}

func workflowLocationParent(name string) string {
	name = strings.TrimSpace(name)
	if index := strings.LastIndex(name, "-"); index > 0 {
		return strings.TrimSpace(name[:index])
	}
	return ""
}

func uniquePositiveInt64Values(values []int64) []int64 {
	seen := make(map[int64]struct{}, len(values))
	result := make([]int64, 0, len(values))
	for _, value := range values {
		if value <= 0 {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

func workflowDepartmentIDs(workflow *model.WorkflowInstance) []int64 {
	if workflow == nil {
		return nil
	}
	keys := []string{"department_id", "target_department_id", "to_department_id", "pending_department_id", "pending_department", "from_department_id"}
	seen := map[int64]struct{}{}
	for _, key := range keys {
		if id := workflowFormInt64(workflow.FormData[key]); id > 0 {
			seen[id] = struct{}{}
		}
	}
	result := make([]int64, 0, len(seen))
	for id := range seen {
		result = append(result, id)
	}
	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result
}

func workflowLocation(workflow *model.WorkflowInstance) string {
	if workflow == nil {
		return ""
	}
	for _, key := range []string{"pending_location", "target_location", "target_storage_location", "asset_location", "location", "return_location", "storage_location"} {
		if value := strings.TrimSpace(workflowFormString(workflow.FormData[key])); value != "" {
			return value
		}
	}
	return ""
}

func resolveWorkflowActionLocation(db *gorm.DB, workflow *model.WorkflowInstance) (string, error) {
	if location := workflowLocation(workflow); location != "" {
		return location, nil
	}
	if workflow == nil || db == nil {
		return "", nil
	}
	assetID := workflow.BusinessID
	if assetID <= 0 {
		assetID = workflowFormInt64(workflow.FormData["asset_id"])
	}
	if assetID <= 0 {
		return "", nil
	}
	var asset model.ITAsset
	err := db.Select("location", "pending_location").First(&asset, assetID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", nil
	}
	if err != nil {
		return "", normalizeWorkflowActionError("load workflow asset location", err)
	}
	if location := strings.TrimSpace(asset.PendingLocation); location != "" {
		return location, nil
	}
	return strings.TrimSpace(asset.Location), nil
}

func matchesLocationScopes(location string, scopes []model.LocationAccessScope) bool {
	location = strings.ToLower(strings.TrimSpace(location))
	for _, scope := range scopes {
		name := strings.ToLower(strings.TrimSpace(scope.Name))
		if name != "" && (location == name || strings.HasPrefix(location, name+"-") || strings.HasPrefix(location, name+"/")) {
			return true
		}
	}
	return false
}

func (s *WorkflowActionService) completeLinkedWorkflow(ctx context.Context, db *gorm.DB, actor ActorContext, workflow *model.WorkflowInstance, formData model.FormData) error {
	switch workflow.BusinessType {
	case model.BusinessTypeReturn:
		return completeWorkflowReturn(ctx, db, actor, workflow, formData)
	case model.BusinessTypeTransfer:
		return completeWorkflowTransfer(ctx, db, actor, workflow, formData)
	}
	return nil
}

func (s *WorkflowActionService) applyBusinessEffects(ctx context.Context, db *gorm.DB, actor ActorContext, workflow *model.WorkflowInstance, formData model.FormData, completing bool) error {
	if workflow == nil {
		return errors.New("workflow is nil")
	}
	switch workflow.BusinessType {
	case model.BusinessTypePurchaseEntry:
		return applyPurchaseWorkflowEffects(ctx, db, actor, workflow, formData, completing)
	case model.BusinessTypePurchaseEntryLowValue:
		return applyPurchaseWorkflowEffects(ctx, db, actor, workflow, formData, completing)
	case model.BusinessTypePurchaseEntryGeneral:
		if workflow.CurrentStep == 3 {
			return createGeneralItemsFromWorkflow(db, workflow, actor.UserID)
		}
		if workflow.CurrentStep == 4 {
			return validateWorkflowReimbursementForm(workflow.FormData)
		}
	case model.BusinessTypeAssetReceive:
		if completing {
			return completeAssetReceiveWorkflow(ctx, db, actor, workflow)
		}
	case model.BusinessTypeScrap:
		if completing {
			return completeScrapWorkflow(ctx, db, actor, workflow)
		}
	case model.BusinessTypeRepair:
		if completing {
			return completeRepairWorkflow(ctx, db, actor, workflow, formData)
		}
	case model.BusinessTypeGeneralApply:
		if completing {
			return completeGeneralApplyWorkflow(db, workflow, actor.UserID, formData)
		}
	case model.BusinessTypeGeneralReturn:
		if completing {
			return completeGeneralReturnWorkflow(db, workflow, actor.UserID, formData)
		}
	case model.BusinessTypeGeneralAssign:
		if workflow.CurrentStep == 1 {
			if err := applyGeneralAssignApproval(db, workflow, formData); err != nil {
				return err
			}
		}
		if completing {
			return completeGeneralAssignWorkflow(db, workflow, actor.UserID)
		}
	case model.BusinessTypeGeneralScrap:
		if completing {
			return completeGeneralScrapWorkflow(db, workflow, actor.UserID)
		}
	case model.BusinessTypeAdminInbound:
		if completing {
			return completeAdminInboundWorkflow(db, workflow, actor.UserID)
		}
	case model.BusinessTypeAssetStatusChange:
		if completing {
			return completeAssetStatusChangeWorkflow(db, workflow, actor.UserID)
		}
	case model.BusinessTypeAdminInboundLowValue:
		if completing {
			return completeAdminInboundWorkflow(db, workflow, actor.UserID)
		}
	case model.BusinessTypeAdminCheckout:
		if completing {
			return completeAdminCheckoutWorkflow(db, workflow, actor.UserID)
		}
	case model.BusinessTypeAdminReturn:
		if completing {
			return completeAdminReturnWorkflow(db, workflow, actor.UserID, formData)
		}
	case model.BusinessTypeAdminScrap:
		if completing {
			return completeAdminScrapWorkflow(db, workflow, actor.UserID)
		}
	case model.BusinessTypeAdminConsumableApply:
		if completing {
			return completeAdminConsumableApplyWorkflow(db, workflow, actor.UserID)
		}
	case model.BusinessTypeAdminConsumableInbound:
		if completing {
			return completeAdminConsumableInboundWorkflow(db, workflow, actor.UserID)
		}
	case model.BusinessTypeAdminConsumableReturn:
		if completing {
			return completeAdminConsumableReturnWorkflow(db, workflow, actor.UserID, formData)
		}
	case model.BusinessTypeAdminConsumableScrap:
		if completing {
			return completeAdminConsumableScrapWorkflow(db, workflow, actor.UserID)
		}
	case model.BusinessTypeIntangibleInbound:
		if completing {
			return completeIntangibleInboundWorkflow(db, workflow, actor.UserID)
		}
	case model.BusinessTypeIntangibleAssign:
		if completing {
			return completeIntangibleAssignWorkflow(db, workflow, actor.UserID)
		}
	case model.BusinessTypeIntangibleReturn:
		if completing {
			return completeIntangibleReturnWorkflow(db, workflow, actor.UserID)
		}
	case model.BusinessTypeIntangibleScrap:
		if completing {
			return completeIntangibleScrapWorkflow(db, workflow, actor.UserID)
		}
	}
	return nil
}

func (s *WorkflowActionService) terminateLinkedWorkflow(db *gorm.DB, workflow *model.WorkflowInstance) error {
	return FinalizeTerminatedWorkflowWithTx(db, workflow)
}

func completeWorkflowReturn(ctx context.Context, db *gorm.DB, actor ActorContext, workflow *model.WorkflowInstance, formData model.FormData) error {
	assetID := workflow.BusinessID
	if assetID <= 0 {
		assetID = workflowFormInt64(workflow.FormData["asset_id"])
	}
	if assetID <= 0 {
		return NewConflictAIError(errors.New("return workflow has no asset"))
	}
	var asset model.ITAsset
	if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).First(&asset, assetID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return NewConflictAIError(errors.New("return asset no longer exists"))
		}
		return normalizeWorkflowActionError("load return asset", err)
	}
	if reason := workflowReturnStateIssue(workflow, &asset); reason != "" {
		return NewInvalidArgumentAIError(errors.New("回收流程已失效：" + reason))
	}
	if err := completeITReturnBoundComponents(db, workflow, actor.UserID, formData, asset.ID); err != nil {
		return err
	}
	fromUserID := asset.ResponsibleUserID
	fromDepartmentID := asset.ResponsibleDepartmentID
	asset.Status = model.ITAssetStatusIdle
	asset.ResponsibleUserID = nil
	asset.ResponsibleDepartmentID = nil
	asset.PendingUserID = nil
	asset.PendingDepartmentID = nil
	asset.PendingLocation = ""
	asset.ReturnRequestedByID = nil
	asset.ReturnRequestRemark = ""
	asset.ReturnRequestedAt = nil
	returnLocation := strings.TrimSpace(workflowFormString(formData["return_location"]))
	if returnLocation == "" {
		returnLocation = strings.TrimSpace(workflowFormString(workflow.FormData["return_location"]))
	}
	if returnLocation == "" {
		return NewInvalidArgumentAIError(errors.New("请选择归库位置"))
	}
	asset.Location = returnLocation
	if err := db.Save(&asset).Error; err != nil {
		return normalizeWorkflowActionError("save returned asset", err)
	}
	remark := strings.TrimSpace(workflowFormString(workflow.FormData["remark"]))
	if remark != "" {
		remark += "；"
	}
	remark += "归库位置：" + returnLocation
	flow := model.ITAssetFlow{
		ID: util.GenerateID(), AssetID: asset.ID, FlowType: model.ITFlowTypeReturn,
		FromUserID: fromUserID, FromDeptID: fromDepartmentID, OperatorID: actor.UserID,
		Reason: "资产归还确认", Remark: remark,
	}
	if err := db.Create(&flow).Error; err != nil {
		return normalizeWorkflowActionError("create return flow", err)
	}
	if err := SyncPendingInventoryTaskAssigneesTx(db, asset.ID); err != nil {
		return normalizeWorkflowActionError("sync returned asset inventory tasks", err)
	}
	if err := workflowEffectLog(ctx, db, actor, model.OpTypeWorkflowHandle, "workflow", workflow.ID,
		fmt.Sprintf("流程#%s", workflow.DisplayNo()),
		fmt.Sprintf("资产归还确认（流程#%s）：%s（归库位置：%s）", workflow.DisplayNo(), asset.AssetNo, returnLocation),
		map[string]any{"workflow_id": workflow.ID, "business_type": workflow.BusinessType, "asset_id": asset.ID, "asset_no": asset.AssetNo, "operator_id": actor.UserID, "return_location": returnLocation, "new_asset_status": model.ITAssetStatusIdle, "workflow_status": workflow.Status}); err != nil {
		return normalizeWorkflowActionError("write return detail audit", err)
	}
	return nil
}

func rejectWorkflowReturn(db *gorm.DB, workflow *model.WorkflowInstance) error {
	assetID := workflow.BusinessID
	if assetID <= 0 {
		assetID = workflowFormInt64(workflow.FormData["asset_id"])
	}
	if assetID <= 0 || workflow.InitiatorID <= 0 {
		return nil
	}
	result := db.Model(&model.ITAsset{}).
		Where("id = ? AND status = ? AND return_requested_by_id = ? AND responsible_user_id = ?", assetID, model.ITAssetStatusPendingReturn, workflow.InitiatorID, workflow.InitiatorID).
		Updates(map[string]any{
			"status": model.ITAssetStatusInUse, "return_requested_by_id": nil,
			"return_request_remark": "", "return_requested_at": nil,
			"pending_user_id": nil, "pending_department_id": nil, "pending_location": "",
		})
	if result.Error != nil {
		return normalizeWorkflowActionError("restore rejected return asset", result.Error)
	}
	return nil
}

func completeWorkflowTransfer(ctx context.Context, db *gorm.DB, actor ActorContext, workflow *model.WorkflowInstance, formData model.FormData) error {
	assetID := workflow.BusinessID
	if assetID <= 0 {
		assetID = workflowFormInt64(workflow.FormData["asset_id"])
	}
	if assetID <= 0 {
		return NewConflictAIError(errors.New("transfer workflow has no asset"))
	}
	var asset model.ITAsset
	if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).First(&asset, assetID).Error; err != nil {
		return normalizeWorkflowActionError("load transfer asset", err)
	}
	fromUserID := asset.ResponsibleUserID
	fromDepartmentID := asset.ResponsibleDepartmentID
	targetUserID := workflowFormInt64(workflow.FormData["target_user_id"])
	if targetUserID <= 0 {
		targetUserID = workflowFormInt64(workflow.FormData["to_user_id"])
	}
	targetDepartmentID := workflowFormInt64(workflow.FormData["target_department_id"])
	if targetDepartmentID <= 0 {
		targetDepartmentID = workflowFormInt64(workflow.FormData["to_department_id"])
	}
	if targetUserID <= 0 && asset.PendingUserID != nil {
		targetUserID = *asset.PendingUserID
	}
	if targetDepartmentID <= 0 && asset.PendingDepartmentID != nil {
		targetDepartmentID = *asset.PendingDepartmentID
	}
	if targetUserID > 0 {
		asset.ResponsibleUserID = &targetUserID
	}
	if targetDepartmentID > 0 {
		asset.ResponsibleDepartmentID = &targetDepartmentID
	}
	if location := strings.TrimSpace(workflowFormString(formData["target_location"])); location != "" {
		asset.Location = location
	} else if location = strings.TrimSpace(workflowFormString(workflow.FormData["target_location"])); location != "" {
		asset.Location = location
	} else if location = strings.TrimSpace(asset.PendingLocation); location != "" {
		asset.Location = location
	}
	asset.PendingUserID = nil
	asset.PendingDepartmentID = nil
	asset.PendingLocation = ""
	asset.Status = model.ITAssetStatusInUse
	if err := db.Save(&asset).Error; err != nil {
		return normalizeWorkflowActionError("save transferred asset", err)
	}
	flow := model.ITAssetFlow{
		ID: util.GenerateID(), AssetID: asset.ID, FlowType: model.ITFlowTypeTransfer,
		FromUserID: fromUserID, ToUserID: asset.ResponsibleUserID,
		FromDeptID: fromDepartmentID, ToDeptID: asset.ResponsibleDepartmentID,
		OperatorID: actor.UserID, Reason: "资产转移", Remark: strings.TrimSpace(workflowFormString(workflow.FormData["remark"])),
	}
	if err := db.Create(&flow).Error; err != nil {
		return normalizeWorkflowActionError("create transfer flow", err)
	}
	if err := SyncPendingInventoryTaskAssigneesTx(db, asset.ID); err != nil {
		return normalizeWorkflowActionError("sync transferred asset inventory tasks", err)
	}
	fromUserLabel, toUserLabel := "-", "-"
	if fromUserID != nil {
		fromUserLabel = strconv.FormatInt(*fromUserID, 10)
	}
	if asset.ResponsibleUserID != nil {
		toUserLabel = strconv.FormatInt(*asset.ResponsibleUserID, 10)
	}
	if err := workflowEffectLog(ctx, db, actor, model.OpTypeAssetTransfer, "workflow", workflow.ID,
		fmt.Sprintf("流程#%s", workflow.DisplayNo()),
		fmt.Sprintf("资产转移完成（流程#%s）：%s -> %s", workflow.DisplayNo(), fromUserLabel, toUserLabel),
		map[string]any{"workflow_id": workflow.ID, "business_type": workflow.BusinessType, "asset_id": asset.ID, "asset_no": asset.AssetNo, "from_user_id": fromUserID, "to_user_id": asset.ResponsibleUserID, "from_department_id": fromDepartmentID, "to_department_id": asset.ResponsibleDepartmentID, "location": asset.Location, "operator_id": actor.UserID, "workflow_status": workflow.Status}); err != nil {
		return normalizeWorkflowActionError("write transfer detail audit", err)
	}
	return nil
}

func rejectWorkflowTransfer(db *gorm.DB, workflow *model.WorkflowInstance) error {
	assetID := workflow.BusinessID
	if assetID <= 0 {
		assetID = workflowFormInt64(workflow.FormData["asset_id"])
	}
	if assetID <= 0 {
		return nil
	}
	updates := map[string]any{
		"status": model.ITAssetStatusInUse, "pending_user_id": nil,
		"pending_department_id": nil, "pending_location": "",
	}
	if fromUserID := workflowFormInt64(workflow.FormData["from_user_id"]); fromUserID > 0 {
		updates["responsible_user_id"] = fromUserID
	}
	if fromDepartmentID := workflowFormInt64(workflow.FormData["from_department_id"]); fromDepartmentID > 0 {
		updates["responsible_department_id"] = fromDepartmentID
	} else {
		updates["responsible_department_id"] = nil
	}
	if err := db.Model(&model.ITAsset{}).Where("id = ?", assetID).Updates(updates).Error; err != nil {
		return normalizeWorkflowActionError("restore rejected transfer asset", err)
	}
	return nil
}

func workflowPreview(validated validatedWorkflowAction) ActionPreview {
	workflow := validated.workflow
	return ActionPreview{
		Action:       "workflow." + validated.action,
		Title:        "处理工作流 " + workflow.DisplayNo(),
		ResourceType: "workflow", ResourceID: workflow.ID,
		ResourceVersion: workflowResourceVersion(workflow),
		NormalizedParams: map[string]any{
			"workflow_id": workflow.ID,
			"comment":     validated.comment, "form_data": validated.formData,
		},
		Summary: map[string]any{
			"workflow_id": workflow.ID, "display_no": workflow.DisplayNo(),
			"business_type": workflow.BusinessType, "status": workflow.Status,
			"current_step": workflow.CurrentStep, "current_role": validated.expectedRole,
			"action": validated.action, "comment": validated.comment,
		},
	}
}

func validateWorkflowResourceVersion(workflow model.WorkflowInstance, expected string, required bool) error {
	expected = strings.TrimSpace(expected)
	if expected == "" {
		if required {
			return NewInvalidArgumentAIError(errors.New("resource version is required"))
		}
		return nil
	}
	if expected != workflowResourceVersion(workflow) {
		return NewConflictAIError(errors.New("workflow resource version changed"))
	}
	return nil
}

func workflowResourceVersion(workflow model.WorkflowInstance) string {
	return fmt.Sprintf("%s:%s", workflow.ID, workflow.UpdatedAt.UTC().Format(time.RFC3339Nano))
}

func normalizeWorkflowActionError(operation string, err error) error {
	if err == nil {
		return nil
	}
	var aiErr *AIError
	if errors.As(err, &aiErr) {
		return aiErr
	}
	lower := strings.ToLower(err.Error())
	if strings.Contains(lower, "database is locked") || strings.Contains(lower, "database table is locked") {
		return NewConflictAIError(fmt.Errorf("%s: concurrent update", operation))
	}
	return NewDependencyBadGatewayAIError(fmt.Errorf("%s: %w", operation, err))
}

func workflowActionDescription(action, workflowID string, step int, comment string) string {
	label := "通过"
	if action == model.StepActionReject {
		label = "拒绝"
	}
	return fmt.Sprintf("%s工作流（流程#%s），步骤%d，备注：%s", label, workflowID, step, comment)
}

func firstActorRole(actor ActorContext) string {
	for _, role := range actor.EffectiveRoles {
		if role = strings.TrimSpace(role); role != "" {
			return role
		}
	}
	return model.RoleEmployee
}

func isWorkflowEmployeeConfirmation(workflow *model.WorkflowInstance) bool {
	if workflow == nil {
		return false
	}
	switch workflow.BusinessType {
	case model.BusinessTypeAssetReceive, model.BusinessTypeGeneralAssign, model.BusinessTypeAdminCheckout:
		return workflow.CurrentStep == 2
	case model.BusinessTypeTransfer:
		return workflow.CurrentStep > 1 || workflow.TotalSteps <= 1
	}
	return false
}

func intersectsInt64(left, right []int64) bool {
	set := make(map[int64]struct{}, len(left))
	for _, value := range left {
		if value > 0 {
			set[value] = struct{}{}
		}
	}
	for _, value := range right {
		if _, ok := set[value]; ok {
			return true
		}
	}
	return false
}

func cloneWorkflowFormData(source model.FormData) model.FormData {
	if source == nil {
		return model.FormData{}
	}
	result := make(model.FormData, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}

func workflowFormString(value any) string {
	if value == nil {
		return ""
	}
	text, ok := value.(string)
	if ok {
		return text
	}
	return fmt.Sprintf("%v", value)
}
