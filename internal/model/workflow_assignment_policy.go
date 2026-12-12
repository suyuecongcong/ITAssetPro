package model

import (
	"encoding/json"
	"strconv"
	"strings"

	"gorm.io/gorm"
)

// WorkflowAssignmentFacts contains assignment data loaded outside the policy
// evaluator so list callers can batch database access.
type WorkflowAssignmentFacts struct {
	AssetPendingUserID      int64
	InventoryAssigneeID     int64
	TargetDepartmentUserIDs []int64
}

// ResolveWorkflowStepAssigneeUserIDs loads any required assignment facts and
// resolves users explicitly selected by the business data for the current step.
func ResolveWorkflowStepAssigneeUserIDs(instance *WorkflowInstance) (ids []int64, restricted bool) {
	if instance == nil {
		return nil, false
	}
	facts := WorkflowAssignmentFacts{}
	switch instance.BusinessType {
	case BusinessTypeAssetReceive:
		assetID := instance.BusinessID
		if assetID <= 0 {
			assetID = workflowPolicyInt64(instance.FormData["asset_id"])
		}
		if instance.CurrentStep == 2 && workflowPolicyInt64(instance.FormData["pending_user_id"]) <= 0 && assetID > 0 && DB != nil {
			var asset ITAsset
			if err := DB.Select("pending_user_id").First(&asset, assetID).Error; err == nil && asset.PendingUserID != nil {
				facts.AssetPendingUserID = *asset.PendingUserID
			}
		}
	case BusinessTypeInventory:
		taskID := instance.BusinessID
		if taskID <= 0 {
			taskID = workflowPolicyInt64(instance.FormData["task_id"])
		}
		if taskID > 0 && DB != nil {
			var task InventoryTask
			if err := DB.Select("assignee_id").First(&task, taskID).Error; err == nil {
				facts.InventoryAssigneeID = task.AssigneeID
			}
		}
	case BusinessTypeIntangibleAssign:
		if instance.CurrentStep == 2 && workflowPolicyInt64(instance.FormData["target_user_id"]) <= 0 {
			targetDepartmentID := workflowPolicyInt64(instance.FormData["target_department_id"])
			if targetDepartmentID > 0 && DB != nil {
				_ = DB.Model(&User{}).
					Where("department_id = ? AND status = ?", targetDepartmentID, UserStatusActive).
					Order("id ASC").
					Pluck("id", &facts.TargetDepartmentUserIDs).Error
			}
		}
	}
	return ResolveWorkflowStepAssigneeUserIDsWithFacts(instance, facts)
}

// ResolveWorkflowStepAssigneeUserIDsWithFacts evaluates assignment policy
// without database access. restricted is true when non-admin users outside the
// resolved set must not handle the step.
func ResolveWorkflowStepAssigneeUserIDsWithFacts(instance *WorkflowInstance, facts WorkflowAssignmentFacts) (ids []int64, restricted bool) {
	return resolveWorkflowStepAssigneeUserIDsWithFacts(instance, facts, "", true)
}

func ResolveWorkflowStepAssigneeUserIDsWithFactsAndDB(db *gorm.DB, instance *WorkflowInstance, facts WorkflowAssignmentFacts) (ids []int64, restricted bool) {
	role := ""
	if instance != nil && instance.BusinessType == BusinessTypeTransfer && strings.TrimSpace(instance.CurrentRole) == "" {
		role = instance.GetCurrentStepRoleWithDB(db)
	}
	return resolveWorkflowStepAssigneeUserIDsWithFacts(instance, facts, role, false)
}

func resolveWorkflowStepAssigneeUserIDsWithFacts(instance *WorkflowInstance, facts WorkflowAssignmentFacts, resolvedRole string, allowGlobalRoleFallback bool) (ids []int64, restricted bool) {
	if instance == nil {
		return nil, false
	}

	switch instance.BusinessType {
	case BusinessTypePurchaseEntry, BusinessTypePurchaseEntryGeneral, BusinessTypePurchaseEntryLowValue:
		if instance.CurrentStep == 4 || (instance.CurrentStep == 1 && workflowPolicyString(instance.FormData["withdraw_mode"]) == "rollback") {
			return workflowPolicyUniqueIDs([]int64{instance.InitiatorID}), true
		}
	case BusinessTypeTransfer:
		if workflowPolicyIsTransferConfirmationStepWithRole(instance, resolvedRole, allowGlobalRoleFallback) {
			return workflowPolicyUniqueIDs([]int64{workflowPolicyTargetUserID(instance.FormData)}), true
		}
	case BusinessTypeGeneralAssign:
		if instance.CurrentStep == 2 {
			return workflowPolicyUniqueIDs([]int64{workflowPolicyInt64(instance.FormData["target_user_id"])}), true
		}
	case BusinessTypeAssetReceive:
		if instance.CurrentStep == 2 {
			pendingUserID := workflowPolicyInt64(instance.FormData["pending_user_id"])
			if pendingUserID <= 0 {
				pendingUserID = facts.AssetPendingUserID
			}
			return workflowPolicyUniqueIDs([]int64{pendingUserID}), true
		}
		if instance.CurrentStep >= 3 {
			reviewerID := workflowPolicyInt64(instance.FormData["asset_receive_reviewer_user_id"])
			if reviewerID <= 0 {
				reviewerID = instance.InitiatorID
			}
			return workflowPolicyUniqueIDs([]int64{reviewerID}), true
		}
	case BusinessTypeInventory:
		return workflowPolicyUniqueIDs([]int64{facts.InventoryAssigneeID}), false
	case BusinessTypeAdminCheckout:
		if instance.CurrentStep == 2 {
			return workflowPolicyUniqueIDs([]int64{workflowPolicyInt64(instance.FormData["target_user_id"])}), true
		}
	case BusinessTypeIntangibleAssign:
		if instance.CurrentStep != 2 {
			break
		}
		if targetUserID := workflowPolicyInt64(instance.FormData["target_user_id"]); targetUserID > 0 {
			return []int64{targetUserID}, true
		}
		if targetDepartmentID := workflowPolicyInt64(instance.FormData["target_department_id"]); targetDepartmentID > 0 {
			return workflowPolicyUniqueIDs(facts.TargetDepartmentUserIDs), true
		}
		if strings.TrimSpace(workflowPolicyString(instance.FormData["target_storage_location"])) == "" {
			return nil, true
		}
	}

	return nil, false
}

