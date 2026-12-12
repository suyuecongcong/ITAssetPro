package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"ITAssetPro/internal/model"

	"gorm.io/gorm"
)

const (
	maxAIWorkflowCandidateScan = 200
	maxAIWorkflowTotalScan     = 1000
)

type SafeWorkflowSummary struct {
	ID           string    `json:"id"`
	BusinessType string    `json:"business_type"`
	CurrentStep  int       `json:"current_step"`
	CurrentRole  string    `json:"current_role"`
	Status       string    `json:"status"`
	CreatedAt    time.Time `json:"created_at"`
}

type SafeWorkflowStep struct {
	StepNo    int        `json:"step_no"`
	Role      string     `json:"role"`
	Action    string     `json:"action,omitempty"`
	HandledAt *time.Time `json:"handled_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

type SafeWorkflowDetail struct {
	ID           string             `json:"id"`
	BusinessType string             `json:"business_type"`
	CurrentStep  int                `json:"current_step"`
	CurrentRole  string             `json:"current_role"`
	TotalSteps   int                `json:"total_steps"`
	Status       string             `json:"status"`
	CreatedAt    time.Time          `json:"created_at"`
	UpdatedAt    time.Time          `json:"updated_at"`
	Steps        []SafeWorkflowStep `json:"steps"`
}

type AIWorkflowQueryService struct {
	DB *gorm.DB
}

func (s *AIWorkflowQueryService) ListMyPending(ctx context.Context, actor ActorContext, limit int) ([]SafeWorkflowSummary, error) {
	db, err := s.queryDB(actor)
	if err != nil {
		return nil, err
	}
	limit, err = normalizeQueryLimit(limit, 20)
	if err != nil {
		return nil, err
	}
	result := make([]SafeWorkflowSummary, 0, limit)
	admin := actorHasRole(actor.EffectiveRoles, model.RoleAdmin)
	var cursorCreatedAt time.Time
	var cursorID string
	scanned := 0
	for scanned < maxAIWorkflowTotalScan {
		batchLimit := min(maxAIWorkflowCandidateScan, maxAIWorkflowTotalScan-scanned)
		query := pendingWorkflowCandidateQuery(db.WithContext(ctx), actor, admin, cursorCreatedAt, cursorID)
		var workflows []model.WorkflowInstance
		if findErr := query.Limit(batchLimit).Find(&workflows).Error; findErr != nil {
			return nil, workflowQueryDependencyError("load pending workflows", findErr)
		}
		if len(workflows) == 0 {
			return result, nil
		}
		scanned += len(workflows)
		last := workflows[len(workflows)-1]
		cursorCreatedAt, cursorID = last.CreatedAt, last.ID

		if admin {
			for i := range workflows {
				result = append(result, safeWorkflowSummary(workflows[i]))
				if len(result) == limit {
					return result, nil
				}
			}
		} else {
			auth, authorizationErr := loadWorkflowAuthorizationSnapshot(ctx, db, workflows)
			if authorizationErr != nil {
				return nil, authorizationErr
			}
			for i := range workflows {
				if !workflowActorCanHandleWithSnapshot(actor, &workflows[i], auth) {
					continue
				}
				result = append(result, safeWorkflowSummary(workflows[i]))
				if len(result) == limit {
					return result, nil
				}
			}
		}
		if len(workflows) < batchLimit {
			return result, nil
		}
	}

	var remaining model.WorkflowInstance
	err = pendingWorkflowCandidateQuery(db.WithContext(ctx), actor, admin, cursorCreatedAt, cursorID).
		Select("id").
		Limit(1).
		Take(&remaining).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return result, nil
	}
	if err != nil {
		return nil, workflowQueryDependencyError("check pending workflow scan bound", err)
	}
	return nil, NewDependencyBadGatewayAIError(errors.New("pending workflow authorization scan limit exceeded"))
}

func pendingWorkflowCandidateQuery(db *gorm.DB, actor ActorContext, admin bool, cursorCreatedAt time.Time, cursorID string) *gorm.DB {
	query := db.Model(&model.WorkflowInstance{}).
		Where("status = ?", model.WorkflowStatusPending).
		Where("asset_type = ? AND business_type IN ?", model.AssetTypeIT, aiITWorkflowBusinessTypes)
	if !admin {
		query = applyWorkflowCandidateScope(query, actor)
	}
	if !cursorCreatedAt.IsZero() {
		query = query.Where("created_at < ? OR (created_at = ? AND id > ?)", cursorCreatedAt, cursorCreatedAt, cursorID)
	}
	return query.Order("created_at DESC, id ASC")
}

func (s *AIWorkflowQueryService) GetMyWorkflowDetail(ctx context.Context, actor ActorContext, workflowID string) (SafeWorkflowDetail, error) {
	db, err := s.queryDB(actor)
	if err != nil {
		return SafeWorkflowDetail{}, err
	}
	workflowID = strings.TrimSpace(workflowID)
	if workflowID == "" || len(workflowID) > 32 {
		return SafeWorkflowDetail{}, NewInvalidArgumentAIError(errors.New("workflow identifier is required and must be at most 32 characters"))
	}
	var workflow model.WorkflowInstance
	if err := db.WithContext(ctx).
		Preload("Steps", func(query *gorm.DB) *gorm.DB { return query.Order("step_no ASC, id ASC") }).
		Where("id = ?", workflowID).First(&workflow).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return SafeWorkflowDetail{}, NewNotFoundAIError(errors.New("workflow not found"))
		}
		return SafeWorkflowDetail{}, workflowQueryDependencyError("load workflow", err)
	}
	if err := validateAIWorkflowScope(workflow); err != nil {
		return SafeWorkflowDetail{}, err
	}
	if workflow.Status == model.WorkflowStatusPending {
		if actorHasRole(actor.EffectiveRoles, model.RoleAdmin) {
			return safeWorkflowDetail(workflow), nil
		}
		auth, err := loadWorkflowAuthorizationSnapshot(ctx, db, []model.WorkflowInstance{workflow})
		if err != nil {
			return SafeWorkflowDetail{}, err
		}
		if !workflowActorCanHandleWithSnapshot(actor, &workflow, auth) {
			return SafeWorkflowDetail{}, NewForbiddenAIError(errors.New("actor is not the current workflow handler"))
		}
	} else if !workflowActorHasCompletedAccess(actor, &workflow) {
		return SafeWorkflowDetail{}, NewForbiddenAIError(errors.New("actor has no workflow involvement"))
	}
	return safeWorkflowDetail(workflow), nil
}

func (s *AIWorkflowQueryService) queryDB(actor ActorContext) (*gorm.DB, error) {
	if s == nil || s.DB == nil {
		return nil, NewDependencyBadGatewayAIError(errors.New("workflow query database is unavailable"))
	}
	if actor.UserID <= 0 || actor.AuthenticatedAt.IsZero() {
		return nil, NewUnauthenticatedAIError(errors.New("invalid actor context"))
	}
	return s.DB, nil
}

func applyWorkflowCandidateScope(query *gorm.DB, actor ActorContext) *gorm.DB {
	roles := make([]string, 0, len(actor.EffectiveRoles))
	for _, role := range actor.EffectiveRoles {
		if role = strings.TrimSpace(role); role != "" {
			roles = append(roles, role)
		}
	}
	conditions := []string{
		"initiator_id = ?",
		"EXISTS (SELECT 1 FROM workflow_delegations wd WHERE wd.workflow_id = workflow_instances.id AND wd.step_no = workflow_instances.current_step AND wd.id = (SELECT MAX(wd2.id) FROM workflow_delegations wd2 WHERE wd2.workflow_id = wd.workflow_id AND wd2.step_no = wd.step_no) AND wd.to_user_id = ?)",
		"EXISTS (SELECT 1 FROM workflow_steps ws WHERE ws.instance_id = workflow_instances.id AND ws.step_no = workflow_instances.current_step AND ws.handler_id = ? AND ws.handled_at IS NULL AND (ws.action = '' OR ws.action IS NULL))",
		"EXISTS (SELECT 1 FROM inventory_tasks it WHERE it.id = workflow_instances.business_id AND it.assignee_id = ?)",
		"business_type IN ?",
	}
	args := []any{actor.UserID, actor.UserID, actor.UserID, actor.UserID, []string{
		model.BusinessTypePurchaseEntry, model.BusinessTypePurchaseEntryGeneral, model.BusinessTypePurchaseEntryLowValue, model.BusinessTypeTransfer,
		model.BusinessTypeGeneralAssign, model.BusinessTypeAssetReceive, model.BusinessTypeInventory,
		model.BusinessTypeAdminCheckout, model.BusinessTypeIntangibleAssign, model.BusinessTypeAssetStatusChange,
	}}
	if len(roles) > 0 {
		conditions = append(conditions, "current_role IN ?")
		args = append(args, roles)
		conditions = append(conditions, "EXISTS (SELECT 1 FROM workflow_steps wr WHERE wr.instance_id = workflow_instances.id AND wr.step_no = workflow_instances.current_step AND wr.role IN ?)")
		args = append(args, roles)
		if actorHasRole(roles, model.RoleAssetAdmin) || actorHasRole(roles, model.RoleITEngineer) {
			conditions = append(conditions, "business_type IN ?")
			args = append(args, []string{model.BusinessTypeRepair, model.BusinessTypeReturn, model.BusinessTypeInventory, model.BusinessTypeAssetReceive})
		}
	}
	return query.Where("("+strings.Join(conditions, " OR ")+")", args...)
}

type workflowAuthorizationSnapshot struct {
	delegationByKey      map[string]model.WorkflowDelegation
	currentStepsByID     map[string][]model.WorkflowStep
	factsByWorkflowID    map[string]model.WorkflowAssignmentFacts
	departmentByWorkflow map[string]int64
	locationByWorkflow   map[string]string
	departmentParents    map[int64]int64
	departmentRoles      map[int64]map[string][]int64
	departmentITUsers    map[int64][]int64
	locations            []model.PersonnelStorageLocation
}

func workflowActorCanHandleWithSnapshot(actor ActorContext, workflow *model.WorkflowInstance, auth *workflowAuthorizationSnapshot) bool {
	if workflow == nil || workflow.Status != model.WorkflowStatusPending {
		return false
	}
	if actorHasRole(actor.EffectiveRoles, model.RoleAdmin) {
		return true
	}

	steps := workflow.Steps
	if auth != nil && len(auth.currentStepsByID[workflow.ID]) > 0 {
		steps = auth.currentStepsByID[workflow.ID]
	}
	currentRole := strings.TrimSpace(workflow.CurrentRole)
	if currentRole == "" {
		for _, step := range steps {
			if step.StepNo == workflow.CurrentStep {
				currentRole = strings.TrimSpace(step.Role)
				break
			}
		}
	}
	if auth != nil {
		if delegation, ok := auth.delegationByKey[workflowDelegationKey(workflow.ID, workflow.CurrentStep)]; ok && strings.TrimSpace(delegation.Role) == currentRole {
			return delegation.ToUserID == actor.UserID
		}
	}
	explicitHandlers := make([]int64, 0)
	for i := range steps {
		step := &steps[i]
		if step.StepNo != workflow.CurrentStep || step.HandlerID == nil || step.HandledAt != nil || strings.TrimSpace(step.Action) != "" {
			continue
		}
		explicitHandlers = append(explicitHandlers, *step.HandlerID)
	}
	if len(explicitHandlers) > 0 {
		return containsInt64(explicitHandlers, actor.UserID)
	}

	facts := model.WorkflowAssignmentFacts{}
	if auth != nil {
		facts = auth.factsByWorkflowID[workflow.ID]
	}
	assignedIDs, restricted := model.ResolveWorkflowStepAssigneeUserIDsWithFacts(workflow, facts)
	if restricted {
		return containsInt64(assignedIDs, actor.UserID)
	}
	if containsInt64(assignedIDs, actor.UserID) {
		return true
	}
	pendingRoles := resolveAIWorkflowPendingRoles(workflow)
	if len(pendingRoles) == 0 && currentRole != "" {
		pendingRoles = []string{currentRole}
	}
	locationConfigured := false
	locationAssigned := false
	if auth != nil {
		for _, role := range pendingRoles {
			assigned, configured := workflowLocationRoleAssignment(auth.locations, auth.locationByWorkflow[workflow.ID], role, actor.UserID)
			if !configured {
				continue
			}
			locationConfigured = true
			if assigned && actorHasRole(actor.EffectiveRoles, role) {
				locationAssigned = true
			}
		}
	}
	if locationConfigured {
		return locationAssigned
	}
	for _, role := range pendingRoles {
		if !actorHasRole(actor.EffectiveRoles, role) {
			continue
		}
		if role == model.RoleEmployee {
			return workflow.InitiatorID == actor.UserID
		}
		if auth == nil {
			continue
		}
		if workflowDepartmentRoleAssigned(auth, auth.departmentByWorkflow[workflow.ID], role, actor.UserID) {
			return true
		}
	}
	return false
}

func loadWorkflowAuthorizationSnapshot(ctx context.Context, db *gorm.DB, workflows []model.WorkflowInstance) (*workflowAuthorizationSnapshot, error) {
	auth := &workflowAuthorizationSnapshot{
		delegationByKey: make(map[string]model.WorkflowDelegation), currentStepsByID: make(map[string][]model.WorkflowStep), factsByWorkflowID: make(map[string]model.WorkflowAssignmentFacts),
		departmentByWorkflow: make(map[string]int64), locationByWorkflow: make(map[string]string), departmentParents: make(map[int64]int64),
		departmentRoles: make(map[int64]map[string][]int64), departmentITUsers: make(map[int64][]int64),
	}
	if len(workflows) == 0 {
		return auth, nil
	}
	workflowIDs := make([]string, 0, len(workflows))
	assetIDs, taskIDs, userIDs, targetDepartmentIDs := make([]int64, 0), make([]int64, 0), make([]int64, 0), make([]int64, 0)
	for i := range workflows {
		workflow := &workflows[i]
		workflowIDs = append(workflowIDs, workflow.ID)
		userIDs = append(userIDs, workflow.InitiatorID)
		assetID := workflow.BusinessID
		if workflow.BusinessType == model.BusinessTypeInventory {
			taskIDs = append(taskIDs, workflow.BusinessID, workflowFormInt64(workflow.FormData["task_id"]))
			assetID = workflowFormInt64(workflow.FormData["asset_id"])
		} else if formAssetID := workflowFormInt64(workflow.FormData["asset_id"]); formAssetID > 0 {
			assetID = formAssetID
		}
		assetIDs = append(assetIDs, assetID)
		targetDepartmentIDs = append(targetDepartmentIDs, workflowFormInt64(workflow.FormData["target_department_id"]))
	}

	var currentSteps []model.WorkflowStep
	if err := db.WithContext(ctx).Table("workflow_steps ws").Select("ws.*").Joins("JOIN workflow_instances wi ON wi.id = ws.instance_id AND wi.current_step = ws.step_no").Where("ws.instance_id IN ?", workflowIDs).Order("ws.id ASC").Limit(maxAIWorkflowCandidateScan * 2).Scan(&currentSteps).Error; err != nil {
		return nil, workflowQueryDependencyError("load current workflow steps", err)
	}
	for _, step := range currentSteps {
		auth.currentStepsByID[step.InstanceID] = append(auth.currentStepsByID[step.InstanceID], step)
	}

	var delegations []model.WorkflowDelegation
	latestDelegationIDs := db.WithContext(ctx).Table("workflow_delegations wd2").Select("MAX(wd2.id)").Joins("JOIN workflow_instances wi2 ON wi2.id = wd2.workflow_id AND wi2.current_step = wd2.step_no").Where("wd2.workflow_id IN ?", workflowIDs).Group("wd2.workflow_id, wd2.step_no")
	if err := db.WithContext(ctx).Where("id IN (?)", latestDelegationIDs).Order("id DESC").Limit(maxAIWorkflowCandidateScan).Find(&delegations).Error; err != nil {
		return nil, workflowQueryDependencyError("load workflow delegations", err)
	}
	for _, delegation := range delegations {
		key := workflowDelegationKey(delegation.WorkflowID, delegation.StepNo)
		if _, exists := auth.delegationByKey[key]; !exists {
			auth.delegationByKey[key] = delegation
		}
	}

	assets := make(map[int64]model.ITAsset)
	if ids := uniqueAIWorkflowIDs(assetIDs); len(ids) > 0 {
		var rows []model.ITAsset
		if err := db.WithContext(ctx).Select("id", "responsible_department_id", "pending_department_id", "responsible_user_id", "pending_user_id", "location", "pending_location").Where("id IN ?", ids).Find(&rows).Error; err != nil {
			return nil, workflowQueryDependencyError("load workflow assets", err)
		}
		for _, asset := range rows {
			assets[asset.ID] = asset
			if asset.ResponsibleUserID != nil {
				userIDs = append(userIDs, *asset.ResponsibleUserID)
			}
			if asset.PendingUserID != nil {
				userIDs = append(userIDs, *asset.PendingUserID)
			}
		}
	}

	tasks := make(map[int64]model.InventoryTask)
	if ids := uniqueAIWorkflowIDs(taskIDs); len(ids) > 0 {
		var rows []model.InventoryTask
		if err := db.WithContext(ctx).Select("id", "assignee_id").Where("id IN ?", ids).Find(&rows).Error; err != nil {
			return nil, workflowQueryDependencyError("load workflow inventory assignments", err)
		}
		for _, task := range rows {
			tasks[task.ID] = task
			userIDs = append(userIDs, task.AssigneeID)
		}
	}

	userDepartments := make(map[int64]int64)
	activeUsersByDepartment := make(map[int64][]int64)
	userQuery := db.WithContext(ctx).Model(&model.User{}).Select("id", "department_id").Where("status = ?", model.UserStatusActive)
	ids, deptIDs := uniqueAIWorkflowIDs(userIDs), uniqueAIWorkflowIDs(targetDepartmentIDs)
	if len(ids) > 0 || len(deptIDs) > 0 {
		if len(ids) > 0 && len(deptIDs) > 0 {
			userQuery = userQuery.Where("id IN ? OR department_id IN ?", ids, deptIDs)
		} else if len(ids) > 0 {
			userQuery = userQuery.Where("id IN ?", ids)
		} else {
			userQuery = userQuery.Where("department_id IN ?", deptIDs)
		}
		var users []model.User
		if err := userQuery.Find(&users).Error; err != nil {
			return nil, workflowQueryDependencyError("load workflow users", err)
		}
		for _, user := range users {
			if user.DepartmentID != nil {
				userDepartments[user.ID] = *user.DepartmentID
				activeUsersByDepartment[*user.DepartmentID] = append(activeUsersByDepartment[*user.DepartmentID], user.ID)
			}
		}
	}

	var departments []model.Department
	if err := db.WithContext(ctx).Select("id", "parent_id").Find(&departments).Error; err != nil {
		return nil, workflowQueryDependencyError("load workflow departments", err)
	}
	for _, department := range departments {
		if department.ParentID != nil {
			auth.departmentParents[department.ID] = *department.ParentID
		}
	}

	relevantDepartments := make([]int64, 0)
	roleSet := make(map[string]struct{})
	for i := range workflows {
		workflow := &workflows[i]
		assetID := workflow.BusinessID
		if workflow.BusinessType == model.BusinessTypeInventory {
			assetID = workflowFormInt64(workflow.FormData["asset_id"])
		} else if id := workflowFormInt64(workflow.FormData["asset_id"]); id > 0 {
			assetID = id
		}
		asset := assets[assetID]
		facts := model.WorkflowAssignmentFacts{}
		if asset.PendingUserID != nil {
			facts.AssetPendingUserID = *asset.PendingUserID
		}
		taskID := workflow.BusinessID
		if id := workflowFormInt64(workflow.FormData["task_id"]); id > 0 {
			taskID = id
		}
		facts.InventoryAssigneeID = tasks[taskID].AssigneeID
		facts.TargetDepartmentUserIDs = activeUsersByDepartment[workflowFormInt64(workflow.FormData["target_department_id"])]
		auth.factsByWorkflowID[workflow.ID] = facts
		departmentID := workflowDepartmentID(workflow, asset, userDepartments)
		auth.departmentByWorkflow[workflow.ID] = departmentID
		for current, seen := departmentID, map[int64]struct{}{}; current > 0; current = auth.departmentParents[current] {
			if _, exists := seen[current]; exists {
				break
			}
			seen[current] = struct{}{}
			relevantDepartments = append(relevantDepartments, current)
		}
		auth.locationByWorkflow[workflow.ID] = workflowLocationValue(workflow, asset)
		for _, role := range resolveAIWorkflowPendingRoles(workflow) {
			roleSet[role] = struct{}{}
		}
	}

	relevantDepartments = uniqueAIWorkflowIDs(relevantDepartments)
	roles := make([]string, 0, len(roleSet))
	for role := range roleSet {
		roles = append(roles, role)
	}
	if len(relevantDepartments) > 0 && len(roles) > 0 {
		var assignments []model.DepartmentRoleAssignment
		if err := db.WithContext(ctx).Table("department_role_assignments dra").Select("dra.*").Joins("JOIN users u ON u.id = dra.user_id AND u.deleted_at IS NULL").Where("dra.department_id IN ? AND dra.role IN ? AND u.status = ?", relevantDepartments, roles, model.UserStatusActive).Scan(&assignments).Error; err != nil {
			return nil, workflowQueryDependencyError("load workflow department role assignments", err)
		}
		for _, assignment := range assignments {
			if auth.departmentRoles[assignment.DepartmentID] == nil {
				auth.departmentRoles[assignment.DepartmentID] = make(map[string][]int64)
			}
			auth.departmentRoles[assignment.DepartmentID][assignment.Role] = append(auth.departmentRoles[assignment.DepartmentID][assignment.Role], assignment.UserID)
		}
		var itAssignments []model.DepartmentITEngineerAssignment
		if err := db.WithContext(ctx).Table("department_it_engineer_assignments dit").Select("dit.*").Joins("JOIN users u ON u.id = dit.user_id AND u.deleted_at IS NULL").Where("dit.department_id IN ? AND u.status = ?", relevantDepartments, model.UserStatusActive).Scan(&itAssignments).Error; err != nil {
			return nil, workflowQueryDependencyError("load workflow IT assignments", err)
		}
		for _, assignment := range itAssignments {
			auth.departmentITUsers[assignment.DepartmentID] = append(auth.departmentITUsers[assignment.DepartmentID], assignment.UserID)
		}
	}

	var setting model.AppSetting
	if err := db.WithContext(ctx).Where("key = ?", model.PersonnelStorageLocationSettingKey).First(&setting).Error; err == nil {
		_ = json.Unmarshal([]byte(setting.Value), &auth.locations)
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, workflowQueryDependencyError("load workflow location assignments", err)
	}
	return auth, nil
}

func uniqueAIWorkflowIDs(values []int64) []int64 {
	seen := make(map[int64]struct{}, len(values))
	result := make([]int64, 0, len(values))
	for _, value := range values {
		if value > 0 {
			if _, ok := seen[value]; !ok {
				seen[value] = struct{}{}
				result = append(result, value)
			}
		}
	}
	return result
}

func workflowDelegationKey(workflowID string, stepNo int) string {
	return strings.TrimSpace(workflowID) + "#" + strconv.Itoa(stepNo)
}

func workflowDepartmentID(workflow *model.WorkflowInstance, asset model.ITAsset, userDepartments map[int64]int64) int64 {
	for _, key := range []string{"pending_department_id", "responsible_department_id", "department_id", "target_department_id", "pending_department"} {
		if id := workflowFormInt64(workflow.FormData[key]); id > 0 {
			return id
		}
	}
	if asset.PendingDepartmentID != nil && *asset.PendingDepartmentID > 0 {
		return *asset.PendingDepartmentID
	}
	if asset.ResponsibleDepartmentID != nil && *asset.ResponsibleDepartmentID > 0 {
		return *asset.ResponsibleDepartmentID
	}
	return userDepartments[workflow.InitiatorID]
}

func workflowLocationValue(workflow *model.WorkflowInstance, asset model.ITAsset) string {
	for _, key := range []string{"pending_location", "target_location", "target_storage_location", "asset_location", "location", "return_location"} {
		if value := strings.TrimSpace(fmt.Sprintf("%v", workflow.FormData[key])); value != "" && value != "<nil>" {
			return value
		}
	}
	if value := strings.TrimSpace(asset.PendingLocation); value != "" {
		return value
	}
	return strings.TrimSpace(asset.Location)
}

func workflowDepartmentRoleAssigned(auth *workflowAuthorizationSnapshot, departmentID int64, role string, userID int64) bool {
	seen := map[int64]struct{}{}
	for current := departmentID; current > 0; current = auth.departmentParents[current] {
		if _, exists := seen[current]; exists {
			return false
		}
		seen[current] = struct{}{}
		if role == model.RoleITEngineer && len(auth.departmentITUsers[current]) > 0 {
			return containsInt64(auth.departmentITUsers[current], userID)
		}
		if users := auth.departmentRoles[current][role]; len(users) > 0 {
			return containsInt64(users, userID)
		}
	}
	return false
}

func workflowLocationRoleAssignment(locations []model.PersonnelStorageLocation, location, role string, userID int64) (bool, bool) {
	location = strings.ToLower(strings.TrimSpace(location))
	if location == "" || !model.IsLocationScopedRole(role) {
		return false, false
	}
	byName := make(map[string]model.PersonnelStorageLocation, len(locations))
	currentName := ""
	for _, candidate := range locations {
		name := strings.ToLower(strings.TrimSpace(candidate.Name))
		if name == "" {
			continue
		}
		byName[name] = candidate
		if (location == name || strings.HasPrefix(location, name+"-")) && len(name) > len(currentName) {
			currentName = name
		}
	}
	seen := map[string]struct{}{}
	for currentName != "" {
		if _, exists := seen[currentName]; exists {
			return false, false
		}
		seen[currentName] = struct{}{}
		candidate, ok := byName[currentName]
		if !ok {
			return false, false
		}
		if users := candidate.RoleAssignments[role]; len(users) > 0 {
			return containsInt64(users, userID), true
		}
		parent := strings.ToLower(strings.TrimSpace(candidate.ParentName))
		if parent == "" {
			if index := strings.LastIndex(currentName, "-"); index > 0 {
				parent = currentName[:index]
			}
		}
		currentName = parent
	}
	return false, false
}

func resolveAIWorkflowPendingRoles(workflow *model.WorkflowInstance) []string {
	if workflow == nil {
		return nil
	}
	roles := []string{strings.TrimSpace(workflow.CurrentRole)}
	switch workflow.BusinessType {
	case model.BusinessTypeRepair, model.BusinessTypeReturn:
		if workflow.CurrentStep == 2 {
			roles = append(roles, model.RoleAssetAdmin, model.RoleITEngineer)
		}
	case model.BusinessTypeInventory:
		if workflow.CurrentStep == 1 {
			roles = append(roles, model.RoleAssetAdmin, model.RoleITEngineer)
		}
	case model.BusinessTypeAssetReceive:
		if workflow.CurrentStep == 1 {
			roles = append(roles, model.RoleAssetAdmin, model.RoleITEngineer)
		}
	}
	seen := make(map[string]struct{}, len(roles))
	result := make([]string, 0, len(roles))
	for _, role := range roles {
		role = strings.TrimSpace(role)
		if role == "" {
			continue
		}
		if _, exists := seen[role]; exists {
			continue
		}
		seen[role] = struct{}{}
		result = append(result, role)
	}
	return result
}

func workflowFormInt64(value any) int64 {
	switch typed := value.(type) {
	case int64:
		return typed
	case int:
		return int64(typed)
	case int32:
		return int64(typed)
	case uint64:
		if typed <= uint64(^uint64(0)>>1) {
			return int64(typed)
		}
	case uint:
		return int64(typed)
	case float64:
		return int64(typed)
	case float32:
		return int64(typed)
	case json.Number:
		parsed, _ := typed.Int64()
		return parsed
	case string:
		parsed, _ := strconv.ParseInt(strings.TrimSpace(typed), 10, 64)
		return parsed
	}
	return 0
}

func containsInt64(values []int64, target int64) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func workflowActorHasCompletedAccess(actor ActorContext, workflow *model.WorkflowInstance) bool {
	if workflow == nil {
		return false
	}
	if workflow.InitiatorID == actor.UserID {
		return true
	}
	for i := range workflow.Steps {
		if workflow.Steps[i].HandlerID != nil && *workflow.Steps[i].HandlerID == actor.UserID {
			return true
		}
	}
	return false
}

func safeWorkflowSummary(workflow model.WorkflowInstance) SafeWorkflowSummary {
	currentRole := strings.TrimSpace(workflow.CurrentRole)
	return SafeWorkflowSummary{
		ID: workflow.ID, BusinessType: workflow.BusinessType, CurrentStep: workflow.CurrentStep,
		CurrentRole: currentRole, Status: workflow.Status, CreatedAt: workflow.CreatedAt,
	}
}

func safeWorkflowDetail(workflow model.WorkflowInstance) SafeWorkflowDetail {
	summary := safeWorkflowSummary(workflow)
	steps := make([]SafeWorkflowStep, 0, len(workflow.Steps))
	for _, step := range workflow.Steps {
		steps = append(steps, SafeWorkflowStep{
			StepNo: step.StepNo, Role: step.Role, Action: step.Action,
			HandledAt: step.HandledAt, CreatedAt: step.CreatedAt,
		})
	}
	return SafeWorkflowDetail{
		ID: summary.ID, BusinessType: summary.BusinessType, CurrentStep: summary.CurrentStep,
		CurrentRole: summary.CurrentRole, TotalSteps: workflow.TotalSteps, Status: summary.Status,
		CreatedAt: workflow.CreatedAt, UpdatedAt: workflow.UpdatedAt, Steps: steps,
	}
}

func workflowQueryDependencyError(operation string, err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return NewDependencyTimeoutAIError(fmt.Errorf("%s: %w", operation, err))
	}
	return NewDependencyBadGatewayAIError(fmt.Errorf("%s: %w", operation, err))
}