// ResolveWorkflowPendingRoles returns the role groups that the handling endpoint
// accepts for the current step. Explicitly assigned users are resolved separately.
func ResolveWorkflowPendingRoles(instance *WorkflowInstance) []string {
	if instance == nil {
		return nil
	}
	return resolveWorkflowPendingRoles(instance, instance.GetCurrentStepRole())
}

func ResolveWorkflowPendingRolesWithDB(db *gorm.DB, instance *WorkflowInstance) []string {
	if instance == nil {
		return nil
	}
	return resolveWorkflowPendingRoles(instance, instance.GetCurrentStepRoleWithDB(db))
}

func resolveWorkflowPendingRoles(instance *WorkflowInstance, resolvedRole string) []string {
	role := strings.TrimSpace(resolvedRole)
	roles := make([]string, 0, 3)
	if role != "" {
		roles = append(roles, role)
	}
	switch instance.BusinessType {
	case BusinessTypeRepair:
		if instance.CurrentStep == 2 {
			roles = append(roles, RoleAssetAdmin, RoleITEngineer)
		}
	case BusinessTypeReturn:
		if instance.CurrentStep == 2 {
			roles = append(roles, RoleAssetAdmin, RoleITEngineer)
		}
	case BusinessTypeInventory:
		if instance.CurrentStep == 1 {
			roles = append(roles, RoleAssetAdmin, RoleITEngineer)
		}
	case BusinessTypeAssetReceive:
		if instance.CurrentStep == 1 {
			roles = append(roles, RoleAssetAdmin, RoleITEngineer)
		}
	}

	seen := make(map[string]struct{}, len(roles))
	unique := make([]string, 0, len(roles))
	for _, current := range roles {
		current = strings.TrimSpace(current)
		if current == "" {
			continue
		}
		if _, ok := seen[current]; ok {
			continue
		}
		seen[current] = struct{}{}
		unique = append(unique, current)
	}
	return unique
}

func workflowPolicyIsTransferConfirmationStepWithRole(instance *WorkflowInstance, resolvedRole string, allowGlobalRoleFallback bool) bool {
	if instance == nil || instance.BusinessType != BusinessTypeTransfer {
		return false
	}
	if instance.CurrentStep == 1 && instance.TotalSteps <= 1 {
		return true
	}
	if instance.CurrentStep <= 1 {
		return false
	}
	role := strings.TrimSpace(instance.CurrentRole)
	if role == "" {
		role = strings.TrimSpace(resolvedRole)
	}
	if role == "" && allowGlobalRoleFallback {
		role = strings.TrimSpace(instance.GetCurrentStepRole())
	}
	return role == RoleEmployee
}

func workflowPolicyTargetUserID(formData FormData) int64 {
	if targetUserID := workflowPolicyInt64(formData["target_user_id"]); targetUserID > 0 {
		return targetUserID
	}
	return workflowPolicyInt64(formData["to_user_id"])
}

func workflowPolicyInt64(value interface{}) int64 {
	switch current := value.(type) {
	case int64:
		return current
	case int:
		return int64(current)
	case int32:
		return int64(current)
	case uint64:
		if current <= uint64(^uint64(0)>>1) {
			return int64(current)
		}
	case uint:
		if uint64(current) <= uint64(^uint64(0)>>1) {
			return int64(current)
		}
	case float64:
		return int64(current)
	case float32:
		return int64(current)
	case json.Number:
		parsed, _ := current.Int64()
		return parsed
	case string:
		parsed, _ := strconv.ParseInt(strings.TrimSpace(current), 10, 64)
		return parsed
	}
	return 0
}

func workflowPolicyString(value interface{}) string {
	current, _ := value.(string)
	return current
}

func workflowPolicyUniqueIDs(ids []int64) []int64 {
	seen := make(map[int64]struct{}, len(ids))
	unique := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	if len(unique) == 0 {
		return nil
	}
	return unique
}
