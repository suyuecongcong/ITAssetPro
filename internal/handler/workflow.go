package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"ITAssetPro/internal/middleware"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/service"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

func toInt64Slice(value interface{}) []int64 {
	if value == nil {
		return nil
	}
	result := make([]int64, 0)
	switch typed := value.(type) {
	case []int64:
		return append(result, typed...)
	case model.Int64List:
		return append(result, typed...)
	case []string:
		for _, item := range typed {
			if id, err := strconv.ParseInt(strings.TrimSpace(item), 10, 64); err == nil {
				result = append(result, id)
			}
		}
	case []interface{}:
		for _, item := range typed {
			switch v := item.(type) {
			case float64:
				result = append(result, int64(v))
			case json.Number:
				if id, err := v.Int64(); err == nil {
					result = append(result, id)
				}
			case int64:
				result = append(result, v)
			case int:
				result = append(result, int64(v))
			case string:
				if id, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil {
					result = append(result, id)
				}
			}
		}
	}
	return result
}

func resolveAssetReceiveCorrectionReviewerUserID(workflow *model.WorkflowInstance) int64 {
	if workflow == nil {
		return 0
	}
	if workflow.BusinessType != model.BusinessTypeAssetReceive || workflow.CurrentStep < 3 {
		return 0
	}
	if reviewerID := toInt64Value(workflow.FormData["asset_receive_reviewer_user_id"]); reviewerID > 0 {
		return reviewerID
	}
	if workflow.InitiatorID > 0 {
		return workflow.InitiatorID
	}
	return 0
}

type WorkflowDelegateRequest struct {
	ToUserID util.FlexInt64 `json:"to_user_id"`
	Comment  string         `json:"comment"`
}

func resolveDelegationCandidateUserIDsByRole(role string) []int64 {
	role = strings.TrimSpace(role)
	if role == "" {
		return nil
	}
	if role == model.RoleEmployee {
		var ids []int64
		_ = model.DB.Model(&model.User{}).
			Where("status = ?", model.UserStatusActive).
			Pluck("id", &ids).Error
		return uniquePositiveInt64(ids)
	}
	if role == model.RoleAdmin {
		var ids []int64
		_ = model.DB.Model(&model.User{}).
			Where("status = ? AND role = ?", model.UserStatusActive, model.RoleAdmin).
			Pluck("id", &ids).Error
		return uniquePositiveInt64(ids)
	}
	if role == model.RoleITEngineer {
		return resolveAllITEngineerUserIDs()
	}
	ids, err := resolveRoleUserIDs(role)
	if err != nil {
		return nil
	}
	return uniquePositiveInt64(ids)
}

func currentWorkflowUserIdentity(c *gin.Context) (int64, []string, string, string) {
	userID := middleware.GetCurrentUserID(c)
	roles := middleware.GetCurrentRoles(c)
	username, _ := c.Get("username")
	usernameStr, _ := username.(string)
	realName := ""
	if userID > 0 {
		var currentUser model.User
		if err := model.DB.Select("username", "real_name").First(&currentUser, userID).Error; err == nil {
			if strings.TrimSpace(usernameStr) == "" {
				usernameStr = currentUser.Username
			}
			realName = currentUser.RealName
		}
	}
	return userID, roles, usernameStr, realName
}

func workflowHasUserHistory(workflow *model.WorkflowInstance, userID int64) bool {
	if workflow == nil || userID <= 0 {
		return false
	}
	if workflow.InitiatorID == userID {
		return true
	}
	for i := range workflow.Steps {
		if workflow.Steps[i].HandlerID != nil && *workflow.Steps[i].HandlerID == userID {
			return true
		}
	}
	return false
}

func canAccessWorkflowForCurrentUser(c *gin.Context, workflow *model.WorkflowInstance) bool {
	if workflow == nil {
		return false
	}
	userID, roles, username, realName := currentWorkflowUserIdentity(c)
	if containsRole(roles, model.RoleAdmin) {
		return true
	}
	if userID <= 0 {
		return false
	}
	if workflowHasUserHistory(workflow, userID) {
		return true
	}
	if workflow.Status == model.WorkflowStatusPending {
		return len(filterPendingWorkflowsForUser([]model.WorkflowInstance{*workflow}, userID, roles, username, realName)) > 0
	}
	return workflowHasUserHistory(workflow, userID)
}

func forbidWorkflowPageIfNoAccess(c *gin.Context, workflow *model.WorkflowInstance) bool {
	if canAccessWorkflowForCurrentUser(c, workflow) {
		return false
	}
	c.HTML(http.StatusForbidden, "error.html", gin.H{
		"title":   "无权限访问",
		"message": "无权限查看或处理此流程",
	})
	return true
}

func (h *WorkflowHandler) GetDelegateCandidates(c *gin.Context) {
	id := strings.TrimSpace(c.Param("id"))
	if id == "" {
		util.BadRequest(c, "流程ID不能为空")
		return
	}
	var workflow model.WorkflowInstance
	if err := model.DB.Where("id = ?", id).First(&workflow).Error; err != nil {
		util.NotFound(c, "工作流不存在")
		return
	}
	if workflow.Status != model.WorkflowStatusPending {
		util.BadRequest(c, "仅进行中的流程支持转办")
		return
	}
	expectedRole := strings.TrimSpace(workflow.GetCurrentStepRole())
	if expectedRole == "" {
		expectedRole = strings.TrimSpace(workflow.CurrentRole)
	}
	if expectedRole == "" {
		util.BadRequest(c, "当前步骤角色无效，无法转办")
		return
	}
	currentUserID := middleware.GetCurrentUserID(c)
	roles := middleware.GetCurrentRoles(c)
	isForce := containsRole(roles, model.RoleAdmin) || containsRole(roles, model.RoleAssetAdmin) || containsRole(roles, model.RoleITEngineer)
	allowed := isForce
	if !allowed && containsUserID(resolveWorkflowPendingUserIDsForRole(&workflow, expectedRole), currentUserID) {
		allowed = true
	}
	if !allowed {
		util.Forbidden(c, "无权限发起转办")
		return
	}
	if !canAccessWorkflowForCurrentUser(c, &workflow) {
		util.Forbidden(c, "无权限处理此存放位置的流程")
		return
	}
	candidateIDs := resolveDelegationCandidateUserIDsByRole(expectedRole)
	if scopedLocations, ok := getLocationScopedNames(c); ok && len(scopedLocations) > 0 {
		if location := resolveWorkflowLocationForRole(&workflow, nil); location != "" && locationMatchesScopedNames(location, scopedLocations) {
			if scopedCandidateIDs := resolveWorkflowPendingUserIDsForRole(&workflow, expectedRole); len(scopedCandidateIDs) > 0 {
				candidateIDs = scopedCandidateIDs
			}
		}
	}
	if len(candidateIDs) == 0 {
		util.Success(c, gin.H{"role": expectedRole, "users": []gin.H{}})
		return
	}
	var users []model.User
	if err := model.DB.Select("id", "username", "real_name", "department_id", "status").
		Where("id IN ?", candidateIDs).
		Order("id ASC").
		Find(&users).Error; err != nil {
		util.InternalError(c, "查询转办候选人失败: "+err.Error())
		return
	}
	result := make([]gin.H, 0, len(users))
	for _, user := range users {
		if user.ID <= 0 || user.Status != model.UserStatusActive {
			continue
		}
		if user.ID == currentUserID {
			continue
		}
		idStr := strconv.FormatInt(user.ID, 10)
		result = append(result, gin.H{
			"id":         idStr,
			"id_str":     idStr,
			"username":   user.Username,
			"real_name":  user.RealName,
			"department": "",
		})
	}
	util.Success(c, gin.H{"role": expectedRole, "users": result})
}

func (h *WorkflowHandler) DelegateWorkflow(c *gin.Context) {
	id := strings.TrimSpace(c.Param("id"))
	if id == "" {
		util.BadRequest(c, "流程ID不能为空")
		return
	}
	currentUserID := middleware.GetCurrentUserID(c)
	roles := middleware.GetCurrentRoles(c)
	var req WorkflowDelegateRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}
	toUserID := req.ToUserID.Int64()
	if toUserID <= 0 {
		util.BadRequest(c, "请选择转办目标用户")
		return
	}
	if toUserID == currentUserID {
		util.BadRequest(c, "不能转办给自己")
		return
	}

	var workflow model.WorkflowInstance
	if err := model.DB.Where("id = ?", id).First(&workflow).Error; err != nil {
		util.NotFound(c, "工作流不存在")
		return
	}
	if workflow.Status != model.WorkflowStatusPending {
		util.BadRequest(c, "仅进行中的流程支持转办")
		return
	}
	expectedRole := strings.TrimSpace(workflow.GetCurrentStepRole())
	if expectedRole == "" {
		expectedRole = strings.TrimSpace(workflow.CurrentRole)
	}
	if expectedRole == "" {
		util.BadRequest(c, "当前步骤角色无效，无法转办")
		return
	}
	isForce := containsRole(roles, model.RoleAdmin) || containsRole(roles, model.RoleAssetAdmin) || containsRole(roles, model.RoleITEngineer)
	allowed := isForce
	if !allowed && containsUserID(resolveWorkflowPendingUserIDsForRole(&workflow, expectedRole), currentUserID) {
		allowed = true
	}
	if !allowed {
		util.Forbidden(c, "无权限发起转办")
		return
	}
	if !canAccessWorkflowForCurrentUser(c, &workflow) {
		util.Forbidden(c, "无权限处理此存放位置的流程")
		return
	}

	candidates := resolveDelegationCandidateUserIDsByRole(expectedRole)
	if scopedLocations, ok := getLocationScopedNames(c); ok && len(scopedLocations) > 0 {
		if location := resolveWorkflowLocationForRole(&workflow, nil); location != "" && locationMatchesScopedNames(location, scopedLocations) {
			if scopedCandidateIDs := resolveWorkflowPendingUserIDsForRole(&workflow, expectedRole); len(scopedCandidateIDs) > 0 {
				candidates = scopedCandidateIDs
			}
		}
	}
	if !containsUserID(candidates, toUserID) {
		util.BadRequest(c, "转办目标用户不符合当前步骤角色要求")
		return
	}

	delegation := model.WorkflowDelegation{
		ID:         util.GenerateID(),
		WorkflowID: workflow.ID,
		StepNo:     workflow.CurrentStep,
		Role:       expectedRole,
		FromUserID: currentUserID,
		ToUserID:   toUserID,
		Comment:    strings.TrimSpace(req.Comment),
	}
	if err := model.DB.Create(&delegation).Error; err != nil {
		util.InternalError(c, "创建转办记录失败: "+err.Error())
		return
	}

	step := model.WorkflowStep{
		ID:         util.GenerateID(),
		InstanceID: workflow.ID,
		StepNo:     workflow.CurrentStep,
		Role:       expectedRole,
		HandlerID:  &currentUserID,
		Action:     model.StepActionDelegate,
		Comment:    strings.TrimSpace(req.Comment),
		FormData: model.FormData{
			"delegate_to_user_id":   toUserID,
			"delegate_from_user_id": currentUserID,
		},
		HandledAt: &delegation.CreatedAt,
	}
	if err := model.DB.Create(&step).Error; err != nil {
		util.InternalError(c, "记录转办步骤失败: "+err.Error())
		return
	}

	service.EnqueueNotify(func() {
		if notifier := service.GetTodoNotifier(); notifier != nil {
			notifier.NotifyWorkflowDelegated(context.Background(), workflow.ID, currentUserID, toUserID, expectedRole)
		}
	})

	util.SuccessWithMessage(c, "转办成功", gin.H{
		"workflow_id": workflow.ID,
		"step_no":     workflow.CurrentStep,
		"role":        expectedRole,
		"to_user_id":  toUserID,
	})
}

func cloneFormData(src model.FormData) model.FormData {
	if len(src) == 0 {
		return nil
	}
	cloned := make(model.FormData, len(src))
	for k, v := range src {
		cloned[k] = v
	}
	return cloned
}

func projectCurrentAssetsIntoWorkflowFormData(formData model.FormData, assets []model.ITAsset) {
	if len(formData) == 0 || len(assets) == 0 {
		return
	}

	projectRow := func(row map[string]interface{}, asset model.ITAsset) {
		if row == nil || asset.ID <= 0 {
			return
		}
		set := func(key, value string) {
			if value = strings.TrimSpace(value); value != "" {
				row[key] = value
			}
		}
		set("asset_no", asset.AssetNo)
		set("name", asset.Name)
		set("category", asset.Category)
		set("brand", asset.Brand)
		set("model", asset.Model)
		set("sn", asset.SN)
	}

	projectDetails := func(key string) {
		switch rows := formData[key].(type) {
		case []interface{}:
			for i := range rows {
				if i >= len(assets) {
					break
				}
				if row, ok := rows[i].(map[string]interface{}); ok {
					projectRow(row, assets[i])
				}
			}
		case []map[string]interface{}:
			for i := range rows {
				if i >= len(assets) {
					break
				}
				projectRow(rows[i], assets[i])
			}
		}
	}

	projectDetails("asset_receive_details")
	projectDetails("it_assign_details")
}

func parseFormDataText(raw string) model.FormData {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return nil
	}
	var parsed model.FormData
	if err := json.Unmarshal([]byte(raw), &parsed); err == nil {
		if len(parsed) > 0 {
			return parsed
		}
		return nil
	}
	// 兼容 form_data 被额外包成字符串 JSON 的场景
	var nested string
	if err := json.Unmarshal([]byte(raw), &nested); err == nil {
		nested = strings.TrimSpace(nested)
		if nested == "" || nested == "null" {
			return nil
		}
		parsed = nil
		if err := json.Unmarshal([]byte(nested), &parsed); err == nil && len(parsed) > 0 {
			return parsed
		}
	}
	return nil
}

func ensureWorkflowFormDataLoaded(workflow *model.WorkflowInstance) {
	if workflow == nil || len(workflow.FormData) > 0 {
		return
	}
	var rawFormData string
	if err := model.DB.Model(&model.WorkflowInstance{}).
		Select("form_data").
		Where("id = ?", workflow.ID).
		Take(&rawFormData).Error; err == nil {
		if recovered := parseFormDataText(rawFormData); len(recovered) > 0 {
			workflow.FormData = recovered
		}
	}
	if len(workflow.FormData) > 0 {
		return
	}
	for i := range workflow.Steps {
		if len(workflow.Steps[i].FormData) > 0 {
			workflow.FormData = cloneFormData(workflow.Steps[i].FormData)
			return
		}
	}
}

func workflowContainsCreatedAsset(workflow *model.WorkflowInstance, asset model.ITAsset, assetNo string) bool {
	if workflow == nil || !model.IsPurchaseEntryBusinessType(workflow.BusinessType) {
		return false
	}
	if workflow.BusinessID > 0 && asset.ID > 0 && workflow.BusinessID == asset.ID {
		return true
	}
	ensureWorkflowFormDataLoaded(workflow)
	if asset.ID > 0 {
		for _, createdID := range toInt64Slice(workflow.FormData["created_asset_ids"]) {
			if createdID == asset.ID {
				return true
			}
		}
	}
	needle := strings.TrimSpace(assetNo)
	if needle == "" {
		needle = strings.TrimSpace(asset.AssetNo)
	}
	if needle == "" {
		return false
	}
	rawDetails, ok := workflow.FormData["asset_receive_details"].([]interface{})
	if !ok {
		return false
	}
	for _, raw := range rawDetails {
		detail, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(fmt.Sprintf("%v", detail["asset_no"])), needle) {
			return true
		}
	}
	return false
}

func findPurchaseWorkflowByCreatedAssetNo(assetNo string) (*model.WorkflowInstance, bool) {
	assetNo = strings.TrimSpace(assetNo)
	if assetNo == "" {
		return nil, false
	}
	var asset model.ITAsset
	if err := model.DB.Where("asset_no = ?", assetNo).First(&asset).Error; err != nil {
		return nil, false
	}

	var candidates []model.WorkflowInstance
	query := model.DB.Preload("Initiator").
		Preload("Steps", func(db *gorm.DB) *gorm.DB {
			return db.Order("step_no ASC")
		}).
		Preload("Steps.Handler").
		Where("business_type IN ?", []string{model.BusinessTypePurchaseEntry, model.BusinessTypePurchaseEntryLowValue}).
		Where("business_id = ? OR form_data LIKE ? OR form_data LIKE ?", asset.ID, "%"+strconv.FormatInt(asset.ID, 10)+"%", "%"+assetNo+"%").
		Order("updated_at DESC")
	if err := query.Find(&candidates).Error; err != nil {
		return nil, false
	}
	for i := range candidates {
		if workflowContainsCreatedAsset(&candidates[i], asset, assetNo) {
			return &candidates[i], true
		}
	}
	return nil, false
}

func containsUserID(ids []int64, userID int64) bool {
	if userID <= 0 || len(ids) == 0 {
		return false
	}
	for _, id := range ids {
		if id == userID {
			return true
		}
	}
	return false
}

type workflowPendingTaskLite struct {
	AssigneeID int64
	AssetID    int64
}

type workflowStepDelegationLite struct {
	Role       string
	FromUserID int64
	ToUserID   int64
}

type workflowPendingResolveCache struct {
	roleUserIDs    map[string][]int64
	roleUserLoaded map[string]bool

	taskByID   map[int64]workflowPendingTaskLite
	taskLoaded map[int64]bool

	userRoleByID   map[int64]string
	userRoleLoaded map[int64]bool

	userDeptByID   map[int64]int64
	userDeptLoaded map[int64]bool

	activeDeptUserIDs map[int64][]int64
	activeDeptLoaded  map[int64]bool

	assetByID   map[int64]model.ITAsset
	assetLoaded map[int64]bool

	deptITUserIDs map[int64][]int64
	deptITLoaded  map[int64]bool

	deptParentByID      map[int64]int64
	deptChildrenByID    map[int64][]int64
	deptAssignmentsByID map[int64][]int64
	deptHierarchyLoaded bool

	delegationByKey  map[string]workflowStepDelegationLite
	delegationLoaded map[string]bool
}

func newWorkflowPendingResolveCache() *workflowPendingResolveCache {
	return &workflowPendingResolveCache{
		roleUserIDs:         make(map[string][]int64),
		roleUserLoaded:      make(map[string]bool),
		taskByID:            make(map[int64]workflowPendingTaskLite),
		taskLoaded:          make(map[int64]bool),
		userRoleByID:        make(map[int64]string),
		userRoleLoaded:      make(map[int64]bool),
		userDeptByID:        make(map[int64]int64),
		userDeptLoaded:      make(map[int64]bool),
		activeDeptUserIDs:   make(map[int64][]int64),
		activeDeptLoaded:    make(map[int64]bool),
		assetByID:           make(map[int64]model.ITAsset),
		assetLoaded:         make(map[int64]bool),
		deptITUserIDs:       make(map[int64][]int64),
		deptITLoaded:        make(map[int64]bool),
		deptParentByID:      make(map[int64]int64),
		deptChildrenByID:    make(map[int64][]int64),
		deptAssignmentsByID: make(map[int64][]int64),
		delegationByKey:     make(map[string]workflowStepDelegationLite),
		delegationLoaded:    make(map[string]bool),
	}
}

func (c *workflowPendingResolveCache) preloadWorkflowStepDelegations(workflows []model.WorkflowInstance) {
	if c == nil || len(workflows) == 0 {
		return
	}
	workflowIDs := make([]string, 0, len(workflows))
	requestedKeys := make(map[string]struct{}, len(workflows))
	keysByWorkflowID := make(map[string][]string, len(workflows))
	seenWorkflowIDs := make(map[string]struct{}, len(workflows))
	for i := range workflows {
		workflowID := strings.TrimSpace(workflows[i].ID)
		key := buildWorkflowStepDelegationKey(workflowID, workflows[i].CurrentStep)
		if key == "" || c.delegationLoaded[key] {
			continue
		}
		requestedKeys[key] = struct{}{}
		keysByWorkflowID[workflowID] = append(keysByWorkflowID[workflowID], key)
		if _, exists := seenWorkflowIDs[workflowID]; exists {
			continue
		}
		seenWorkflowIDs[workflowID] = struct{}{}
		workflowIDs = append(workflowIDs, workflowID)
	}
	if len(workflowIDs) == 0 {
		return
	}
	for start := 0; start < len(workflowIDs); start += workflowPendingPreloadBatchSize {
		end := start + workflowPendingPreloadBatchSize
		if end > len(workflowIDs) {
			end = len(workflowIDs)
		}
		batch := workflowIDs[start:end]
		var delegations []model.WorkflowDelegation
		if err := model.DB.Select("id", "workflow_id", "step_no", "role", "from_user_id", "to_user_id").
			Where("workflow_id IN ?", batch).
			Order("id DESC").
			Find(&delegations).Error; err != nil {
			continue
		}
		for _, workflowID := range batch {
			for _, key := range keysByWorkflowID[workflowID] {
				c.delegationLoaded[key] = true
			}
		}
		for _, delegation := range delegations {
			key := buildWorkflowStepDelegationKey(delegation.WorkflowID, delegation.StepNo)
			if _, ok := requestedKeys[key]; !ok {
				continue
			}
			if _, exists := c.delegationByKey[key]; exists {
				continue
			}
			c.delegationByKey[key] = workflowStepDelegationLite{
				Role:       strings.TrimSpace(delegation.Role),
				FromUserID: delegation.FromUserID,
				ToUserID:   delegation.ToUserID,
			}
		}
	}
}

func buildWorkflowStepDelegationKey(workflowID string, stepNo int) string {
	workflowID = strings.TrimSpace(workflowID)
	if workflowID == "" || stepNo <= 0 {
		return ""
	}
	return workflowID + "#" + strconv.Itoa(stepNo)
}

func (c *workflowPendingResolveCache) getWorkflowStepDelegation(workflowID string, stepNo int) (workflowStepDelegationLite, bool) {
	if c == nil {
		return workflowStepDelegationLite{}, false
	}
	key := buildWorkflowStepDelegationKey(workflowID, stepNo)
	if key == "" {
		return workflowStepDelegationLite{}, false
	}
	if c.delegationLoaded[key] {
		item, ok := c.delegationByKey[key]
		return item, ok
	}
	c.delegationLoaded[key] = true
	var delegation model.WorkflowDelegation
	if err := model.DB.Where("workflow_id = ? AND step_no = ?", strings.TrimSpace(workflowID), stepNo).
		Order("id DESC").
		First(&delegation).Error; err != nil {
		return workflowStepDelegationLite{}, false
	}
	item := workflowStepDelegationLite{
		Role:       strings.TrimSpace(delegation.Role),
		FromUserID: delegation.FromUserID,
		ToUserID:   delegation.ToUserID,
	}
	c.delegationByKey[key] = item
	return item, true
}

func resolveWorkflowStepDelegatedToUserID(workflow *model.WorkflowInstance, stepNo int, role string) int64 {
	if workflow == nil || strings.TrimSpace(workflow.ID) == "" || stepNo <= 0 {
		return 0
	}
	if workflow.Status != model.WorkflowStatusPending {
		return 0
	}
	role = strings.TrimSpace(role)
	if role == "" {
		return 0
	}
	var delegation model.WorkflowDelegation
	if err := model.DB.Where("workflow_id = ? AND step_no = ?", strings.TrimSpace(workflow.ID), stepNo).
		Order("id DESC").
		First(&delegation).Error; err != nil {
		return 0
	}
	if strings.TrimSpace(delegation.Role) != role {
		return 0
	}
	if delegation.ToUserID <= 0 {
		return 0
	}
	return delegation.ToUserID
}

func resolveWorkflowStepDelegatedToUserIDWithCache(workflow *model.WorkflowInstance, stepNo int, role string, cache *workflowPendingResolveCache) int64 {
	if cache == nil {
		return resolveWorkflowStepDelegatedToUserID(workflow, stepNo, role)
	}
	if workflow == nil || strings.TrimSpace(workflow.ID) == "" || stepNo <= 0 {
		return 0
	}
	if workflow.Status != model.WorkflowStatusPending {
		return 0
	}
	role = strings.TrimSpace(role)
	if role == "" {
		return 0
	}
	delegation, ok := cache.getWorkflowStepDelegation(workflow.ID, stepNo)
	if !ok {
		return 0
	}
	if strings.TrimSpace(delegation.Role) != role {
		return 0
	}
	if delegation.ToUserID <= 0 {
		return 0
	}
	return delegation.ToUserID
}

const workflowPendingPreloadBatchSize = 500

func uniquePositiveInt64(ids []int64) []int64 {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[int64]struct{})
	result := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	return result
}

func (c *workflowPendingResolveCache) preloadInventoryTasks(taskIDs []int64) {
	ids := uniquePositiveInt64(taskIDs)
	if len(ids) == 0 {
		return
	}

	missing := make([]int64, 0, len(ids))
	for _, id := range ids {
		if c.taskLoaded[id] {
			continue
		}
		c.taskLoaded[id] = true
		missing = append(missing, id)
	}
	if len(missing) == 0 {
		return
	}

	for start := 0; start < len(missing); start += workflowPendingPreloadBatchSize {
		end := start + workflowPendingPreloadBatchSize
		if end > len(missing) {
			end = len(missing)
		}
		batch := missing[start:end]
		var tasks []model.InventoryTask
		if err := model.DB.Select("id", "assignee_id", "asset_id").Where("id IN ?", batch).Find(&tasks).Error; err != nil {
			continue
		}
		for _, task := range tasks {
			if task.ID <= 0 {
				continue
			}
			c.taskByID[task.ID] = workflowPendingTaskLite{
				AssigneeID: task.AssigneeID,
				AssetID:    task.AssetID,
			}
		}
	}
}

func (c *workflowPendingResolveCache) preloadAssets(assetIDs []int64) {
	ids := uniquePositiveInt64(assetIDs)
	if len(ids) == 0 {
		return
	}

	missing := make([]int64, 0, len(ids))
	for _, id := range ids {
		if c.assetLoaded[id] {
			continue
		}
		c.assetLoaded[id] = true
		missing = append(missing, id)
	}
	if len(missing) == 0 {
		return
	}

	for start := 0; start < len(missing); start += workflowPendingPreloadBatchSize {
		end := start + workflowPendingPreloadBatchSize
		if end > len(missing) {
			end = len(missing)
		}
		batch := missing[start:end]
		var assets []model.ITAsset
		if err := model.DB.Select(
			"id",
			"status",
			"responsible_department_id",
			"pending_department_id",
			"responsible_user_id",
			"pending_user_id",
			"location",
			"pending_location",
		).Where("id IN ?", batch).Find(&assets).Error; err != nil {
			continue
		}
		for _, asset := range assets {
			if asset.ID <= 0 {
				continue
			}
			c.assetByID[asset.ID] = asset
		}
	}
}

func (c *workflowPendingResolveCache) preloadUsers(userIDs []int64) {
	ids := uniquePositiveInt64(userIDs)
	if len(ids) == 0 {
		return
	}

	missing := make([]int64, 0, len(ids))
	for _, id := range ids {
		if c.userRoleLoaded[id] && c.userDeptLoaded[id] {
			continue
		}
		c.userRoleLoaded[id] = true
		c.userDeptLoaded[id] = true
		c.userRoleByID[id] = ""
		c.userDeptByID[id] = 0
		missing = append(missing, id)
	}
	if len(missing) == 0 {
		return
	}

	for start := 0; start < len(missing); start += workflowPendingPreloadBatchSize {
		end := start + workflowPendingPreloadBatchSize
		if end > len(missing) {
			end = len(missing)
		}
		batch := missing[start:end]
		var users []model.User
		if err := model.DB.Select("id", "role", "department_id").Where("id IN ?", batch).Find(&users).Error; err != nil {
			continue
		}
		for _, user := range users {
			if user.ID <= 0 {
				continue
			}
			c.userRoleByID[user.ID] = strings.TrimSpace(user.Role)
			deptID := int64(0)
			if user.DepartmentID != nil {
				deptID = *user.DepartmentID
			}
			c.userDeptByID[user.ID] = deptID
		}
	}
}

func (c *workflowPendingResolveCache) preloadActiveDepartmentUserIDs(departmentIDs []int64) {
	ids := uniquePositiveInt64(departmentIDs)
	if len(ids) == 0 {
		return
	}
	missing := make([]int64, 0, len(ids))
	for _, id := range ids {
		if c.activeDeptLoaded[id] {
			continue
		}
		c.activeDeptLoaded[id] = true
		c.activeDeptUserIDs[id] = nil
		missing = append(missing, id)
	}
	if len(missing) == 0 {
		return
	}
	var users []model.User
	if err := model.DB.Select("id", "department_id").
		Where("department_id IN ? AND status = ?", missing, model.UserStatusActive).
		Order("id ASC").
		Find(&users).Error; err != nil {
		return
	}
	for _, user := range users {
		if user.ID <= 0 || user.DepartmentID == nil || *user.DepartmentID <= 0 {
			continue
		}
		departmentID := *user.DepartmentID
		c.activeDeptUserIDs[departmentID] = append(c.activeDeptUserIDs[departmentID], user.ID)
	}
}

func (c *workflowPendingResolveCache) getActiveDepartmentUserIDs(departmentID int64) []int64 {
	if c == nil || departmentID <= 0 {
		return nil
	}
	if !c.activeDeptLoaded[departmentID] {
		c.preloadActiveDepartmentUserIDs([]int64{departmentID})
	}
	return c.activeDeptUserIDs[departmentID]
}

func (c *workflowPendingResolveCache) ensureDepartmentHierarchy() {
	if c.deptHierarchyLoaded {
		return
	}
	c.deptHierarchyLoaded = true

	var departments []model.Department
	if err := model.DB.Select("id", "parent_id").Find(&departments).Error; err != nil {
		return
	}
	for _, dept := range departments {
		if dept.ID <= 0 {
			continue
		}
		parentID := int64(0)
		if dept.ParentID != nil {
			parentID = *dept.ParentID
		}
		c.deptParentByID[dept.ID] = parentID
		if parentID > 0 {
			c.deptChildrenByID[parentID] = append(c.deptChildrenByID[parentID], dept.ID)
		}
	}

	var assignments []model.DepartmentITEngineerAssignment
	if err := model.DB.Select("department_id", "user_id").Find(&assignments).Error; err != nil {
		return
	}
	seen := make(map[int64]map[int64]struct{})
	for _, assignment := range assignments {
		if assignment.DepartmentID <= 0 || assignment.UserID <= 0 {
			continue
		}
		if _, ok := seen[assignment.DepartmentID]; !ok {
			seen[assignment.DepartmentID] = make(map[int64]struct{})
		}
		if _, ok := seen[assignment.DepartmentID][assignment.UserID]; ok {
			continue
		}
		seen[assignment.DepartmentID][assignment.UserID] = struct{}{}
		c.deptAssignmentsByID[assignment.DepartmentID] = append(c.deptAssignmentsByID[assignment.DepartmentID], assignment.UserID)
	}
}

func (c *workflowPendingResolveCache) preloadDepartmentITUserIDs(deptIDs []int64) {
	ids := uniquePositiveInt64(deptIDs)
	if len(ids) == 0 {
		return
	}
	c.ensureDepartmentHierarchy()
	for _, deptID := range ids {
		_ = c.getDepartmentITUserIDs(deptID)
	}
}

func (c *workflowPendingResolveCache) getRoleUserIDs(role string) []int64 {
	role = strings.TrimSpace(role)
	if role == "" {
		return nil
	}
	if c.roleUserLoaded[role] {
		return c.roleUserIDs[role]
	}
	ids, err := resolveRoleUserIDs(role)
	c.roleUserLoaded[role] = true
	if err != nil || len(ids) == 0 {
		c.roleUserIDs[role] = nil
		return nil
	}
	result := append([]int64(nil), ids...)
	c.roleUserIDs[role] = result
	return result
}

func (c *workflowPendingResolveCache) getInventoryTaskLite(taskID int64) (workflowPendingTaskLite, bool) {
	if taskID <= 0 {
		return workflowPendingTaskLite{}, false
	}
	if c.taskLoaded[taskID] {
		task, ok := c.taskByID[taskID]
		return task, ok
	}
	c.taskLoaded[taskID] = true
	var task model.InventoryTask
	if err := model.DB.Select("id", "assignee_id", "asset_id").First(&task, taskID).Error; err != nil {
		return workflowPendingTaskLite{}, false
	}
	lite := workflowPendingTaskLite{
		AssigneeID: task.AssigneeID,
		AssetID:    task.AssetID,
	}
	c.taskByID[taskID] = lite
	return lite, true
}

func (c *workflowPendingResolveCache) getUserDepartmentID(userID int64) int64 {
	if userID <= 0 {
		return 0
	}
	if c.userDeptLoaded[userID] {
		return c.userDeptByID[userID]
	}
	c.userDeptLoaded[userID] = true
	deptID, err := model.GetUserDepartmentID(userID)
	if err != nil || deptID <= 0 {
		c.userDeptByID[userID] = 0
		return 0
	}
	c.userDeptByID[userID] = deptID
	return deptID
}

func (c *workflowPendingResolveCache) getAsset(assetID int64) (model.ITAsset, bool) {
	if assetID <= 0 {
		return model.ITAsset{}, false
	}
	if c.assetLoaded[assetID] {
		asset, ok := c.assetByID[assetID]
		return asset, ok
	}
	c.assetLoaded[assetID] = true
	var asset model.ITAsset
	if err := model.DB.Select(
		"id",
		"status",
		"responsible_department_id",
		"pending_department_id",
		"responsible_user_id",
		"pending_user_id",
		"location",
		"pending_location",
	).First(&asset, assetID).Error; err != nil {
		return model.ITAsset{}, false
	}
	c.assetByID[assetID] = asset
	return asset, true
}

func (c *workflowPendingResolveCache) getDepartmentITUserIDs(deptID int64) []int64 {
	if deptID <= 0 {
		return nil
	}
	if c.deptITLoaded[deptID] {
		return c.deptITUserIDs[deptID]
	}
	c.deptITLoaded[deptID] = true

	c.ensureDepartmentHierarchy()
	if ids := uniquePositiveInt64(c.deptAssignmentsByID[deptID]); len(ids) > 0 {
		if model.DB == nil {
			c.deptITUserIDs[deptID] = ids
			return ids
		}
		var activeIDs []int64
		if err := model.DB.Model(&model.User{}).
			Where("id IN ? AND status = ?", ids, model.UserStatusActive).
			Pluck("id", &activeIDs).Error; err == nil && len(activeIDs) > 0 {
			activeIDs = uniquePositiveInt64(activeIDs)
			c.deptITUserIDs[deptID] = activeIDs
			return activeIDs
		}
		c.deptITUserIDs[deptID] = nil
		return nil
	}

	if model.DB == nil {
		c.deptITUserIDs[deptID] = nil
		return nil
	}
	var ids []int64
	if err := model.DB.Table("department_it_engineer_assignments dit").
		Select("DISTINCT dit.user_id").
		Joins("JOIN users u ON u.id = dit.user_id AND u.deleted_at IS NULL").
		Where("dit.department_id = ? AND u.status = ?", deptID, model.UserStatusActive).
		Pluck("dit.user_id", &ids).Error; err != nil || len(ids) == 0 {
		c.deptITUserIDs[deptID] = nil
		return nil
	}
	ids = uniquePositiveInt64(ids)
	c.deptITUserIDs[deptID] = ids
	return ids
}

func resolveITEngineerUserIDsForDepartmentWithCache(deptID int64, cache *workflowPendingResolveCache) []int64 {
	if deptID <= 0 {
		return nil
	}

	deptChain := make([]int64, 0, 8)
	if cache != nil {
		cache.ensureDepartmentHierarchy()
		if len(cache.deptParentByID) > 0 {
			current := deptID
			visited := map[int64]struct{}{}
			for current > 0 {
				if _, ok := visited[current]; ok {
					break
				}
				visited[current] = struct{}{}
				deptChain = append(deptChain, current)
				parentID, ok := cache.deptParentByID[current]
				if !ok || parentID <= 0 {
					break
				}
				current = parentID
			}
		}
	}
	if len(deptChain) == 0 {
		deptChain = append(deptChain, deptID)
		if ancestors, err := model.GetDepartmentAncestorIDs(deptID); err == nil {
			for _, id := range ancestors {
				if id > 0 {
					deptChain = append(deptChain, id)
				}
			}
		}
	}

	for _, currentDeptID := range deptChain {
		if currentDeptID <= 0 {
			continue
		}
		if cache != nil {
			if ids := cache.getDepartmentITUserIDs(currentDeptID); len(ids) > 0 {
				return ids
			}
		} else {
			if ids := resolveDirectDepartmentITEngineerUserIDs(currentDeptID); len(ids) > 0 {
				return ids
			}
		}
		if model.DB != nil {
			if roleIDs, err := model.GetDepartmentActiveRoleUserIDs(currentDeptID, model.RoleITEngineer); err == nil && len(roleIDs) > 0 {
				return uniquePositiveInt64(roleIDs)
			}
		}
	}
	return nil
}

func resolveDirectDepartmentITEngineerUserIDs(deptID int64) []int64 {
	if deptID <= 0 || model.DB == nil {
		return nil
	}
	var ids []int64
	if err := model.DB.Table("department_it_engineer_assignments dit").
		Select("DISTINCT dit.user_id").
		Joins("JOIN users u ON u.id = dit.user_id AND u.deleted_at IS NULL").
		Where("dit.department_id = ? AND u.status = ?", deptID, model.UserStatusActive).
		Pluck("dit.user_id", &ids).Error; err != nil || len(ids) == 0 {
		return nil
	}
	return uniquePositiveInt64(ids)
}

func resolveAllITEngineerUserIDsWithCache(cache *workflowPendingResolveCache) []int64 {
	if cache == nil {
		return nil
	}
	seen := map[int64]struct{}{}
	ids := make([]int64, 0)
	appendUnique := func(userID int64) {
		if userID <= 0 {
			return
		}
		if _, ok := seen[userID]; ok {
			return
		}
		seen[userID] = struct{}{}
		ids = append(ids, userID)
	}

	for _, id := range cache.getRoleUserIDs(model.RoleITEngineer) {
		appendUnique(id)
	}

	cache.ensureDepartmentHierarchy()
	for _, userIDs := range cache.deptAssignmentsByID {
		for _, id := range userIDs {
			appendUnique(id)
		}
	}

	if len(ids) == 0 {
		return nil
	}
	return ids
}

func resolveITEngineerUserIDsForDepartment(deptID int64) []int64 {
	return resolveITEngineerUserIDsForDepartmentWithCache(deptID, nil)
}

func resolveAllITEngineerUserIDs() []int64 {
	seen := map[int64]struct{}{}
	ids := make([]int64, 0)
	appendUnique := func(userID int64) {
		if userID <= 0 {
			return
		}
		if _, ok := seen[userID]; ok {
			return
		}
		seen[userID] = struct{}{}
		ids = append(ids, userID)
	}

	if roleIDs, err := resolveRoleUserIDs(model.RoleITEngineer); err == nil {
		for _, id := range roleIDs {
			appendUnique(id)
		}
	}

	var scopedITUserIDs []int64
	_ = model.DB.Model(&model.DepartmentITEngineerAssignment{}).
		Distinct("department_it_engineer_assignments.user_id").
		Joins("JOIN users u ON u.id = department_it_engineer_assignments.user_id AND u.deleted_at IS NULL").
		Where("u.status = ?", model.UserStatusActive).
		Pluck("department_it_engineer_assignments.user_id", &scopedITUserIDs).Error
	for _, id := range scopedITUserIDs {
		appendUnique(id)
	}

	if len(ids) == 0 {
		return nil
	}
	return ids
}

func filterRoleUserIDsByDepartmentWithCache(userIDs []int64, deptID int64, cache *workflowPendingResolveCache) []int64 {
	ids := uniquePositiveInt64(userIDs)
	if len(ids) == 0 {
		return nil
	}
	if deptID <= 0 || cache == nil {
		return ids
	}

	allowedDeptIDs := map[int64]struct{}{deptID: {}}
	cache.ensureDepartmentHierarchy()
	if len(cache.deptParentByID) > 0 {
		current := deptID
		visited := map[int64]struct{}{}
		for current > 0 {
			if _, ok := visited[current]; ok {
				break
			}
			visited[current] = struct{}{}
			allowedDeptIDs[current] = struct{}{}
			parentID, ok := cache.deptParentByID[current]
			if !ok || parentID <= 0 {
				break
			}
			current = parentID
		}
	}

	matched := make([]int64, 0, len(ids))
	global := make([]int64, 0)
	for _, id := range ids {
		userDeptID := cache.getUserDepartmentID(id)
		if userDeptID <= 0 {
			global = append(global, id)
			continue
		}
		if _, ok := allowedDeptIDs[userDeptID]; ok {
			matched = append(matched, id)
		}
	}
	if len(matched) > 0 {
		return matched
	}
	if len(global) > 0 {
		return global
	}
	return nil
}

func resolveRoleUserIDs(role string) ([]int64, error) {
	role = strings.TrimSpace(role)
	if role == "" {
		return nil, nil
	}
	ids := make([]int64, 0)
	seen := map[int64]struct{}{}

	// Query department-based role assignments
	var roleUserIDs []int64
	if err := model.DB.Table("department_role_assignments dra").
		Select("DISTINCT dra.user_id").
		Joins("JOIN users u ON u.id = dra.user_id AND u.deleted_at IS NULL").
		Where("dra.role = ? AND u.status = ?", role, model.UserStatusActive).
		Pluck("dra.user_id", &roleUserIDs).Error; err != nil {
		return nil, err
	}
	for _, id := range roleUserIDs {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}

	return ids, nil
}

func resolveWorkflowITEngineerDepartmentIDForWorkflowWithCache(workflow *model.WorkflowInstance, cache *workflowPendingResolveCache) int64 {
	if cache == nil {
		return resolveWorkflowITEngineerDepartmentIDForWorkflow(workflow)
	}
	if workflow == nil {
		return 0
	}

	deptID := int64(0)
	switch workflow.BusinessType {
	case model.BusinessTypeWarrantyExpiring:
		if v, ok := workflow.FormData["responsible_department_id"]; ok {
			deptID = toInt64Value(v)
		}
		if deptID == 0 && workflow.BusinessID > 0 {
			if asset, ok := cache.getAsset(workflow.BusinessID); ok && asset.ResponsibleDepartmentID != nil {
				deptID = *asset.ResponsibleDepartmentID
			}
		}

	case model.BusinessTypeNewPurchase, model.BusinessTypeRepair, model.BusinessTypeReturn, model.BusinessTypeScrap:
		if v, ok := workflow.FormData["pending_department_id"]; ok {
			deptID = toInt64Value(v)
		}
		if deptID == 0 {
			if v, ok := workflow.FormData["responsible_department_id"]; ok {
				deptID = toInt64Value(v)
			}
		}
		if deptID == 0 {
			if v, ok := workflow.FormData["department_id"]; ok {
				deptID = toInt64Value(v)
			}
		}
		if deptID == 0 {
			assetID := workflow.BusinessID
			if assetID == 0 {
				if v, ok := workflow.FormData["asset_id"]; ok {
					assetID = toInt64Value(v)
				}
			}
			if assetID > 0 {
				if asset, ok := cache.getAsset(assetID); ok {
					deptID = inventoryTaskDepartmentID(&asset)
				}
			}
		}
		if deptID == 0 {
			deptID = cache.getUserDepartmentID(workflow.InitiatorID)
		}

	case model.BusinessTypeAssetReceive:
		assetID := workflow.BusinessID
		if assetID == 0 {
			if v, ok := workflow.FormData["asset_id"]; ok {
				assetID = toInt64Value(v)
			}
		}
		if assetID > 0 {
			if asset, ok := cache.getAsset(assetID); ok {
				deptID = pickAssetReceiveDepartmentID(asset.PendingDepartmentID, asset.ResponsibleDepartmentID)
				if deptID == 0 && asset.PendingUserID != nil && *asset.PendingUserID > 0 {
					deptID = cache.getUserDepartmentID(*asset.PendingUserID)
				}
				if deptID == 0 && asset.ResponsibleUserID != nil && *asset.ResponsibleUserID > 0 {
					deptID = cache.getUserDepartmentID(*asset.ResponsibleUserID)
				}
			}
		}
		if deptID == 0 {
			if v, ok := workflow.FormData["pending_department"]; ok {
				deptID = toInt64Value(v)
			}
		}
		if deptID == 0 {
			if v, ok := workflow.FormData["pending_department_id"]; ok {
				deptID = toInt64Value(v)
			}
		}
		if deptID == 0 {
			if v, ok := workflow.FormData["pending_user_id"]; ok {
				deptID = cache.getUserDepartmentID(toInt64Value(v))
			}
		}

	case model.BusinessTypeInventory:
		taskID := workflow.BusinessID
		if taskID == 0 {
			if v, ok := workflow.FormData["task_id"]; ok {
				taskID = toInt64Value(v)
			}
		}
		if taskID > 0 {
			if task, ok := cache.getInventoryTaskLite(taskID); ok && task.AssetID > 0 {
				if asset, ok := cache.getAsset(task.AssetID); ok {
					deptID = inventoryTaskDepartmentID(&asset)
				}
			}
		}

	case model.BusinessTypeGeneralApply, model.BusinessTypeGeneralReturn, model.BusinessTypeGeneralAssign:
		if v, ok := workflow.FormData["department_id"]; ok {
			deptID = toInt64Value(v)
		}
	case model.BusinessTypePurchaseEntry, model.BusinessTypePurchaseEntryLowValue:
		if v, ok := workflow.FormData["department_id"]; ok {
			deptID = toInt64Value(v)
		}
	}

	if deptID == 0 {
		deptID = cache.getUserDepartmentID(workflow.InitiatorID)
	}
	return deptID
}

func resolvePurchaseEntryReimbursementDepartmentIDWithCache(instance *model.WorkflowInstance, role string, cache *workflowPendingResolveCache) int64 {
	if instance == nil || cache == nil {
		return 0
	}
	if !model.IsPurchaseEntryBusinessType(instance.BusinessType) || instance.CurrentStep != 4 {
		return 0
	}
	if strings.TrimSpace(role) != model.RolePurchase {
		return 0
	}
	if deptID := cache.getUserDepartmentID(instance.InitiatorID); deptID > 0 {
		return deptID
	}
	return 0
}

func resolvePurchaseEntryReimbursementDepartmentID(instance *model.WorkflowInstance, role string) int64 {
	if instance == nil {
		return 0
	}
	if !model.IsPurchaseEntryBusinessType(instance.BusinessType) || instance.CurrentStep != 4 {
		return 0
	}
	if strings.TrimSpace(role) != model.RolePurchase {
		return 0
	}
	if deptID, err := model.GetUserDepartmentID(instance.InitiatorID); err == nil && deptID > 0 {
		return deptID
	}
	return 0
}

func resolveWorkflowLocationForRole(instance *model.WorkflowInstance, cache *workflowPendingResolveCache) string {
	if instance == nil {
		return ""
	}
	for _, key := range []string{"pending_location", "target_location", "target_storage_location", "asset_location", "location", "return_location"} {
		if location := strings.TrimSpace(fmt.Sprintf("%v", instance.FormData[key])); location != "" && location != "<nil>" {
			return location
		}
	}
	assetID := instance.BusinessID
	if instance.BusinessType == model.BusinessTypeInventory {
		// Inventory workflows store the inventory task ID in BusinessID.
		assetID = toInt64Value(instance.FormData["asset_id"])
	} else if assetID == 0 {
		assetID = toInt64Value(instance.FormData["asset_id"])
	}
	if assetID <= 0 {
		return ""
	}
	if cache != nil {
		if asset, ok := cache.getAsset(assetID); ok {
			if location := strings.TrimSpace(asset.PendingLocation); location != "" {
				return location
			}
			return strings.TrimSpace(asset.Location)
		}
		return ""
	}
	var asset model.ITAsset
	if err := model.DB.Select("location", "pending_location").First(&asset, assetID).Error; err != nil {
		return ""
	}
	if location := strings.TrimSpace(asset.PendingLocation); location != "" {
		return location
	}
	return strings.TrimSpace(asset.Location)
}

func resolveWorkflowLocationRoleUserIDs(instance *model.WorkflowInstance, role string, cache *workflowPendingResolveCache) []int64 {
	location := resolveWorkflowLocationForRole(instance, cache)
	if location == "" {
		return nil
	}
	ids, _, err := model.ResolveLocationRoleUserIDs(location, role)
	if err != nil || len(ids) == 0 {
		return nil
	}
	return ids
}

func hasWorkflowLocationRoleAssignments(instance *model.WorkflowInstance) bool {
	return hasWorkflowLocationRoleAssignmentsWithCache(instance, nil)
}

func hasWorkflowLocationRoleAssignmentsWithCache(instance *model.WorkflowInstance, cache *workflowPendingResolveCache) bool {
	if instance == nil {
		return false
	}
	for _, pendingRole := range resolveWorkflowPendingRolesForInstance(instance) {
		if len(resolveWorkflowLocationRoleUserIDs(instance, pendingRole, cache)) > 0 {
			return true
		}
	}
	return false
}

func resolveWorkflowDepartmentRoleUserIDsWithCache(instance *model.WorkflowInstance, role string, cache *workflowPendingResolveCache) []int64 {
	if instance == nil || cache == nil {
		return nil
	}
	if ids := resolveWorkflowLocationRoleUserIDs(instance, role, cache); len(ids) > 0 {
		return ids
	}
	if model.IsPurchaseEntryBusinessType(instance.BusinessType) {
		if reimbursementDeptID := resolvePurchaseEntryReimbursementDepartmentIDWithCache(instance, role, cache); reimbursementDeptID > 0 {
			userIDs, _, err := model.ResolveDepartmentRoleUserIDs(reimbursementDeptID, role)
			if err != nil {
				return nil
			}
			return userIDs
		}
		return resolvePurchaseEntryDepartmentRoleUserIDs(instance, role)
	}
	deptID := resolveWorkflowITEngineerDepartmentIDForWorkflowWithCache(instance, cache)
	if deptID <= 0 {
		return nil
	}
	if role == model.RoleITEngineer {
		return resolveITEngineerUserIDsForDepartmentWithCache(deptID, cache)
	}
	ids, _, err := model.ResolveDepartmentRoleUserIDs(deptID, role)
	if err != nil || len(ids) == 0 {
		return nil
	}
	return ids
}

func resolveWorkflowDepartmentRoleUserIDs(instance *model.WorkflowInstance, role string) []int64 {
	if instance == nil {
		return nil
	}
	if ids := resolveWorkflowLocationRoleUserIDs(instance, role, nil); len(ids) > 0 {
		return ids
	}
	if model.IsPurchaseEntryBusinessType(instance.BusinessType) {
		if reimbursementDeptID := resolvePurchaseEntryReimbursementDepartmentID(instance, role); reimbursementDeptID > 0 {
			userIDs, _, err := model.ResolveDepartmentRoleUserIDs(reimbursementDeptID, role)
			if err != nil {
				return nil
			}
			return userIDs
		}
		return resolvePurchaseEntryDepartmentRoleUserIDs(instance, role)
	}
	deptID := resolveWorkflowITEngineerDepartmentIDForWorkflow(instance)
	if deptID <= 0 {
		return nil
	}
	if role == model.RoleITEngineer {
		return resolveITEngineerUserIDsForDepartment(deptID)
	}
	ids, _, err := model.ResolveDepartmentRoleUserIDs(deptID, role)
	if err != nil || len(ids) == 0 {
		return nil
	}
	return ids
}

func resolvePurchaseEntryDepartmentRoleUserIDs(instance *model.WorkflowInstance, role string) []int64 {
	if instance == nil || !model.IsPurchaseEntryBusinessType(instance.BusinessType) {
		return nil
	}
	departmentIDs := collectPurchaseEntryDepartmentIDsFromFormData(instance.FormData)
	if len(departmentIDs) == 0 {
		return nil
	}
	userIDs := make([]int64, 0)
	for _, departmentID := range departmentIDs {
		current, _, err := model.ResolveDepartmentRoleUserIDs(departmentID, role)
		if err != nil {
			continue
		}
		userIDs = append(userIDs, current...)
	}
	return uniquePositiveInt64(userIDs)
}

func resolveWorkflowStepAssigneeUserIDsWithCache(instance *model.WorkflowInstance, cache *workflowPendingResolveCache) ([]int64, bool) {
	if cache == nil {
		return model.ResolveWorkflowStepAssigneeUserIDs(instance)
	}
	facts := model.WorkflowAssignmentFacts{}
	if instance != nil {
		switch instance.BusinessType {
		case model.BusinessTypeAssetReceive:
			assetID := instance.BusinessID
			if assetID <= 0 {
				assetID = toInt64Value(instance.FormData["asset_id"])
			}
			if instance.CurrentStep == 2 && toInt64Value(instance.FormData["pending_user_id"]) <= 0 && assetID > 0 {
				if asset, ok := cache.getAsset(assetID); ok && asset.PendingUserID != nil {
					facts.AssetPendingUserID = *asset.PendingUserID
				}
			}
		case model.BusinessTypeInventory:
			taskID := instance.BusinessID
			if taskID <= 0 {
				taskID = toInt64Value(instance.FormData["task_id"])
			}
			if task, ok := cache.getInventoryTaskLite(taskID); ok {
				facts.InventoryAssigneeID = task.AssigneeID
			}
		case model.BusinessTypeIntangibleAssign:
			if instance.CurrentStep == 2 {
				departmentID := toInt64Value(instance.FormData["target_department_id"])
				facts.TargetDepartmentUserIDs = cache.getActiveDepartmentUserIDs(departmentID)
			}
		}
	}
	return model.ResolveWorkflowStepAssigneeUserIDsWithFacts(instance, facts)
}

func resolveWorkflowPendingUserIDsForRoleWithCache(instance *model.WorkflowInstance, role string, cache *workflowPendingResolveCache) []int64 {
	if cache == nil {
		return resolveWorkflowPendingUserIDsForRole(instance, role)
	}
	if instance == nil {
		return nil
	}
	role = strings.TrimSpace(role)
	if role == "" {
		return nil
	}
	if delegatedTo := resolveWorkflowStepDelegatedToUserIDWithCache(instance, instance.CurrentStep, role, cache); delegatedTo > 0 {
		return []int64{delegatedTo}
	}
	if model.IsPurchaseEntryBusinessType(instance.BusinessType) && (instance.CurrentStep == 4 || (instance.CurrentStep == 1 && instance.FormData["withdraw_mode"] == "rollback")) && role == model.RolePurchase {
		if instance.InitiatorID > 0 {
			return []int64{instance.InitiatorID}
		}
		return nil
	}
	if assignedUserIDs, restricted := resolveWorkflowStepAssigneeUserIDsWithCache(instance, cache); restricted {
		return assignedUserIDs
	}

	if role == model.RoleEmployee {
		switch instance.BusinessType {
		case model.BusinessTypeTransfer:
			if isTransferTargetConfirmationStep(instance) {
				if targetID := resolveWorkflowTargetUserID(instance.FormData); targetID > 0 {
					return []int64{targetID}
				}
			}
		case model.BusinessTypeGeneralAssign:
			if instance.CurrentStep == 2 {
				if targetID := toInt64Value(instance.FormData["target_user_id"]); targetID > 0 {
					return []int64{targetID}
				}
			}
		case model.BusinessTypeAssetReceive:
			if instance.CurrentStep == 2 {
				pendingID := toInt64Value(instance.FormData["pending_user_id"])
				if pendingID == 0 && instance.BusinessID > 0 {
					if asset, ok := cache.getAsset(instance.BusinessID); ok && asset.PendingUserID != nil {
						pendingID = *asset.PendingUserID
					}
				}
				if pendingID > 0 {
					return []int64{pendingID}
				}
			} else if instance.CurrentStep >= 3 {
				if reviewerID := resolveAssetReceiveCorrectionReviewerUserID(instance); reviewerID > 0 {
					return []int64{reviewerID}
				}
			}
		}
		if instance.InitiatorID > 0 {
			return []int64{instance.InitiatorID}
		}
		return nil
	}

	if ids := resolveWorkflowLocationRoleUserIDs(instance, role, cache); len(ids) > 0 {
		return ids
	}
	if hasWorkflowLocationRoleAssignmentsWithCache(instance, cache) {
		return nil
	}
	if role == model.RoleITEngineer {
		if model.IsPurchaseEntryBusinessType(instance.BusinessType) {
			return resolveWorkflowDepartmentRoleUserIDsWithCache(instance, role, cache)
		}
		if instance.BusinessType == model.BusinessTypeInventory {
			taskID := instance.BusinessID
			if taskID == 0 {
				if v, ok := instance.FormData["task_id"]; ok {
					taskID = toInt64Value(v)
				}
			}
			if taskID > 0 {
				task, hasTask := cache.getInventoryTaskLite(taskID)
				deptID := resolveWorkflowITEngineerDepartmentIDForWorkflowWithCache(instance, cache)
				if deptID == 0 && hasTask && task.AssigneeID > 0 {
					deptID = cache.getUserDepartmentID(task.AssigneeID)
				}
				if deptID > 0 {
					if ids := resolveITEngineerUserIDsForDepartmentWithCache(deptID, cache); len(ids) > 0 {
						return ids
					}
				}
			}
			return nil
		}

		deptID := resolveWorkflowITEngineerDepartmentIDForWorkflowWithCache(instance, cache)
		if deptID > 0 {
			if ids := resolveITEngineerUserIDsForDepartmentWithCache(deptID, cache); len(ids) > 0 {
				return ids
			}
		}
		return nil
	}

	if role == model.RoleAssetAdmin {
		if instance.BusinessType == model.BusinessTypeInventory {
			taskID := instance.BusinessID
			if taskID == 0 {
				if v, ok := instance.FormData["task_id"]; ok {
					taskID = toInt64Value(v)
				}
			}
			if taskID > 0 {
				task, hasTask := cache.getInventoryTaskLite(taskID)
				deptID := resolveWorkflowITEngineerDepartmentIDForWorkflowWithCache(instance, cache)
				if deptID == 0 && hasTask && task.AssigneeID > 0 {
					deptID = cache.getUserDepartmentID(task.AssigneeID)
				}
				if deptID > 0 {
					if ids, _, err := model.ResolveDepartmentRoleUserIDs(deptID, model.RoleAssetAdmin); err == nil && len(ids) > 0 {
						return ids
					}
				}
			}
			return nil
		}
	}

	if ids := resolveWorkflowDepartmentRoleUserIDsWithCache(instance, role, cache); len(ids) > 0 {
		return ids
	}
	return nil
}

func resolveWorkflowPendingUserIDsForRole(instance *model.WorkflowInstance, role string) []int64 {
	if instance == nil {
		return nil
	}
	role = strings.TrimSpace(role)
	if role == "" {
		return nil
	}
	if delegatedTo := resolveWorkflowStepDelegatedToUserID(instance, instance.CurrentStep, role); delegatedTo > 0 {
		return []int64{delegatedTo}
	}
	if model.IsPurchaseEntryBusinessType(instance.BusinessType) && (instance.CurrentStep == 4 || (instance.CurrentStep == 1 && instance.FormData["withdraw_mode"] == "rollback")) && role == model.RolePurchase {
		if instance.InitiatorID > 0 {
			return []int64{instance.InitiatorID}
		}
		return nil
	}
	if assignedUserIDs, restricted := model.ResolveWorkflowStepAssigneeUserIDs(instance); restricted {
		return assignedUserIDs
	}
	if role == model.RoleEmployee {
		switch instance.BusinessType {
		case model.BusinessTypeTransfer:
			if isTransferTargetConfirmationStep(instance) {
				if targetID := resolveWorkflowTargetUserID(instance.FormData); targetID > 0 {
					return []int64{targetID}
				}
			}
		case model.BusinessTypeGeneralAssign:
			if instance.CurrentStep == 2 {
				if targetID := toInt64Value(instance.FormData["target_user_id"]); targetID > 0 {
					return []int64{targetID}
				}
			}
		case model.BusinessTypeAssetReceive:
			if instance.CurrentStep == 2 {
				pendingID := toInt64Value(instance.FormData["pending_user_id"])
				if pendingID == 0 && instance.BusinessID > 0 {
					var asset model.ITAsset
					if err := model.DB.Select("pending_user_id").First(&asset, instance.BusinessID).Error; err == nil {
						if asset.PendingUserID != nil {
							pendingID = *asset.PendingUserID
						}
					}
				}
				if pendingID > 0 {
					return []int64{pendingID}
				}
			}
		}
		if instance.InitiatorID > 0 {
			return []int64{instance.InitiatorID}
		}
		return nil
	}
	if ids := resolveWorkflowLocationRoleUserIDs(instance, role, nil); len(ids) > 0 {
		return ids
	}
	if hasWorkflowLocationRoleAssignments(instance) {
		return nil
	}
	if role == model.RoleITEngineer {
		if model.IsPurchaseEntryBusinessType(instance.BusinessType) {
			return resolveWorkflowDepartmentRoleUserIDs(instance, role)
		}
		if instance.BusinessType == model.BusinessTypeInventory {
			taskID := instance.BusinessID
			if taskID == 0 {
				if v, ok := instance.FormData["task_id"]; ok {
					taskID = toInt64Value(v)
				}
			}
			if taskID > 0 {
				var task model.InventoryTask
				_ = model.DB.Select("assignee_id").First(&task, taskID).Error
				deptID := resolveWorkflowITEngineerDepartmentIDForWorkflow(instance)
				if deptID == 0 && task.AssigneeID > 0 {
					if assigneeDeptID, err := model.GetUserDepartmentID(task.AssigneeID); err == nil && assigneeDeptID > 0 {
						deptID = assigneeDeptID
					}
				}
				if deptID > 0 {
					if ids := resolveITEngineerUserIDsForDepartment(deptID); len(ids) > 0 {
						return ids
					}
				}
			}
			return nil
		}
		deptID := resolveWorkflowITEngineerDepartmentIDForWorkflow(instance)
		if deptID > 0 {
			if ids := resolveITEngineerUserIDsForDepartment(deptID); len(ids) > 0 {
				return ids
			}
		}
		return nil
	}
	if role == model.RoleAssetAdmin {
		if instance.BusinessType == model.BusinessTypeInventory {
			taskID := instance.BusinessID
			if taskID == 0 {
				if v, ok := instance.FormData["task_id"]; ok {
					taskID = toInt64Value(v)
				}
			}
			if taskID > 0 {
				var task model.InventoryTask
				_ = model.DB.Select("assignee_id").First(&task, taskID).Error
				deptID := resolveWorkflowITEngineerDepartmentIDForWorkflow(instance)
				if deptID == 0 && task.AssigneeID > 0 {
					if assigneeDeptID, deptErr := model.GetUserDepartmentID(task.AssigneeID); deptErr == nil && assigneeDeptID > 0 {
						deptID = assigneeDeptID
					}
				}
				if deptID > 0 {
					if ids, _, err := model.ResolveDepartmentRoleUserIDs(deptID, model.RoleAssetAdmin); err == nil && len(ids) > 0 {
						return ids
					}
				}
			}
			return nil
		}
	}
	if ids := resolveWorkflowDepartmentRoleUserIDs(instance, role); len(ids) > 0 {
		return ids
	}
	return nil
}

func resolveInventoryWorkflowAssigneeName(workflow model.WorkflowInstance) string {
	if name, ok := workflow.FormData["assignee_name"].(string); ok {
		if trimmed := strings.TrimSpace(name); trimmed != "" {
			return trimmed
		}
	}
	if assigneeID := toInt64Value(workflow.FormData["assignee_id"]); assigneeID > 0 {
		if name := getUserNameByID(assigneeID); name != "" {
			return name
		}
	}
	taskID := workflow.BusinessID
	if taskID == 0 {
		if v, ok := workflow.FormData["task_id"]; ok {
			taskID = toInt64Value(v)
		}
	}
	if taskID > 0 {
		var task model.InventoryTask
		if err := model.DB.Select("assignee_id").First(&task, taskID).Error; err == nil && task.AssigneeID > 0 {
			if name := getUserNameByID(task.AssigneeID); name != "" {
				return name
			}
		}
	}
	return ""
}

func resolveWorkflowPendingRolesForInstance(instance *model.WorkflowInstance) []string {
	return model.ResolveWorkflowPendingRoles(instance)
}

func preloadPendingResolveCacheForWorkflows(workflows []model.WorkflowInstance, userRoles []string, cache *workflowPendingResolveCache) {
	if cache == nil || len(workflows) == 0 {
		return
	}

	hasEmployeeRole := containsRole(userRoles, model.RoleEmployee)
	hasITRole := containsRole(userRoles, model.RoleITEngineer)

	roleSet := make(map[string]struct{})
	taskIDs := make([]int64, 0)
	assetIDs := make([]int64, 0)
	userIDs := make([]int64, 0)
	targetDepartmentIDs := make([]int64, 0)

	addTask := func(taskID int64) {
		if taskID > 0 {
			taskIDs = append(taskIDs, taskID)
		}
	}
	addAsset := func(assetID int64) {
		if assetID > 0 {
			assetIDs = append(assetIDs, assetID)
		}
	}
	addUser := func(userID int64) {
		if userID > 0 {
			userIDs = append(userIDs, userID)
		}
	}

	cache.preloadWorkflowStepDelegations(workflows)
	for i := range workflows {
		wf := &workflows[i]
		addUser(wf.InitiatorID)
		switch wf.BusinessType {
		case model.BusinessTypeInventory:
			taskID := wf.BusinessID
			if taskID == 0 {
				taskID = toInt64Value(wf.FormData["task_id"])
			}
			addTask(taskID)
		case model.BusinessTypeAssetReceive:
			if wf.CurrentStep == 2 && toInt64Value(wf.FormData["pending_user_id"]) <= 0 {
				assetID := wf.BusinessID
				if assetID <= 0 {
					assetID = toInt64Value(wf.FormData["asset_id"])
				}
				addAsset(assetID)
			}
		case model.BusinessTypeIntangibleAssign:
			if wf.CurrentStep == 2 {
				targetDepartmentIDs = append(targetDepartmentIDs, toInt64Value(wf.FormData["target_department_id"]))
			}
		}

		pendingRoles := resolveWorkflowPendingRolesForInstance(wf)
		wfNeedsITResolve := false
		for _, role := range pendingRoles {
			role = strings.TrimSpace(role)
			if role == "" {
				continue
			}
			if !containsRole(userRoles, role) {
				continue
			}
			roleSet[role] = struct{}{}
			if role == model.RoleITEngineer {
				wfNeedsITResolve = true
			}
		}

		if hasEmployeeRole {
			switch wf.BusinessType {
			case model.BusinessTypeTransfer:
				if isTransferTargetConfirmationStep(wf) {
					addUser(resolveWorkflowTargetUserID(wf.FormData))
				}
			case model.BusinessTypeGeneralAssign:
				if wf.CurrentStep == 2 {
					addUser(toInt64Value(wf.FormData["target_user_id"]))
				}
			case model.BusinessTypeAssetReceive:
				if wf.CurrentStep == 2 {
					addUser(toInt64Value(wf.FormData["pending_user_id"]))
					assetID := wf.BusinessID
					if assetID == 0 {
						assetID = toInt64Value(wf.FormData["asset_id"])
					}
					addAsset(assetID)
				}
			}
		}

		if hasITRole && wfNeedsITResolve {
			switch wf.BusinessType {
			case model.BusinessTypeWarrantyExpiring:
				addAsset(wf.BusinessID)
			case model.BusinessTypeRepair, model.BusinessTypeReturn, model.BusinessTypeScrap, model.BusinessTypeAssetReceive:
				assetID := wf.BusinessID
				if assetID == 0 {
					assetID = toInt64Value(wf.FormData["asset_id"])
				}
				addAsset(assetID)
			case model.BusinessTypeInventory:
				taskID := wf.BusinessID
				if taskID == 0 {
					taskID = toInt64Value(wf.FormData["task_id"])
				}
				addTask(taskID)
			case model.BusinessTypeGeneralApply, model.BusinessTypeGeneralReturn, model.BusinessTypeGeneralAssign:
				if deptID := toInt64Value(wf.FormData["department_id"]); deptID > 0 {
					cache.preloadDepartmentITUserIDs([]int64{deptID})
				}
			}
		}

	}

	for role := range roleSet {
		_ = cache.getRoleUserIDs(role)
	}

	cache.preloadActiveDepartmentUserIDs(targetDepartmentIDs)
	cache.preloadInventoryTasks(taskIDs)
	for _, taskID := range uniquePositiveInt64(taskIDs) {
		task, ok := cache.taskByID[taskID]
		if !ok {
			continue
		}
		addUser(task.AssigneeID)
		addAsset(task.AssetID)
	}

	cache.preloadAssets(assetIDs)

	deptIDs := make([]int64, 0)
	addDept := func(deptID int64) {
		if deptID > 0 {
			deptIDs = append(deptIDs, deptID)
		}
	}
	for _, assetID := range uniquePositiveInt64(assetIDs) {
		asset, ok := cache.assetByID[assetID]
		if !ok {
			continue
		}
		if asset.PendingDepartmentID != nil {
			addDept(*asset.PendingDepartmentID)
		}
		if asset.ResponsibleDepartmentID != nil {
			addDept(*asset.ResponsibleDepartmentID)
		}
		if asset.PendingUserID != nil {
			addUser(*asset.PendingUserID)
		}
		if asset.ResponsibleUserID != nil {
			addUser(*asset.ResponsibleUserID)
		}
	}

	cache.preloadUsers(userIDs)
	for _, userID := range uniquePositiveInt64(userIDs) {
		if deptID := cache.getUserDepartmentID(userID); deptID > 0 {
			addDept(deptID)
		}
	}

	cache.preloadDepartmentITUserIDs(deptIDs)
}

func filterPendingWorkflowsForUser(workflows []model.WorkflowInstance, userID int64, userRoles []string, username, realName string) []model.WorkflowInstance {
	if len(workflows) == 0 {
		return nil
	}
	if containsRole(userRoles, model.RoleAdmin) {
		return workflows
	}
	if userID <= 0 {
		return nil
	}
	trimmedUsername := strings.TrimSpace(username)
	trimmedRealName := strings.TrimSpace(realName)
	nameAliases := make([]string, 0, 2)
	if trimmedUsername != "" {
		nameAliases = append(nameAliases, trimmedUsername)
	}
	if trimmedRealName != "" && !strings.EqualFold(trimmedRealName, trimmedUsername) {
		nameAliases = append(nameAliases, trimmedRealName)
	}
	resolveCache := newWorkflowPendingResolveCache()
	preloadPendingResolveCacheForWorkflows(workflows, userRoles, resolveCache)
	scopedLocations, hasLocationScope := model.GetUserScopedLocationRules(userID, userRoles)
	userRoleSet := make(map[string]struct{}, len(userRoles))
	for _, role := range userRoles {
		role = strings.TrimSpace(role)
		if role == "" {
			continue
		}
		userRoleSet[role] = struct{}{}
	}
	filtered := make([]model.WorkflowInstance, 0, len(workflows))
	for _, wf := range workflows {
		currentRole := strings.TrimSpace(wf.GetCurrentStepRole())
		if currentRole == "" {
			currentRole = strings.TrimSpace(wf.CurrentRole)
		}
		if delegatedToUserID := resolveWorkflowStepDelegatedToUserIDWithCache(&wf, wf.CurrentStep, currentRole, resolveCache); delegatedToUserID > 0 {
			if delegatedToUserID == userID {
				filtered = append(filtered, wf)
			}
			continue
		}
		matched := false
		assignedUserIDs, assigneeRestricted := resolveWorkflowStepAssigneeUserIDsWithCache(&wf, resolveCache)
		if containsUserID(assignedUserIDs, userID) {
			matched = true
		}
		if model.IsPurchaseEntryBusinessType(wf.BusinessType) && (wf.CurrentStep == 4 || (wf.CurrentStep == 1 && wf.FormData["withdraw_mode"] == "rollback")) && wf.InitiatorID == userID {
			matched = true
		}
		if !matched && wf.BusinessType == model.BusinessTypeAssetReceive && wf.CurrentStep >= 3 {
			if reviewerID := resolveAssetReceiveCorrectionReviewerUserID(&wf); reviewerID > 0 && reviewerID == userID {
				matched = true
			}
		}

		if wf.BusinessType == model.BusinessTypeInventory {
			taskID := wf.BusinessID
			if taskID == 0 {
				taskID = toInt64Value(wf.FormData["task_id"])
			}
			if taskID > 0 {
				if task, ok := resolveCache.getInventoryTaskLite(taskID); ok && task.AssigneeID == userID {
					matched = true
				}
			}
		}

		if !matched && !assigneeRestricted {
			pendingRoles := resolveWorkflowPendingRolesForInstance(&wf)
			for _, pendingRole := range pendingRoles {
				if _, ok := userRoleSet[pendingRole]; !ok {
					continue
				}
				if hasLocationScope && model.IsLocationScopedRole(pendingRole) {
					location := resolveWorkflowLocationForRole(&wf, resolveCache)
					if location == "" || !locationMatchesScopedNames(location, scopedLocations) {
						continue
					}
				}
				if containsUserID(resolveWorkflowPendingUserIDsForRoleWithCache(&wf, pendingRole, resolveCache), userID) {
					matched = true
					break
				}
			}
		}
		if !matched && !assigneeRestricted {
			if currentRole != "" {
				for _, alias := range nameAliases {
					if strings.EqualFold(currentRole, alias) {
						matched = true
						break
					}
				}
			}
		}
		if matched {
			filtered = append(filtered, wf)
		}
	}
	return filtered
}

// TransferPage 资产转移处理页面
func (h *WorkflowHandler) TransferPage(c *gin.Context) {
	id := c.Param("id")
	userID, _ := c.Get("user_id")
	role, _ := c.Get("role")
	rolesVal, _ := c.Get("roles")
	var roles []string
	if rlist, ok := rolesVal.([]string); ok && len(rlist) > 0 {
		roles = rlist
	} else if rstr, ok := role.(string); ok && rstr != "" {
		roles = []string{rstr}
	}
	rolesStr := strings.Join(roles, ",")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	var workflow model.WorkflowInstance
	if err := model.DB.Preload("Initiator").Where("id = ?", id).First(&workflow).Error; err != nil {
		c.HTML(http.StatusNotFound, "error.html", gin.H{
			"title":   "流程不存在",
			"message": "未找到指定的工作流",
		})
		return
	}
	if forbidWorkflowPageIfNoAccess(c, &workflow) {
		return
	}

	assetID := workflow.BusinessID
	if assetID == 0 {
		if v, ok := workflow.FormData["asset_id"]; ok {
			assetID = toInt64Value(v)
		}
	}

	var asset model.ITAsset
	var assetPtr *model.ITAsset
	if assetID > 0 {
		if err := model.DB.Preload("ResponsibleUser").Preload("ResponsibleDepartment").First(&asset, assetID).Error; err == nil {
			assetPtr = &asset
		}
	}

	targetUserName := "-"
	targetDeptName := "-"
	targetLocation := strings.TrimSpace(fmt.Sprintf("%v", workflow.FormData["target_location"]))
	if targetLocation == "" && assetPtr != nil {
		targetLocation = strings.TrimSpace(assetPtr.PendingLocation)
	}
	if targetLocation == "" {
		targetLocation = "-"
	}
	if targetUserID := resolveWorkflowTargetUserID(workflow.FormData); targetUserID > 0 {
		var targetUser model.User
		if err := model.DB.Select("id", "username", "real_name", "department_id").First(&targetUser, targetUserID).Error; err == nil {
			targetUserName = strings.TrimSpace(targetUser.RealName)
			if targetUserName == "" {
				targetUserName = strings.TrimSpace(targetUser.Username)
			}
			if targetUser.DepartmentID != nil {
				var dept model.Department
				if err := model.DB.Select("id", "name").First(&dept, *targetUser.DepartmentID).Error; err == nil && strings.TrimSpace(dept.Name) != "" {
					targetDeptName = strings.TrimSpace(dept.Name)
				}
			}
		}
	}
	if targetDeptName == "-" {
		if targetDeptID := resolveWorkflowTargetDepartmentID(workflow.FormData); targetDeptID > 0 {
			var dept model.Department
			if err := model.DB.Select("id", "name").First(&dept, targetDeptID).Error; err == nil && strings.TrimSpace(dept.Name) != "" {
				targetDeptName = strings.TrimSpace(dept.Name)
			}
		}
	}

	currentStepName := workflow.GetCurrentStepName()
	if isTransferTargetConfirmationStep(&workflow) && strings.TrimSpace(currentStepName) == "" {
		currentStepName = "目标责任人确认接收"
	}
	if workflow.BusinessType == model.BusinessTypeTransfer && workflow.CurrentStep == 2 && workflow.TotalSteps == 2 && strings.TrimSpace(workflow.CurrentRole) == model.RoleEmployee {
		currentStepName = "目标责任人确认接收"
	}
	var submitLabel string
	if isTransferTargetConfirmationStep(&workflow) {
		submitLabel = "确认接收"
	} else {
		submitLabel = "审批通过"
	}

	c.HTML(http.StatusOK, "workflow_transfer.html", gin.H{
		"title":             util.TitleWithSystemName("资产转移"),
		"page_title":        "资产转移",
		"user":              user,
		"role":              role,
		"roles":             roles,
		"roles_str":         rolesStr,
		"workflow":          &workflow,
		"asset":             assetPtr,
		"current_step_name": currentStepName,
		"target_user_name":  targetUserName,
		"target_dept_name":  targetDeptName,
		"target_location":   targetLocation,
		"submit_label":      submitLabel,
	})
}

func toInt64Value(value interface{}) int64 {
	switch v := value.(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case int32:
		return int64(v)
	case float64:
		return int64(v)
	case float32:
		return int64(v)
	case json.Number:
		id, _ := v.Int64()
		return id
	case string:
		id, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		return id
	}
	return 0
}

// formDataInt64 从 map 安全读取 int64，兼容 json.Number/float64/int64/string。
func formDataInt64(fd map[string]interface{}, key string) int64 {
	if fd == nil {
		return 0
	}
	v, ok := fd[key]
	if !ok {
		return 0
	}
	return toInt64Value(v)
}

// formDataFloat64 从 map 安全读取 float64，兼容 json.Number/float64/int64/string。
// 用于 quantity/price/original_value 等非 ID 数值字段。
func formDataFloat64(fd map[string]interface{}, key string) float64 {
	if fd == nil {
		return 0
	}
	v, ok := fd[key]
	if !ok {
		return 0
	}
	switch val := v.(type) {
	case float64:
		return val
	case float32:
		return float64(val)
	case json.Number:
		f, _ := val.Float64()
		return f
	case int64:
		return float64(val)
	case int:
		return float64(val)
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(val), 64)
		return f
	}
	return 0
}

func toTrimmedStringValue(value interface{}) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(v)
	default:
		text := strings.TrimSpace(fmt.Sprintf("%v", v))
		if text == "<nil>" {
			return ""
		}
		return text
	}
}

func resolveWorkflowTargetUserID(formData map[string]interface{}) int64 {
	if len(formData) == 0 {
		return 0
	}
	if targetID := toInt64Value(formData["target_user_id"]); targetID > 0 {
		return targetID
	}
	return toInt64Value(formData["to_user_id"])
}

func resolveWorkflowTargetDepartmentID(formData map[string]interface{}) int64 {
	if len(formData) == 0 {
		return 0
	}
	if targetID := toInt64Value(formData["target_department_id"]); targetID > 0 {
		return targetID
	}
	return toInt64Value(formData["to_department_id"])
}

func isTransferTargetConfirmationStep(instance *model.WorkflowInstance) bool {
	if instance == nil || instance.BusinessType != model.BusinessTypeTransfer {
		return false
	}
	if isLegacySingleStepTransfer(instance) {
		return true
	}
	if instance.CurrentStep == 2 && instance.TotalSteps == 2 && strings.TrimSpace(instance.CurrentRole) == model.RoleEmployee {
		return true
	}
	if instance.CurrentStep <= 1 {
		return false
	}
	role := strings.TrimSpace(instance.CurrentRole)
	if role == "" && model.DB != nil {
		role = strings.TrimSpace(instance.GetCurrentStepRole())
	}
	return role == model.RoleEmployee
}

func isLegacySingleStepTransfer(instance *model.WorkflowInstance) bool {
	if instance == nil {
		return false
	}
	return instance.BusinessType == model.BusinessTypeTransfer && instance.CurrentStep == 1 && instance.TotalSteps <= 1
}

func buildPendingRoleCondition(role string) (string, []interface{}) {
	if strings.TrimSpace(role) == "" {
		return "", nil
	}
	clauses := make([]string, 0)
	args := make([]interface{}, 0)
	specialTypes := make(map[string]struct{})

	addStep := func(businessType string, step int) {
		if strings.TrimSpace(businessType) == "" || step <= 0 {
			return
		}
		specialTypes[businessType] = struct{}{}
		clauses = append(clauses, "(business_type = ? AND current_step = ?)")
		args = append(args, businessType, step)
	}

	switch role {
	case model.RolePurchase:
		addStep(model.BusinessTypePurchaseEntry, 1)
	case model.RoleAssetAdmin:
		addStep(model.BusinessTypePurchaseEntry, 2)
		addStep(model.BusinessTypeRepair, 2)
		addStep(model.BusinessTypeReturn, 2)
		// 资产下发第一步允许资产管理员处理
		addStep(model.BusinessTypeAssetReceive, 1)
		// 资产领用修正审核（员工提交修正后）
		addStep(model.BusinessTypeAssetReceive, 3)
		addStep(model.BusinessTypeInventory, 1)
	case model.RoleITEngineer:
		addStep(model.BusinessTypePurchaseEntry, 3)
		addStep(model.BusinessTypeRepair, 2)
		addStep(model.BusinessTypeAssetReceive, 1)
		// 归还流程支持 IT 工程师协同处理
		addStep(model.BusinessTypeReturn, 2)
		addStep(model.BusinessTypeWarrantyExpiring, 1)
		addStep(model.BusinessTypeInventory, 1)
		addStep(model.BusinessTypeGeneralApply, 2)
		addStep(model.BusinessTypeGeneralReturn, 2)
		addStep(model.BusinessTypeGeneralAssign, 2)
	case model.RoleFinance:
		addStep(model.BusinessTypePurchaseEntry, 5)
	case model.RoleEmployee:
		// 员工处理资产下发/领用、维修第一步等场景
		addStep(model.BusinessTypeAssetReceive, 2)
		addStep(model.BusinessTypeRepair, 1)
		addStep(model.BusinessTypeGeneralAssign, 2)
	}

	genClause := "current_role = ?"
	genArgs := []interface{}{role}
	if len(specialTypes) > 0 {
		types := make([]string, 0, len(specialTypes))
		for t := range specialTypes {
			types = append(types, t)
		}
		slices.Sort(types)
		placeholders := make([]string, 0, len(types))
		for _, t := range types {
			placeholders = append(placeholders, "?")
			genArgs = append(genArgs, t)
		}
		genClause = fmt.Sprintf("(current_role = ? AND business_type NOT IN (%s))", strings.Join(placeholders, ","))
	}
	clauses = append([]string{genClause}, clauses...)
	args = append(genArgs, args...)

	return "(" + strings.Join(clauses, " OR ") + ")", args
}

func getUserDisplayName(user *model.User) string {
	if user == nil {
		return ""
	}
	if name := strings.TrimSpace(user.RealName); name != "" {
		return name
	}
	if name := strings.TrimSpace(user.Username); name != "" {
		return name
	}
	if user.ID > 0 {
		return fmt.Sprintf("%d", user.ID)
	}
	return ""
}

func getUserNameByID(userID int64) string {
	if userID <= 0 {
		return ""
	}
	var user model.User
	if err := model.DB.Select("id", "username", "real_name").First(&user, userID).Error; err != nil {
		return ""
	}
	return getUserDisplayName(&user)
}

func getRoleCandidateNames(role string) []string {
	role = strings.TrimSpace(role)
	if role == "" {
		return nil
	}
	usersByID := make(map[int64]string)
	if roleUsers, err := model.GetUsersByDepartmentRole(role); err == nil {
		for _, u := range roleUsers {
			if u.ID <= 0 {
				continue
			}
			if name := getUserDisplayName(&u); name != "" {
				usersByID[u.ID] = name
			}
		}
	}
	names := make([]string, 0, len(usersByID))
	for _, name := range usersByID {
		names = append(names, name)
	}
	if len(names) > 1 {
		slices.Sort(names)
	}
	return names
}

func isDepartmentEscalationRole(role string) bool {
	role = strings.TrimSpace(role)
	switch role {
	case model.RoleITEngineer, model.RoleAssetAdmin, model.RolePurchase, model.RoleFinance:
		return true
	default:
		return false
	}
}

func resolveInventoryWorkflowCandidateNames(workflow model.WorkflowInstance) []string {
	taskID := workflow.BusinessID
	if taskID == 0 {
		if v, ok := workflow.FormData["task_id"]; ok {
			taskID = toInt64Value(v)
		}
	}
	if taskID > 0 {
		if names, err := service.GetInventoryTaskCandidateNames(context.Background(), taskID); err == nil && len(names) > 0 {
			return names
		}
	}
	if name, ok := workflow.FormData["assignee_name"].(string); ok {
		if trimmed := strings.TrimSpace(name); trimmed != "" {
			return []string{trimmed}
		}
	}
	return nil
}

func pickAssetReceiveDepartmentID(pendingDeptID, responsibleDeptID *int64) int64 {
	if pendingDeptID != nil && *pendingDeptID > 0 {
		return *pendingDeptID
	}
	if responsibleDeptID != nil && *responsibleDeptID > 0 {
		return *responsibleDeptID
	}
	return 0
}

func collectPurchaseEntryDepartmentIDsFromFormData(formData map[string]interface{}) []int64 {
	if len(formData) == 0 {
		return nil
	}
	// 按照资产清单中出现的顺序收集部门，保持顺序
	deptOrder := make([]int64, 0)
	seenDept := make(map[int64]struct{})

	addDeptID := func(deptID int64) {
		if deptID <= 0 {
			return
		}
		if _, exists := seenDept[deptID]; exists {
			return
		}
		seenDept[deptID] = struct{}{}
		deptOrder = append(deptOrder, deptID)
	}

	if rawDeptIDs, ok := formData["department_ids"]; ok {
		switch ids := rawDeptIDs.(type) {
		case []int64:
			for _, id := range ids {
				addDeptID(id)
			}
		case []interface{}:
			for _, id := range ids {
				addDeptID(toInt64Value(id))
			}
		}
	}
	if itemDeptID := toInt64Value(formData["department_id"]); itemDeptID > 0 {
		addDeptID(itemDeptID)
	}
	// 最重要：按照 asset_list 的顺序添加部门
	if rawAssetList, ok := formData["asset_list"]; ok && rawAssetList != nil {
		assetList := make([]map[string]interface{}, 0)
		switch typed := rawAssetList.(type) {
		case []interface{}:
			for _, raw := range typed {
				item, ok := raw.(map[string]interface{})
				if ok {
					assetList = append(assetList, item)
				}
			}
		default:
			if bytes, err := json.Marshal(rawAssetList); err == nil {
				_ = json.Unmarshal(bytes, &assetList)
			}
		}
		for _, item := range assetList {
			addDeptID(toInt64Value(item["department_id"]))
		}
	}
	return deptOrder
}

func resolveWorkflowITEngineerDepartmentIDForWorkflow(workflow *model.WorkflowInstance) int64 {
	if workflow == nil {
		return 0
	}
	deptID := int64(0)
	switch workflow.BusinessType {
	case model.BusinessTypeWarrantyExpiring:
		if v, ok := workflow.FormData["responsible_department_id"]; ok {
			deptID = toInt64Value(v)
		}
		if deptID == 0 && workflow.BusinessID > 0 {
			var asset model.ITAsset
			if err := model.DB.Select("responsible_department_id").First(&asset, workflow.BusinessID).Error; err == nil {
				if asset.ResponsibleDepartmentID != nil {
					deptID = *asset.ResponsibleDepartmentID
				}
			}
		}
	case model.BusinessTypeNewPurchase, model.BusinessTypeRepair, model.BusinessTypeReturn, model.BusinessTypeScrap:
		if v, ok := workflow.FormData["pending_department_id"]; ok {
			deptID = toInt64Value(v)
		}
		if deptID == 0 {
			if v, ok := workflow.FormData["responsible_department_id"]; ok {
				deptID = toInt64Value(v)
			}
		}
		if deptID == 0 {
			if v, ok := workflow.FormData["department_id"]; ok {
				deptID = toInt64Value(v)
			}
		}
		if deptID == 0 {
			assetID := workflow.BusinessID
			if assetID == 0 {
				if v, ok := workflow.FormData["asset_id"]; ok {
					assetID = toInt64Value(v)
				}
			}
			if assetID > 0 {
				var asset model.ITAsset
				if err := model.DB.Select("status", "responsible_department_id", "pending_department_id", "responsible_user_id", "pending_user_id").First(&asset, assetID).Error; err == nil {
					deptID = inventoryTaskDepartmentID(&asset)
				}
			}
		}
		if deptID == 0 {
			if id, err := model.GetUserDepartmentID(workflow.InitiatorID); err == nil && id > 0 {
				deptID = id
			}
		}
	case model.BusinessTypeAssetReceive:
		assetID := workflow.BusinessID
		if assetID == 0 {
			if v, ok := workflow.FormData["asset_id"]; ok {
				assetID = toInt64Value(v)
			}
		}
		if assetID > 0 {
			var asset model.ITAsset
			if err := model.DB.Select("responsible_department_id", "pending_department_id", "responsible_user_id", "pending_user_id").First(&asset, assetID).Error; err == nil {
				// 资产领用流程优先按当前待领用人的部门判定，避免旧责任部门导致部门 IT 被误拦截。
				deptID = pickAssetReceiveDepartmentID(asset.PendingDepartmentID, asset.ResponsibleDepartmentID)
				if deptID == 0 && asset.PendingUserID != nil && *asset.PendingUserID > 0 {
					if pendingUserDeptID, err := model.GetUserDepartmentID(*asset.PendingUserID); err == nil && pendingUserDeptID > 0 {
						deptID = pendingUserDeptID
					}
				}
				if deptID == 0 && asset.ResponsibleUserID != nil && *asset.ResponsibleUserID > 0 {
					if responsibleUserDeptID, err := model.GetUserDepartmentID(*asset.ResponsibleUserID); err == nil && responsibleUserDeptID > 0 {
						deptID = responsibleUserDeptID
					}
				}
			}
		}
		if deptID == 0 && workflow.BusinessType == model.BusinessTypeAssetReceive {
			if v, ok := workflow.FormData["pending_department"]; ok {
				deptID = toInt64Value(v)
			}
		}
		if deptID == 0 {
			if v, ok := workflow.FormData["pending_department_id"]; ok {
				deptID = toInt64Value(v)
			}
		}
		if deptID == 0 {
			if v, ok := workflow.FormData["pending_user_id"]; ok {
				pendingUserID := toInt64Value(v)
				if pendingUserID > 0 {
					if pendingUserDeptID, err := model.GetUserDepartmentID(pendingUserID); err == nil && pendingUserDeptID > 0 {
						deptID = pendingUserDeptID
					}
				}
			}
		}
	case model.BusinessTypeInventory:
		taskID := workflow.BusinessID
		if taskID == 0 {
			if v, ok := workflow.FormData["task_id"]; ok {
				taskID = toInt64Value(v)
			}
		}
		if taskID > 0 {
			var task model.InventoryTask
			if err := model.DB.Select("asset_id").First(&task, taskID).Error; err == nil && task.AssetID > 0 {
				var asset model.ITAsset
				if err := model.DB.Select("status", "responsible_department_id", "pending_department_id", "responsible_user_id", "pending_user_id").First(&asset, task.AssetID).Error; err == nil {
					deptID = inventoryTaskDepartmentID(&asset)
				}
			}
		}
	case model.BusinessTypeGeneralApply, model.BusinessTypeGeneralReturn, model.BusinessTypeGeneralAssign:
		if v, ok := workflow.FormData["department_id"]; ok {
			deptID = toInt64Value(v)
		}
	}
	if deptID == 0 {
		if id, err := model.GetUserDepartmentID(workflow.InitiatorID); err == nil && id > 0 {
			deptID = id
		}
	}
	return deptID
}

func getDepartmentITEngineerCandidateNamesByWorkflow(workflow *model.WorkflowInstance) []string {
	if workflow == nil {
		return nil
	}
	if model.IsPurchaseEntryBusinessType(workflow.BusinessType) {
		deptID := toInt64Value(workflow.FormData["department_id"])
		if deptID <= 0 {
			return nil
		}
		userIDs, _, err := model.ResolveDepartmentRoleUserIDs(deptID, model.RoleITEngineer)
		if err != nil || len(userIDs) == 0 {
			return nil
		}
		var users []model.User
		if err := model.DB.Select("id", "username", "real_name").Where("id IN ?", userIDs).Find(&users).Error; err != nil {
			return nil
		}
		names := make([]string, 0, len(users))
		for _, u := range users {
			if name := getUserDisplayName(&u); name != "" {
				names = append(names, name)
			}
		}
		if len(names) > 1 {
			slices.Sort(names)
		}
		return names
	}
	deptID := resolveWorkflowITEngineerDepartmentIDForWorkflow(workflow)
	if deptID <= 0 {
		return nil
	}
	userIDs, _, err := model.ResolveDepartmentITEngineerUserIDs(deptID)
	if err != nil {
		return nil
	}
	if len(userIDs) == 0 {
		if roleUserIDs, _, roleErr := model.ResolveDepartmentRoleUserIDs(deptID, model.RoleITEngineer); roleErr == nil && len(roleUserIDs) > 0 {
			userIDs = roleUserIDs
		}
	}
	if len(userIDs) == 0 {
		return nil
	}
	var users []model.User
	if err := model.DB.Select("id", "username", "real_name").Where("id IN ?", userIDs).Find(&users).Error; err != nil {
		return nil
	}
	usersByID := make(map[int64]string)
	for _, u := range users {
		if u.ID <= 0 {
			continue
		}
		if name := getUserDisplayName(&u); name != "" {
			usersByID[u.ID] = name
		}
	}
	names := make([]string, 0, len(usersByID))
	for _, name := range usersByID {
		names = append(names, name)
	}
	if len(names) > 1 {
		slices.Sort(names)
	}
	return names
}

func getDepartmentRoleCandidateNamesByWorkflow(workflow *model.WorkflowInstance, role string) []string {
	if workflow == nil {
		return nil
	}
	role = strings.TrimSpace(role)
	if role == "" {
		return nil
	}
	userIDs := resolveWorkflowDepartmentRoleUserIDs(workflow, role)
	if len(userIDs) == 0 {
		return nil
	}
	var users []model.User
	if err := model.DB.Select("id", "username", "real_name").Where("id IN ?", userIDs).Find(&users).Error; err != nil {
		return nil
	}
	names := make([]string, 0, len(users))
	for _, u := range users {
		if name := getUserDisplayName(&u); name != "" {
			names = append(names, name)
		}
	}
	if len(names) > 1 {
		slices.Sort(names)
	}
	return names
}

func getWorkflowStepCandidateNames(workflow *model.WorkflowInstance, stepNo int, role string) []string {
	if workflow == nil {
		return nil
	}
	role = strings.TrimSpace(role)
	if role == "" {
		return nil
	}
	if delegatedTo := resolveWorkflowStepDelegatedToUserID(workflow, stepNo, role); delegatedTo > 0 {
		if name := getUserNameByID(delegatedTo); name != "" {
			return []string{name}
		}
		return []string{strconv.FormatInt(delegatedTo, 10)}
	}
	// 采购入库步骤4（采购报销单）由发起人处理
	if model.IsPurchaseEntryBusinessType(workflow.BusinessType) && stepNo == 4 && role == model.RolePurchase {
		if workflow.InitiatorID > 0 {
			if name := getUserNameByID(workflow.InitiatorID); name != "" {
				return []string{name}
			}
			return []string{strconv.FormatInt(workflow.InitiatorID, 10)}
		}
		return nil
	}
	if role == model.RoleEmployee {
		switch workflow.BusinessType {
		case model.BusinessTypeTransfer:
			if stepNo == 2 || (stepNo == 1 && workflow.TotalSteps <= 1) {
				targetID := resolveWorkflowTargetUserID(workflow.FormData)
				if name := getUserNameByID(targetID); name != "" {
					return []string{name}
				}
			}
		case model.BusinessTypeGeneralAssign:
			if stepNo == 2 {
				targetID := toInt64Value(workflow.FormData["target_user_id"])
				if name := getUserNameByID(targetID); name != "" {
					return []string{name}
				}
			}
		case model.BusinessTypeAssetReceive:
			if stepNo == 2 {
				pendingID := toInt64Value(workflow.FormData["pending_user_id"])
				if pendingID == 0 && workflow.BusinessID > 0 {
					var asset model.ITAsset
					if err := model.DB.Select("pending_user_id").First(&asset, workflow.BusinessID).Error; err == nil {
						if asset.PendingUserID != nil {
							pendingID = *asset.PendingUserID
						}
					}
				}
				if name := getUserNameByID(pendingID); name != "" {
					return []string{name}
				}
			}
		}
		if stepNo == 1 {
			if name := getUserDisplayName(workflow.Initiator); name != "" {
				return []string{name}
			}
		}
		if name := getUserDisplayName(workflow.Initiator); name != "" {
			return []string{name}
		}
		return nil
	}
	if role == model.RoleITEngineer {
		if names := getDepartmentITEngineerCandidateNamesByWorkflow(workflow); len(names) > 0 {
			return names
		}
		// fall through to department role / generic role fallback
	}
	if workflow.BusinessType == model.BusinessTypeAssetReceive && stepNo >= 3 {
		if reviewerID := resolveAssetReceiveCorrectionReviewerUserID(workflow); reviewerID > 0 {
			if name := getUserNameByID(reviewerID); name != "" {
				return []string{name}
			}
			return []string{strconv.FormatInt(reviewerID, 10)}
		}
	}
	if role == model.RoleAssetAdmin || role == model.RoleITEngineer {
		if workflow.BusinessType == model.BusinessTypeInventory {
			if names := resolveInventoryWorkflowCandidateNames(*workflow); len(names) > 0 {
				return names
			}
		}
	}
	if isDepartmentEscalationRole(role) {
		if names := getDepartmentRoleCandidateNamesByWorkflow(workflow, role); len(names) > 0 {
			return names
		}
	}
	return getRoleCandidateNames(role)
}

func resolveWorkflowNextHandlerName(workflow *model.WorkflowInstance) string {
	if workflow == nil || workflow.Status != model.WorkflowStatusPending {
		return "-"
	}
	role := strings.TrimSpace(workflow.GetCurrentStepRole())
	if role == "" {
		role = strings.TrimSpace(workflow.CurrentRole)
	}
	if role == "" {
		return "-"
	}
	candidates := getWorkflowStepCandidateNames(workflow, workflow.CurrentStep, role)
	if len(candidates) == 0 {
		return "-"
	}
	return strings.Join(candidates, " / ")
}

func canDelegateWorkflowForUser(workflow *model.WorkflowInstance, userID int64, roles []string) bool {
	if workflow == nil || workflow.Status != model.WorkflowStatusPending || userID <= 0 {
		return false
	}
	expectedRole := strings.TrimSpace(workflow.GetCurrentStepRole())
	if expectedRole == "" {
		expectedRole = strings.TrimSpace(workflow.CurrentRole)
	}
	if expectedRole == "" {
		return false
	}
	if containsRole(roles, model.RoleAdmin) || containsRole(roles, model.RoleAssetAdmin) || containsRole(roles, model.RoleITEngineer) {
		return true
	}
	return containsUserID(resolveWorkflowPendingUserIDsForRole(workflow, expectedRole), userID)
}

func getWorkflowITEngineerScopedDepartmentIDs(c *gin.Context) ([]int64, bool) {
	roles := middleware.GetCurrentRoles(c)
	for _, r := range roles {
		if r == model.RoleAdmin {
			return nil, false
		}
	}
	if role := middleware.GetCurrentRole(c); role == model.RoleAdmin {
		return nil, false
	}
	userID := middleware.GetCurrentUserID(c)
	if userID <= 0 {
		return nil, false
	}
	scopedSet := map[int64]struct{}{}
	roleScoped, roleErr := model.GetUserRoleScopedDepartmentIDs(userID, []string{model.RoleAssetAdmin, model.RoleITEngineer, model.RolePurchase, model.RoleFinance})
	if roleErr == nil {
		for _, id := range roleScoped {
			if id > 0 {
				scopedSet[id] = struct{}{}
			}
		}
	}
	handled, _, err := model.ResolveDepartmentITEngineerScopeForUser(userID)
	if err == nil {
		for _, id := range handled {
			if id > 0 {
				scopedSet[id] = struct{}{}
			}
		}
	}
	if len(scopedSet) == 0 {
		return nil, false
	}
	seen := map[int64]struct{}{}
	scopedDeptIDs := make([]int64, 0, len(scopedSet))
	for id := range scopedSet {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		scopedDeptIDs = append(scopedDeptIDs, id)
	}
	if len(scopedDeptIDs) == 0 {
		return nil, false
	}
	return scopedDeptIDs, true
}

func canHandleWorkflowStep(workflow *model.WorkflowInstance, role string) bool {
	if workflow == nil {
		return false
	}
	expectedRole := strings.TrimSpace(workflow.CurrentRole)
	if expectedRole == "" {
		expectedRole = strings.TrimSpace(workflow.GetCurrentStepRole())
	}
	// 纠正 current_role，避免缺失导致记录错误角色
	if strings.TrimSpace(workflow.CurrentRole) == "" {
		workflow.CurrentRole = expectedRole
	}
	// 归还流程允许资产管理员与 IT 工程师共同处理
	if workflow.BusinessType == model.BusinessTypeReturn && workflow.CurrentStep == 2 {
		if model.DB == nil {
			return role == model.RoleAssetAdmin || role == model.RoleITEngineer || role == model.RoleAdmin
		}
		if isReturnApproveRole(role) {
			return true
		}
	}
	// 维修/扩容流程允许资产管理员与 IT 工程师共同处理
	if workflow.BusinessType == model.BusinessTypeRepair && workflow.CurrentStep == 2 {
		return role == model.RoleAssetAdmin || role == model.RoleITEngineer || role == model.RoleAdmin
	}
	// 盘点流程允许资产管理员/IT工程师处理
	if workflow.BusinessType == model.BusinessTypeInventory &&
		workflow.CurrentStep == 1 &&
		(role == model.RoleAssetAdmin || role == model.RoleITEngineer || role == model.RoleAdmin) {
		return true
	}
	// 资产领用修正审核允许资产管理员/IT工程师协同处理，兼容历史 current_role=asset_admin 数据
	if workflow.BusinessType == model.BusinessTypeAssetReceive &&
		workflow.CurrentStep >= 3 &&
		(role == model.RoleAssetAdmin || role == model.RoleITEngineer || role == model.RoleAdmin) {
		return true
	}
	return role == expectedRole
}

// WorkflowHandler 工作流处理器
type WorkflowHandler struct{}

// NewWorkflowHandler 创建工作流处理器
func NewWorkflowHandler() *WorkflowHandler {
	return &WorkflowHandler{}
}

// PendingListPage 待办列表页面
func (h *WorkflowHandler) PendingListPage(c *gin.Context) {
	userID, _ := c.Get("user_id")
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)
	rolesVal, _ := c.Get("roles")
	var roles []string
	if rlist, ok := rolesVal.([]string); ok && len(rlist) > 0 {
		roles = rlist
	} else if role != "" {
		roles = []string{role}
	}
	rolesStr := strings.Join(roles, ",")
	hasEmployee := false
	canHandleReturn := false
	canHandleRepair := false
	for _, r := range roles {
		if r == model.RoleEmployee {
			hasEmployee = true
		}
		if r == model.RoleAdmin || r == model.RoleAssetAdmin || r == model.RoleITEngineer {
			canHandleReturn = true
			canHandleRepair = true
		}
	}

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	title := util.TitleWithSystemName("我的待办")
	pageTitle := "我的待办"
	if role == model.RoleAdmin {
		title = util.TitleWithSystemName("系统待办")
		pageTitle = "系统待办"
	}

	c.HTML(http.StatusOK, "pending_list.html", gin.H{
		"title":             title,
		"page_title":        pageTitle,
		"user":              user,
		"role":              role,
		"roles":             roles,
		"roles_str":         rolesStr,
		"has_employee_role": hasEmployee,
		"can_handle_return": canHandleReturn,
		"can_handle_repair": canHandleRepair,
	})
}

func (h *WorkflowHandler) GenericWorkflowPage(c *gin.Context) {
	id := strings.TrimSpace(c.Param("id"))
	if id == "" {
		c.HTML(http.StatusBadRequest, "error.html", gin.H{
			"title":   "流程不存在",
			"message": "流程ID不能为空",
		})
		return
	}

	userID, _ := c.Get("user_id")
	role, _ := c.Get("role")
	rolesVal, _ := c.Get("roles")
	var roles []string
	if rlist, ok := rolesVal.([]string); ok && len(rlist) > 0 {
		roles = rlist
	} else if rstr, ok := role.(string); ok && rstr != "" {
		roles = []string{rstr}
	}
	rolesStr := strings.Join(roles, ",")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	var workflow model.WorkflowInstance
	if err := model.DB.Preload("Initiator").
		Preload("Steps", func(db *gorm.DB) *gorm.DB {
			return db.Order("step_no ASC").Order("handled_at ASC").Order("created_at ASC").Order("id ASC")
		}).
		Preload("Steps.Handler").
		Where("id = ?", id).
		First(&workflow).Error; err != nil {
		c.HTML(http.StatusNotFound, "error.html", gin.H{
			"title":   "流程不存在",
			"message": "未找到指定的工作流",
		})
		return
	}
	ensureWorkflowFormDataLoaded(&workflow)
	if forbidWorkflowPageIfNoAccess(c, &workflow) {
		return
	}

	roleLabels := model.SpecialRoleLabels()
	roleLabels[model.RoleEmployee] = "员工"
	roleLabels["scoped_it_engineer"] = "二级部门IT工程师"
	currentRole := strings.TrimSpace(workflow.GetCurrentStepRole())
	currentRoleName := roleLabels[currentRole]
	if currentRoleName == "" {
		currentRoleName = currentRole
	}
	currentStepName := strings.TrimSpace(workflow.GetCurrentStepName())
	if currentStepName == "" {
		currentStepName = fmt.Sprintf("步骤%d", workflow.CurrentStep)
	}

	c.HTML(http.StatusOK, "workflow_generic.html", gin.H{
		"title":             util.TitleWithSystemName("流程处理"),
		"page_title":        "流程处理",
		"user":              user,
		"role":              role,
		"roles":             roles,
		"roles_str":         rolesStr,
		"workflow":          &workflow,
		"business_name":     workflow.GetBusinessName(),
		"current_step_name": currentStepName,
		"current_role_name": currentRoleName,
		"current_role":      currentRole,
		"role_labels":       roleLabels,
		"can_handle":        workflow.Status == model.WorkflowStatusPending,
	})
}

// PurchaseEntryPage 采购入库申请页面（步骤1）
func (h *WorkflowHandler) PurchaseEntryPage(c *gin.Context) {
	h.renderPurchaseEntryForm(c, nil)
}

// renderPurchaseEntryForm 渲染采购入库申请表单。
// editWorkflow 非空时表示"撤回后重新编辑"模式：表单回填原单数据，提交走 HandleStep 继续原流程。
func (h *WorkflowHandler) renderPurchaseEntryForm(c *gin.Context, editWorkflow *model.WorkflowInstance) {
	userID, _ := c.Get("user_id")
	role, _ := c.Get("role")
	rolesVal, _ := c.Get("roles")
	var roles []string
	if rlist, ok := rolesVal.([]string); ok && len(rlist) > 0 {
		roles = rlist
	} else if rstr, ok := role.(string); ok && rstr != "" {
		roles = []string{rstr}
	}
	rolesStr := strings.Join(roles, ",")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	var departments []model.Department
	model.DB.Find(&departments)
	storageLocations, err := model.LoadPersonnelStorageLocations()
	if err != nil {
		storageLocations = []model.PersonnelStorageLocation{}
	}

	data := gin.H{
		"title":             util.TitleWithSystemName("采购入库申请"),
		"page_title":        "采购入库申请",
		"user":              user,
		"role":              role,
		"roles":             roles,
		"roles_str":         rolesStr,
		"departments":       departments,
		"storage_locations": storageLocations,
		"categories":        model.AssetCategoryOptions(),
	}
	if editWorkflow != nil {
		editPayload, marshalErr := json.Marshal(gin.H{
			"id":         editWorkflow.ID,
			"display_no": editWorkflow.DisplayNo(),
			"form_data":  editWorkflow.FormData,
		})
		if marshalErr == nil {
			data["edit_workflow_id"] = editWorkflow.ID
			data["edit_workflow_no"] = editWorkflow.DisplayNo()
			data["edit_workflow_json"] = template.JS(editPayload)
		}
	}
	c.HTML(http.StatusOK, "purchase_entry.html", data)
}

// PurchaseEntryDetailPage 采购入库流程详情页（根据当前步骤重定向到对应处理页）
func (h *WorkflowHandler) PurchaseEntryDetailPage(c *gin.Context) {
	id := c.Param("id")
	var workflow model.WorkflowInstance
	if err := model.DB.Where("id = ?", id).First(&workflow).Error; err != nil {
		c.HTML(http.StatusNotFound, "error.html", gin.H{
			"title":   "流程不存在",
			"message": "未找到指定的工作流",
		})
		return
	}
	if forbidWorkflowPageIfNoAccess(c, &workflow) {
		return
	}

	if workflow.Status == model.WorkflowStatusCompleted {
		c.Redirect(http.StatusFound, "/workflow/pending")
		return
	}

	switch workflow.BusinessType {
	case model.BusinessTypePurchaseEntry, model.BusinessTypePurchaseEntryLowValue:
		switch workflow.CurrentStep {
		case 1:
			// 撤回后回退到第1步：发起人可在此重新编辑并提交，避免重新建单
			if middleware.GetCurrentUserID(c) == workflow.InitiatorID {
				h.renderPurchaseEntryForm(c, &workflow)
			} else {
				c.Redirect(http.StatusFound, "/workflow/"+id+"/view")
			}
			return
		case 2:
			c.Redirect(http.StatusFound, "/workflow/"+id+"/asset-receive")
		case 3:
			c.Redirect(http.StatusFound, "/workflow/"+id+"/it-assign")
		case 4:
			c.Redirect(http.StatusFound, "/workflow/"+id+"/purchase-reimbursement")
		case 5:
			c.Redirect(http.StatusFound, "/workflow/"+id+"/finance-card")
		default:
			c.Redirect(http.StatusFound, "/workflow/pending")
		}
	case model.BusinessTypePurchaseEntryGeneral:
		switch workflow.CurrentStep {
		case 2:
			c.Redirect(http.StatusFound, "/workflow/"+id+"/general-receive")
		case 3:
			c.Redirect(http.StatusFound, "/workflow/"+id+"/general-it-confirm")
		case 4:
			c.Redirect(http.StatusFound, "/workflow/"+id+"/general-reimbursement")
		default:
			c.Redirect(http.StatusFound, "/workflow/pending")
		}
	default:
		c.Redirect(http.StatusFound, "/workflow/pending")
	}
}

var purchaseEntryTemplateHeaders = []string{"类别", "名称", "数量", "单价", "采购申请单号", "保修年限", "部门", "采购地点", "资产类型", "品牌", "型号", "备注"}

var purchaseEntryTemplateSampleRows = [][]interface{}{
	{"笔记本", "ThinkPad X13", 2, 6899.00, "PR-2026-001", 3, "研发部", "上海仓库", "固定资产", "Lenovo", "ThinkPad X13 Gen 4", "研发部门办公电脑"},
	{"显示器", "Dell U2723QE", 2, 3299.00, "PR-2026-001", 3, "市场部", "北京仓库", "固定资产", "Dell", "U2723QE", "配套显示设备"},
}

type purchaseEntryImportAsset struct {
	DepartmentID      int64   `json:"department_id"`
	DepartmentName    string  `json:"department_name,omitempty"`
	Location          string  `json:"location"`
	Category          string  `json:"category"`
	Name              string  `json:"name"`
	Quantity          int     `json:"quantity"`
	Price             float64 `json:"price"`
	PurchaseRequestNo string  `json:"purchase_request_no"`
	WarrantyYears     int     `json:"warranty_years"`
	AssetType         string  `json:"asset_type"`
	IsFixedAsset      bool    `json:"is_fixed_asset"`
	Brand             string  `json:"brand"`
	Model             string  `json:"model"`
	Remark            string  `json:"remark"`
}

// ExportPurchaseEntryTemplate 导出采购入库导入模板
func (h *WorkflowHandler) ExportPurchaseEntryTemplate(c *gin.Context) {
	buf := bytes.NewBuffer(nil)
	f := excelize.NewFile()
	sheet := "采购入库导入模板"
	optionsSheet := "下拉选项"
	idx, err := f.NewSheet(sheet)
	if err != nil {
		util.InternalError(c, "创建Excel工作表失败: "+err.Error())
		return
	}
	if _, operationErr := f.NewSheet(optionsSheet); operationErr != nil {
		util.InternalError(c, "创建下拉选项工作表失败: "+operationErr.Error())
		return
	}
	if exportErr := f.DeleteSheet("Sheet1"); exportErr != nil {
		util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
		return
	}
	f.SetActiveSheet(idx)

	headerStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	for i, header := range purchaseEntryTemplateHeaders {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		if exportErr := f.SetCellValue(sheet, cell, header); exportErr != nil {
			util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
			return
		}
		if exportErr := f.SetCellStyle(sheet, cell, cell, headerStyle); exportErr != nil {
			util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
			return
		}
		col, _ := excelize.ColumnNumberToName(i + 1)
		if exportErr := f.SetColWidth(sheet, col, col, 20); exportErr != nil {
			util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
			return
		}
	}
	for rowIdx, row := range purchaseEntryTemplateSampleRows {
		for colIdx, value := range row {
			cell, _ := excelize.CoordinatesToCellName(colIdx+1, rowIdx+2)
			if exportErr := f.SetCellValue(sheet, cell, value); exportErr != nil {
				util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
				return
			}
		}
	}

	categoryLabels := make([]string, 0)
	categorySeen := make(map[string]struct{})
	for _, cat := range model.AssetCategoryOptions() {
		label := strings.TrimSpace(cat.Label)
		if label == "" {
			label = strings.TrimSpace(cat.Value)
		}
		if label == "" {
			continue
		}
		if _, exists := categorySeen[label]; exists {
			continue
		}
		categorySeen[label] = struct{}{}
		categoryLabels = append(categoryLabels, label)
	}

	var departments []model.Department
	if operationErr := model.DB.Select("id", "name", "parent_id").Order("id ASC").Find(&departments).Error; operationErr != nil {
		util.InternalError(c, "读取部门失败: "+operationErr.Error())
		return
	}
	departmentPaths := model.AssignDepartmentFullPaths(departments)
	departmentLabels := make([]string, 0, len(departments))
	departmentSeen := make(map[string]struct{})
	for _, dept := range departments {
		if dept.ID <= 0 {
			continue
		}
		label := strings.TrimSpace(departmentPaths[dept.ID])
		if label == "" {
			label = strings.TrimSpace(dept.Name)
		}
		if label == "" {
			continue
		}
		if _, exists := departmentSeen[label]; exists {
			continue
		}
		departmentSeen[label] = struct{}{}
		departmentLabels = append(departmentLabels, label)
	}
	slices.Sort(departmentLabels)
	storageLocations, err := model.LoadPersonnelStorageLocations()
	if err != nil {
		util.InternalError(c, "读取采购地点失败: "+err.Error())
		return
	}
	locationLabels := make([]string, 0, len(storageLocations))
	locationSeen := make(map[string]struct{})
	for _, location := range storageLocations {
		label := strings.TrimSpace(location.Name)
		if label == "" {
			continue
		}
		key := strings.ToLower(label)
		if _, exists := locationSeen[key]; exists {
			continue
		}
		locationSeen[key] = struct{}{}
		locationLabels = append(locationLabels, label)
	}
	slices.Sort(locationLabels)

	for i, label := range categoryLabels {
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		if exportErr := f.SetCellValue(optionsSheet, cell, label); exportErr != nil {
			util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
			return
		}
	}
	for i, label := range departmentLabels {
		cell, _ := excelize.CoordinatesToCellName(2, i+1)
		if exportErr := f.SetCellValue(optionsSheet, cell, label); exportErr != nil {
			util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
			return
		}
	}
	for i, label := range locationLabels {
		cell, _ := excelize.CoordinatesToCellName(3, i+1)
		if exportErr := f.SetCellValue(optionsSheet, cell, label); exportErr != nil {
			util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
			return
		}
	}

	if len(categoryLabels) > 0 {
		dvCategory := excelize.NewDataValidation(true)
		dvCategory.Sqref = "A2:A1000"
		dvCategory.SetSqrefDropList(fmt.Sprintf("'%s'!$A$1:$A$%d", optionsSheet, len(categoryLabels)))
		dvCategory.SetInput("类别", "请选择预设类别")
		if err := f.AddDataValidation(sheet, dvCategory); err != nil {
			util.InternalError(c, "设置类别下拉失败: "+err.Error())
			return
		}
	}

	if len(departmentLabels) > 0 {
		dvDepartment := excelize.NewDataValidation(true)
		dvDepartment.Sqref = "G2:G1000"
		dvDepartment.SetSqrefDropList(fmt.Sprintf("'%s'!$B$1:$B$%d", optionsSheet, len(departmentLabels)))
		dvDepartment.SetInput("部门", "请选择预设部门")
		if err := f.AddDataValidation(sheet, dvDepartment); err != nil {
			util.InternalError(c, "设置部门下拉失败: "+err.Error())
			return
		}
	}
	if len(locationLabels) > 0 {
		dvLocation := excelize.NewDataValidation(true)
		dvLocation.Sqref = "H2:H1000"
		dvLocation.SetSqrefDropList(fmt.Sprintf("'%s'!$C$1:$C$%d", optionsSheet, len(locationLabels)))
		dvLocation.SetInput("采购地点", "请选择预设采购地点")
		if err := f.AddDataValidation(sheet, dvLocation); err != nil {
			util.InternalError(c, "设置采购地点下拉失败: "+err.Error())
			return
		}
	}

	if err := f.SetSheetVisible(optionsSheet, false); err != nil {
		util.InternalError(c, "隐藏下拉选项工作表失败: "+err.Error())
		return
	}

	if err := f.Write(buf); err != nil {
		util.InternalError(c, "生成模板失败: "+err.Error())
		return
	}

	fileName := url.QueryEscape("采购入库导入模板.xlsx")
	c.Header("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename*=UTF-8''%s", fileName))
	c.Writer.WriteHeader(http.StatusOK)
	_, _ = c.Writer.Write(buf.Bytes())
}

// ImportPurchaseEntryPreview 导入采购入库Excel并返回预览数据
func (h *WorkflowHandler) ImportPurchaseEntryPreview(c *gin.Context) {
	formFile, err := c.FormFile("file")
	if err != nil {
		util.BadRequest(c, "请上传Excel文件")
		return
	}
	// 校验上传文件大小（不超过10MB）
	const maxImportSize = 10 << 20 // 10MB
	if formFile.Size > maxImportSize {
		util.BadRequest(c, "文件大小不能超过10MB")
		return
	}
	if ext := strings.ToLower(filepath.Ext(formFile.Filename)); ext != ".xlsx" {
		util.BadRequest(c, "仅支持.xlsx文件")
		return
	}

	opened, err := formFile.Open()
	if err != nil {
		util.BadRequest(c, "无法读取上传文件")
		return
	}
	defer opened.Close()

	f, err := excelize.OpenReader(opened)
	if err != nil {
		util.BadRequest(c, "Excel解析失败: "+err.Error())
		return
	}

	sheetName := f.GetSheetName(0)
	if strings.TrimSpace(sheetName) == "" {
		util.BadRequest(c, "Excel中没有可用工作表")
		return
	}

	rows, err := f.GetRows(sheetName)
	if err != nil {
		util.BadRequest(c, "读取Excel内容失败")
		return
	}
	if len(rows) < 2 {
		util.BadRequest(c, "Excel中没有可用数据")
		return
	}

	header := make([]string, len(purchaseEntryTemplateHeaders))
	headerAliases := map[int][]string{
		1: {"设备型号"},
	}
	for idx := range purchaseEntryTemplateHeaders {
		if len(rows[0]) > idx {
			header[idx] = strings.TrimSpace(rows[0][idx])
		}
		expected := purchaseEntryTemplateHeaders[idx]
		if header[idx] == expected {
			continue
		}
		matchedAlias := false
		for _, alias := range headerAliases[idx] {
			if header[idx] == alias {
				matchedAlias = true
				break
			}
		}
		if !matchedAlias {
			util.BadRequest(c, "表头格式不正确，请先下载最新模板")
			return
		}
	}

	categoryMap := map[string]string{}
	for _, cat := range model.AssetCategoryOptions() {
		if strings.TrimSpace(cat.Value) != "" {
			categoryMap[strings.ToLower(strings.TrimSpace(cat.Value))] = cat.Value
		}
		if strings.TrimSpace(cat.Label) != "" {
			categoryMap[strings.ToLower(strings.TrimSpace(cat.Label))] = cat.Value
		}
	}

	var departments []model.Department
	if operationErr := model.DB.Select("id", "name", "parent_id").Find(&departments).Error; operationErr != nil {
		util.InternalError(c, "读取部门失败: "+operationErr.Error())
		return
	}
	pathMap := model.AssignDepartmentFullPaths(departments)
	departmentKeyMap := make(map[string]int64)
	departmentNameByID := make(map[int64]string)
	for _, dept := range departments {
		if dept.ID <= 0 {
			continue
		}
		name := strings.TrimSpace(dept.Name)
		fullPath := strings.TrimSpace(pathMap[dept.ID])
		departmentNameByID[dept.ID] = name
		if fullPath != "" {
			departmentNameByID[dept.ID] = fullPath
		}
		if name != "" {
			departmentKeyMap[strings.ToLower(name)] = dept.ID
		}
		if fullPath != "" {
			departmentKeyMap[strings.ToLower(fullPath)] = dept.ID
		}
		departmentKeyMap[strconv.FormatInt(dept.ID, 10)] = dept.ID
	}
	storageLocations, err := model.LoadPersonnelStorageLocations()
	if err != nil {
		util.InternalError(c, "读取采购地点失败: "+err.Error())
		return
	}
	locationKeyMap := make(map[string]string, len(storageLocations))
	for _, location := range storageLocations {
		name := strings.TrimSpace(location.Name)
		if name == "" {
			continue
		}
		locationKeyMap[strings.ToLower(name)] = name
	}

	assets := make([]purchaseEntryImportAsset, 0)
	for idx, row := range rows[1:] {
		rowNo := idx + 2
		if len(row) == 0 {
			continue
		}

		getCell := func(col int) string {
			if col < len(row) {
				return strings.TrimSpace(row[col])
			}
			return ""
		}

		rawCategory := getCell(0)
		name := getCell(1)
		quantityText := getCell(2)
		priceText := getCell(3)
		purchaseRequestNo := getCell(4)
		warrantyYearsText := getCell(5)
		rawDepartment := getCell(6)
		rawLocation := getCell(7)
		assetType := getCell(8)
		brand := getCell(9)
		model := getCell(10)
		remark := getCell(11)

		if rawDepartment == "" && rawLocation == "" && rawCategory == "" && name == "" && quantityText == "" && priceText == "" && purchaseRequestNo == "" && warrantyYearsText == "" && assetType == "" && brand == "" && model == "" && remark == "" {
			continue
		}
		if strings.TrimSpace(rawDepartment) == "" {
			util.BadRequest(c, fmt.Sprintf("第%d行部门不能为空", rowNo))
			return
		}
		deptID, ok := departmentKeyMap[strings.ToLower(strings.TrimSpace(rawDepartment))]
		if !ok || deptID <= 0 {
			util.BadRequest(c, fmt.Sprintf("第%d行部门不存在: %s", rowNo, rawDepartment))
			return
		}
		if strings.TrimSpace(rawLocation) == "" {
			util.BadRequest(c, fmt.Sprintf("第%d行采购地点不能为空", rowNo))
			return
		}
		location, ok := locationKeyMap[strings.ToLower(strings.TrimSpace(rawLocation))]
		if !ok {
			util.BadRequest(c, fmt.Sprintf("第%d行采购地点不存在: %s", rowNo, rawLocation))
			return
		}

		category, ok := categoryMap[strings.ToLower(rawCategory)]
		if !ok || strings.TrimSpace(category) == "" {
			util.BadRequest(c, fmt.Sprintf("第%d行类别不受支持: %s", rowNo, rawCategory))
			return
		}
		if name == "" {
			util.BadRequest(c, fmt.Sprintf("第%d行名称不能为空", rowNo))
			return
		}

		quantity, err := strconv.Atoi(quantityText)
		if err != nil || quantity <= 0 {
			util.BadRequest(c, fmt.Sprintf("第%d行数量必须为正整数", rowNo))
			return
		}

		price, err := strconv.ParseFloat(priceText, 64)
		if err != nil || price < 0 {
			util.BadRequest(c, fmt.Sprintf("第%d行单价必须为非负数字", rowNo))
			return
		}
		warrantyYears, err := strconv.Atoi(warrantyYearsText)
		if err != nil || warrantyYears <= 0 {
			util.BadRequest(c, fmt.Sprintf("第%d行保修年限必须为正整数", rowNo))
			return
		}

		assets = append(assets, purchaseEntryImportAsset{
			DepartmentID:      deptID,
			DepartmentName:    departmentNameByID[deptID],
			Location:          location,
			Category:          category,
			Name:              name,
			Quantity:          quantity,
			Price:             price,
			PurchaseRequestNo: purchaseRequestNo,
			WarrantyYears:     warrantyYears,
			AssetType:         assetType,
			IsFixedAsset:      strings.ToLower(strings.TrimSpace(assetType)) != "通用资产",
			Brand:             brand,
			Model:             model,
			Remark:            remark,
		})

		if len(assets) > 500 {
			util.BadRequest(c, "单次最多导入500行资产")
			return
		}
	}

	if len(assets) == 0 {
		util.BadRequest(c, "Excel中没有可导入的资产数据")
		return
	}

	util.Success(c, gin.H{
		"asset_list": assets,
		"total_rows": len(assets),
	})
}

// AssetReceivePage 资产接收页面（步骤2）
func (h *WorkflowHandler) AssetReceivePage(c *gin.Context) {
	id := c.Param("id")
	userID, _ := c.Get("user_id")
	role, _ := c.Get("role")
	rolesVal, _ := c.Get("roles")
	var roles []string
	if rlist, ok := rolesVal.([]string); ok && len(rlist) > 0 {
		roles = rlist
	} else if role != nil {
		if rstr, ok := role.(string); ok && rstr != "" {
			roles = []string{rstr}
		}
	}
	rolesStr := strings.Join(roles, ",")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	var workflow model.WorkflowInstance
	if err := model.DB.Preload("Initiator").Where("id = ?", id).First(&workflow).Error; err != nil {
		c.HTML(http.StatusNotFound, "error.html", gin.H{
			"title":   "流程不存在",
			"message": "未找到指定的工作流",
		})
		return
	}
	if forbidWorkflowPageIfNoAccess(c, &workflow) {
		return
	}

	templateName := "asset_receive.html" // 采购入库的资产接收
	var asset *model.ITAsset
	if workflow.BusinessType == model.BusinessTypeAssetReceive {
		templateName = "asset_receive_confirm.html"
		assetID := workflow.BusinessID
		if assetID == 0 {
			assetID = toInt64Value(workflow.FormData["asset_id"])
		}
		if assetID > 0 {
			var a model.ITAsset
			if err := model.DB.Preload("PendingUser").Preload("PendingDepartment").Preload("ResponsibleUser").Preload("ResponsibleDepartment").First(&a, assetID).Error; err == nil {
				asset = &a
			}
		}
	}

	c.HTML(http.StatusOK, templateName, gin.H{
		"title":         util.TitleWithSystemName("资产接收"),
		"page_title":    "资产接收",
		"user":          user,
		"role":          role,
		"roles":         roles,
		"roles_str":     rolesStr,
		"workflow":      workflow,
		"business_type": workflow.BusinessType,
		"asset":         asset,
	})
}

// ITAssignPage IT分配页面（步骤3）
func (h *WorkflowHandler) ITAssignPage(c *gin.Context) {
	id := c.Param("id")
	userID, _ := c.Get("user_id")
	role, _ := c.Get("role")
	rolesVal, _ := c.Get("roles")
	var roles []string
	if rlist, ok := rolesVal.([]string); ok && len(rlist) > 0 {
		roles = rlist
	} else if rstr, ok := role.(string); ok && rstr != "" {
		roles = []string{rstr}
	}
	rolesStr := strings.Join(roles, ",")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	var workflow model.WorkflowInstance
	if err := model.DB.Preload("Initiator").Where("id = ?", id).First(&workflow).Error; err != nil {
		c.HTML(http.StatusNotFound, "error.html", gin.H{
			"title":   "流程不存在",
			"message": "未找到指定的工作流",
		})
		return
	}
	if forbidWorkflowPageIfNoAccess(c, &workflow) {
		return
	}

	// 获取员工列表
	var employees []model.User
	model.DB.Where("status = ?", model.UserStatusActive).Find(&employees)

	// 获取部门列表
	var departments []model.Department
	model.DB.Find(&departments)

	c.HTML(http.StatusOK, "it_assign.html", gin.H{
		"title":       util.TitleWithSystemName("IT分配"),
		"page_title":  "IT分配",
		"user":        user,
		"role":        role,
		"roles":       roles,
		"roles_str":   rolesStr,
		"workflow":    workflow,
		"employees":   employees,
		"departments": departments,
	})
}

// PurchaseReimbursementPage 采购报销单页面（步骤4）
func (h *WorkflowHandler) PurchaseReimbursementPage(c *gin.Context) {
	id := c.Param("id")
	userID, _ := c.Get("user_id")
	role, _ := c.Get("role")
	rolesVal, _ := c.Get("roles")
	var roles []string
	if rlist, ok := rolesVal.([]string); ok && len(rlist) > 0 {
		roles = rlist
	} else if rstr, ok := role.(string); ok && rstr != "" {
		roles = []string{rstr}
	}
	rolesStr := strings.Join(roles, ",")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	var workflow model.WorkflowInstance
	if err := model.DB.Preload("Initiator").Where("id = ?", id).First(&workflow).Error; err != nil {
		c.HTML(http.StatusNotFound, "error.html", gin.H{
			"title":   "流程不存在",
			"message": "未找到指定的工作流",
		})
		return
	}
	if forbidWorkflowPageIfNoAccess(c, &workflow) {
		return
	}

	c.HTML(http.StatusOK, "purchase_reimbursement.html", gin.H{
		"title":      util.TitleWithSystemName("采购报销单"),
		"page_title": "采购报销单",
		"user":       user,
		"role":       role,
		"roles":      roles,
		"roles_str":  rolesStr,
		"workflow":   workflow,
	})
}

// FinanceCardPage 财务建卡页面（步骤5）
func (h *WorkflowHandler) FinanceCardPage(c *gin.Context) {
	id := c.Param("id")
	userID, _ := c.Get("user_id")
	role, _ := c.Get("role")
	rolesVal, _ := c.Get("roles")
	var roles []string
	if rlist, ok := rolesVal.([]string); ok && len(rlist) > 0 {
		roles = rlist
	} else if rstr, ok := role.(string); ok && rstr != "" {
		roles = []string{rstr}
	}
	rolesStr := strings.Join(roles, ",")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	var workflow model.WorkflowInstance
	if err := model.DB.Preload("Initiator").Where("id = ?", id).First(&workflow).Error; err != nil {
		c.HTML(http.StatusNotFound, "error.html", gin.H{
			"title":   "流程不存在",
			"message": "未找到指定的工作流",
		})
		return
	}
	if forbidWorkflowPageIfNoAccess(c, &workflow) {
		return
	}

	c.HTML(http.StatusOK, "finance_card.html", gin.H{
		"title":      util.TitleWithSystemName("财务建卡"),
		"page_title": "财务建卡",
		"user":       user,
		"role":       role,
		"roles":      roles,
		"roles_str":  rolesStr,
		"workflow":   workflow,
	})
}

func (h *WorkflowHandler) ScrapPage(c *gin.Context) {
	id := c.Param("id")
	userID, _ := c.Get("user_id")
	role, _ := c.Get("role")
	rolesVal, _ := c.Get("roles")
	var roles []string
	if rlist, ok := rolesVal.([]string); ok && len(rlist) > 0 {
		roles = rlist
	} else if rstr, ok := role.(string); ok && rstr != "" {
		roles = []string{rstr}
	}
	rolesStr := strings.Join(roles, ",")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	var workflow model.WorkflowInstance
	if err := model.DB.Preload("Initiator").Where("id = ?", id).First(&workflow).Error; err != nil {
		c.HTML(http.StatusNotFound, "error.html", gin.H{
			"title":   "流程不存在",
			"message": "未找到指定的工作流",
		})
		return
	}

	assetID := workflow.BusinessID
	if assetID == 0 {
		if v, ok := workflow.FormData["asset_id"]; ok {
			if ids := toInt64Slice(v); len(ids) > 0 {
				assetID = ids[0]
			}
			if assetID == 0 {
				assetID = toInt64Value(v)
			}
		}
	}

	var asset model.ITAsset
	var assetPtr *model.ITAsset
	boundComponents := make([]model.GeneralAssetAllocation, 0)
	if assetID > 0 {
		if err := model.DB.Preload("ResponsibleUser").Preload("ResponsibleDepartment").First(&asset, assetID).Error; err == nil {
			assetPtr = &asset
			if rows, err := service.NewGeneralInventoryService(model.DB).ListITBoundComponents(assetID); err == nil {
				boundComponents = rows
			}
		}
	}

	currentStepName := workflow.GetCurrentStepName()

	c.HTML(http.StatusOK, "workflow_scrap.html", gin.H{
		"title":             util.TitleWithSystemName("资产报废"),
		"page_title":        "资产报废",
		"user":              user,
		"role":              role,
		"roles":             roles,
		"roles_str":         rolesStr,
		"workflow":          workflow,
		"asset":             assetPtr,
		"bound_components":  boundComponents,
		"current_step_name": currentStepName,
	})
}

// RepairPage 维修/扩容处理页面
func (h *WorkflowHandler) RepairPage(c *gin.Context) {
	id := c.Param("id")
	userID, _ := c.Get("user_id")
	role, _ := c.Get("role")
	rolesVal, _ := c.Get("roles")
	var roles []string
	if rlist, ok := rolesVal.([]string); ok && len(rlist) > 0 {
		roles = rlist
	} else if rstr, ok := role.(string); ok && rstr != "" {
		roles = []string{rstr}
	}
	rolesStr := strings.Join(roles, ",")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	var workflow model.WorkflowInstance
	if err := model.DB.Preload("Initiator").Where("id = ?", id).First(&workflow).Error; err != nil {
		c.HTML(http.StatusNotFound, "error.html", gin.H{
			"title":   "流程不存在",
			"message": "未找到指定的工作流",
		})
		return
	}
	if forbidWorkflowPageIfNoAccess(c, &workflow) {
		return
	}

	// 获取资产信息
	assetID := workflow.BusinessID
	if assetID == 0 {
		if v, ok := workflow.FormData["asset_id"]; ok {
			assetID = toInt64Value(v)
		}
	}

	var asset model.ITAsset
	var assetPtr *model.ITAsset
	if assetID > 0 {
		if err := model.DB.Preload("ResponsibleUser").Preload("ResponsibleDepartment").First(&asset, assetID).Error; err == nil {
			assetPtr = &asset
		}
	}

	// 获取关联的维修申请记录
	var repair model.ITRepairOrder
	var repairPtr *model.ITRepairOrder
	if repairID, ok := workflow.FormData["repair_id"]; ok {
		if rid := toInt64Value(repairID); rid > 0 {
			if err := model.DB.Preload("Applicant").First(&repair, rid).Error; err == nil {
				repairPtr = &repair
			}
		}
	}

	currentStepName := workflow.GetCurrentStepName()
	requestCategory := "repair"
	if cat, ok := workflow.FormData["request_category"].(string); ok {
		requestCategory = cat
	}

	pageTitle := "维修处理"
	if requestCategory == model.ITRepairCategoryUpgrade {
		pageTitle = "扩容处理"
	}

	c.HTML(http.StatusOK, "workflow_repair.html", gin.H{
		"title":             util.TitleWithSystemName(pageTitle),
		"page_title":        pageTitle,
		"user":              user,
		"role":              role,
		"roles":             roles,
		"roles_str":         rolesStr,
		"workflow":          workflow,
		"asset":             assetPtr,
		"repair":            repairPtr,
		"request_category":  requestCategory,
		"current_step_name": currentStepName,
	})
}

// ReturnPage 归还处理页面
func (h *WorkflowHandler) ReturnPage(c *gin.Context) {
	id := c.Param("id")
	userID, _ := c.Get("user_id")
	role, _ := c.Get("role")
	rolesVal, _ := c.Get("roles")
	var roles []string
	if rlist, ok := rolesVal.([]string); ok && len(rlist) > 0 {
		roles = rlist
	} else if rstr, ok := role.(string); ok && rstr != "" {
		roles = []string{rstr}
	}
	rolesStr := strings.Join(roles, ",")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	var workflow model.WorkflowInstance
	if err := model.DB.Preload("Initiator").Where("id = ?", id).First(&workflow).Error; err != nil {
		c.HTML(http.StatusNotFound, "error.html", gin.H{
			"title":   "流程不存在",
			"message": "未找到指定的工作流",
		})
		return
	}
	if forbidWorkflowPageIfNoAccess(c, &workflow) {
		return
	}

	// 获取资产信息
	assetID := workflow.BusinessID
	if assetID == 0 {
		if v, ok := workflow.FormData["asset_id"]; ok {
			assetID = toInt64Value(v)
		}
	}

	var asset model.ITAsset
	var assetPtr *model.ITAsset
	boundComponents := make([]model.GeneralAssetAllocation, 0)
	if assetID > 0 {
		if err := model.DB.Preload("ResponsibleUser").Preload("ResponsibleDepartment").First(&asset, assetID).Error; err == nil {
			assetPtr = &asset
			if rows, err := service.NewGeneralInventoryService(model.DB).ListITBoundComponents(assetID); err == nil {
				boundComponents = rows
			}
		}
	}

	currentStepName := workflow.GetCurrentStepName()

	c.HTML(http.StatusOK, "workflow_return.html", gin.H{
		"title":             util.TitleWithSystemName("归还处理"),
		"page_title":        "归还处理",
		"user":              user,
		"role":              role,
		"roles":             roles,
		"roles_str":         rolesStr,
		"workflow":          workflow,
		"asset":             assetPtr,
		"bound_components":  boundComponents,
		"current_step_name": currentStepName,
	})
}

// GeneralApplyPage 通用资产领用审批页面
func (h *WorkflowHandler) GeneralApplyPage(c *gin.Context) {
	id := c.Param("id")
	userID, _ := c.Get("user_id")
	role, _ := c.Get("role")
	rolesVal, _ := c.Get("roles")
	var roles []string
	if rlist, ok := rolesVal.([]string); ok && len(rlist) > 0 {
		roles = rlist
	} else if rstr, ok := role.(string); ok && rstr != "" {
		roles = []string{rstr}
	}
	rolesStr := strings.Join(roles, ",")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	var workflow model.WorkflowInstance
	if err := model.DB.Preload("Initiator").Where("id = ?", id).First(&workflow).Error; err != nil {
		c.HTML(http.StatusNotFound, "error.html", gin.H{
			"title":   "流程不存在",
			"message": "未找到指定的工作流",
		})
		return
	}
	if forbidWorkflowPageIfNoAccess(c, &workflow) {
		return
	}

	orderID := workflow.BusinessID
	if orderID == 0 {
		if v, ok := workflow.FormData["order_id"]; ok {
			orderID = toInt64Value(v)
		}
	}

	var order model.GeneralOrder
	var orderPtr *model.GeneralOrder
	if orderID > 0 {
		if err := model.DB.Preload("Applicant").Preload("Items").Preload("Items.Item").First(&order, orderID).Error; err == nil {
			orderPtr = &order
		}
	}

	currentStepName := workflow.GetCurrentStepName()

	c.HTML(http.StatusOK, "workflow_general_apply.html", gin.H{
		"title":             util.TitleWithSystemName("通用资产领用审批"),
		"page_title":        "通用资产领用审批",
		"user":              user,
		"role":              role,
		"roles":             roles,
		"roles_str":         rolesStr,
		"workflow":          workflow,
		"order":             orderPtr,
		"current_step_name": currentStepName,
	})
}

// GeneralAssignPage 通用资产分配审批/确认页面
func (h *WorkflowHandler) GeneralAssignPage(c *gin.Context) {
	id := c.Param("id")
	userID, _ := c.Get("user_id")
	role, _ := c.Get("role")
	rolesVal, _ := c.Get("roles")
	var roles []string
	if rlist, ok := rolesVal.([]string); ok && len(rlist) > 0 {
		roles = rlist
	} else if rstr, ok := role.(string); ok && rstr != "" {
		roles = []string{rstr}
	}
	rolesStr := strings.Join(roles, ",")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	var workflow model.WorkflowInstance
	if err := model.DB.Preload("Initiator").Where("id = ?", id).First(&workflow).Error; err != nil {
		c.HTML(http.StatusNotFound, "error.html", gin.H{
			"title":   "流程不存在",
			"message": "未找到指定的工作流",
		})
		return
	}
	if forbidWorkflowPageIfNoAccess(c, &workflow) {
		return
	}

	orderID := workflow.BusinessID
	if orderID == 0 {
		if v, ok := workflow.FormData["order_id"]; ok {
			orderID = toInt64Value(v)
		}
	}

	var order model.GeneralOrder
	var orderPtr *model.GeneralOrder
	if orderID > 0 {
		if err := model.DB.Preload("Applicant").Preload("Items").Preload("Items.Item").First(&order, orderID).Error; err == nil {
			orderPtr = &order
		}
	}

	currentStepName := workflow.GetCurrentStepName()
	templateName := "workflow_general_assign.html"
	if workflow.CurrentStep >= 2 {
		templateName = "workflow_general_assign_confirm.html"
	}

	c.HTML(http.StatusOK, templateName, gin.H{
		"title":             util.TitleWithSystemName("通用资产分配"),
		"page_title":        "通用资产分配",
		"user":              user,
		"role":              role,
		"roles":             roles,
		"roles_str":         rolesStr,
		"workflow":          workflow,
		"order":             orderPtr,
		"current_step_name": currentStepName,
	})
}

// GeneralReturnPage 通用资产退回审批页面
func (h *WorkflowHandler) GeneralReturnPage(c *gin.Context) {
	id := c.Param("id")
	userID, _ := c.Get("user_id")
	role, _ := c.Get("role")
	rolesVal, _ := c.Get("roles")
	var roles []string
	if rlist, ok := rolesVal.([]string); ok && len(rlist) > 0 {
		roles = rlist
	} else if rstr, ok := role.(string); ok && rstr != "" {
		roles = []string{rstr}
	}
	rolesStr := strings.Join(roles, ",")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	var workflow model.WorkflowInstance
	if err := model.DB.Preload("Initiator").Where("id = ?", id).First(&workflow).Error; err != nil {
		c.HTML(http.StatusNotFound, "error.html", gin.H{
			"title":   "流程不存在",
			"message": "未找到指定的工作流",
		})
		return
	}
	if forbidWorkflowPageIfNoAccess(c, &workflow) {
		return
	}

	orderID := workflow.BusinessID
	if orderID == 0 {
		if v, ok := workflow.FormData["order_id"]; ok {
			orderID = toInt64Value(v)
		}
	}

	var order model.GeneralOrder
	var orderPtr *model.GeneralOrder
	if orderID > 0 {
		if err := model.DB.Preload("Applicant").Preload("Items").Preload("Items.Item").First(&order, orderID).Error; err == nil {
			orderPtr = &order
		}
	}

	currentStepName := workflow.GetCurrentStepName()

	c.HTML(http.StatusOK, "workflow_general_return.html", gin.H{
		"title":             util.TitleWithSystemName("通用资产退回审批"),
		"page_title":        "通用资产退回审批",
		"user":              user,
		"role":              role,
		"roles":             roles,
		"roles_str":         rolesStr,
		"workflow":          workflow,
		"order":             orderPtr,
		"current_step_name": currentStepName,
	})
}

// WarrantyExpiringPage 质保到期流程处理页面
func (h *WorkflowHandler) WarrantyExpiringPage(c *gin.Context) {
	id := c.Param("id")
	userID, _ := c.Get("user_id")
	role, _ := c.Get("role")
	rolesVal, _ := c.Get("roles")
	var roles []string
	if rlist, ok := rolesVal.([]string); ok && len(rlist) > 0 {
		roles = rlist
	} else if rstr, ok := role.(string); ok && rstr != "" {
		roles = []string{rstr}
	}
	rolesStr := strings.Join(roles, ",")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	var workflow model.WorkflowInstance
	if err := model.DB.Preload("Initiator").Where("id = ?", id).First(&workflow).Error; err != nil {
		c.HTML(http.StatusNotFound, "error.html", gin.H{
			"title":   "流程不存在",
			"message": "未找到指定的工作流",
		})
		return
	}
	if forbidWorkflowPageIfNoAccess(c, &workflow) {
		return
	}

	assetID := workflow.BusinessID
	if assetID == 0 {
		if v, ok := workflow.FormData["asset_id"]; ok {
			assetID = toInt64Value(v)
		}
	}
	var asset model.ITAsset
	var assetPtr *model.ITAsset
	if assetID > 0 {
		if err := model.DB.Preload("ResponsibleUser").Preload("ResponsibleDepartment").First(&asset, assetID).Error; err == nil {
			assetPtr = &asset
		}
	}

	currentStepName := workflow.GetCurrentStepName()

	c.HTML(http.StatusOK, "workflow_warranty_expiring.html", gin.H{
		"title":             util.TitleWithSystemName("质保到期处理"),
		"page_title":        "质保到期处理",
		"user":              user,
		"role":              role,
		"roles":             roles,
		"roles_str":         rolesStr,
		"workflow":          workflow,
		"asset":             assetPtr,
		"current_step_name": currentStepName,
	})
}

func buildWorkflowPendingQuery(c *gin.Context, status string) (*gorm.DB, error) {
	role := middleware.GetCurrentRole(c)
	roles := middleware.GetCurrentRoles(c)
	isAdmin := containsRole(roles, model.RoleAdmin) || role == model.RoleAdmin
	userID := middleware.GetCurrentUserID(c)
	scopedDeptIDs, scoped := getWorkflowITEngineerScopedDepartmentIDs(c)

	query := model.DB.Model(&model.WorkflowInstance{})
	switch status {
	case "pending":
		query = query.Where("workflow_instances.status = ?", model.WorkflowStatusPending)
	case "processed":
		query = query.Where("workflow_instances.status = ?", model.WorkflowStatusPending)
		if !isAdmin {
			query = query.Where(
				"initiator_id = ? OR EXISTS (SELECT 1 FROM workflow_steps ws WHERE ws.instance_id = workflow_instances.id AND ws.handler_id = ?) OR EXISTS (SELECT 1 FROM workflow_delegations wd WHERE wd.workflow_id = workflow_instances.id AND wd.from_user_id = ?)",
				userID,
				userID,
				userID,
			)
		}
	case "completed":
		query = query.Where("workflow_instances.status IN ?", []string{model.WorkflowStatusCompleted, model.WorkflowStatusRejected})
		if !isAdmin {
			query = query.Where(
				"initiator_id = ? OR EXISTS (SELECT 1 FROM workflow_steps ws WHERE ws.instance_id = workflow_instances.id AND ws.handler_id = ?) OR EXISTS (SELECT 1 FROM workflow_delegations wd WHERE wd.workflow_id = workflow_instances.id AND wd.from_user_id = ?)",
				userID,
				userID,
				userID,
			)
		}
	case "all":
		if isAdmin {
			// 管理员查看全部流程
		} else if role == model.RoleEmployee {
			query = query.Where("initiator_id = ?", userID)
		} else {
			query = query.Where(
				"(workflow_instances.status = ? AND current_role = ?) OR EXISTS (SELECT 1 FROM workflow_steps ws WHERE ws.instance_id = workflow_instances.id AND ws.role = ?)",
				model.WorkflowStatusPending, role, role,
			)
		}
	default:
		return nil, errors.New("status参数错误")
	}

	if scoped && status != "pending" {
		query = query.Joins("LEFT JOIN users initiator ON initiator.id = workflow_instances.initiator_id").
			Where("(initiator.department_id IN ? OR workflow_instances.initiator_id = ? OR EXISTS (SELECT 1 FROM workflow_steps ws_self WHERE ws_self.instance_id = workflow_instances.id AND ws_self.handler_id = ?) OR (workflow_instances.business_type = ? AND EXISTS (SELECT 1 FROM inventory_tasks it JOIN it_assets a ON a.id = it.asset_id WHERE it.id = workflow_instances.business_id AND (a.responsible_department_id IN ? OR a.pending_department_id IN ? OR a.responsible_user_id = ? OR a.pending_user_id = ?))) OR (workflow_instances.business_type IN (?, ?, ?, ?, ?) AND EXISTS (SELECT 1 FROM it_assets a WHERE a.id = workflow_instances.business_id AND (a.responsible_department_id IN ? OR a.pending_department_id IN ? OR a.responsible_user_id = ? OR a.pending_user_id = ?))))", scopedDeptIDs, userID, userID, model.BusinessTypeInventory, scopedDeptIDs, scopedDeptIDs, userID, userID, model.BusinessTypeRepair, model.BusinessTypeReturn, model.BusinessTypeScrap, model.BusinessTypeAssetReceive, model.BusinessTypeWarrantyExpiring, scopedDeptIDs, scopedDeptIDs, userID, userID)
	}

	return query, nil
}

func applyPendingWorkflowFilterSelect(query *gorm.DB) *gorm.DB {
	if query == nil {
		return nil
	}
	return query.Select(
		"workflow_instances.id",
		"workflow_instances.asset_type",
		"workflow_instances.business_type",
		"workflow_instances.business_id",
		"workflow_instances.current_step",
		"workflow_instances.current_role",
		"workflow_instances.total_steps",
		"workflow_instances.initiator_id",
		"workflow_instances.form_data",
		"workflow_instances.status",
		"workflow_instances.updated_at",
	)
}

func normalizeWorkflowKeyword(keyword string) string {
	return strings.ToLower(strings.TrimSpace(keyword))
}

func workflowFormDataMatchesKeyword(formData model.FormData, keyword string) bool {
	if len(formData) == 0 {
		return false
	}
	if payload, err := json.Marshal(formData); err == nil {
		if strings.Contains(strings.ToLower(string(payload)), keyword) {
			return true
		}
	}
	for _, value := range formData {
		if strings.Contains(strings.ToLower(strings.TrimSpace(fmt.Sprintf("%v", value))), keyword) {
			return true
		}
	}
	return false
}

func workflowMatchesKeyword(workflow *model.WorkflowInstance, keyword string) bool {
	if workflow == nil {
		return false
	}
	kw := normalizeWorkflowKeyword(keyword)
	if kw == "" {
		return true
	}

	if strings.Contains(strings.ToLower(strings.TrimSpace(workflow.ID)), kw) {
		return true
	}
	if strings.Contains(strings.ToLower(strings.TrimSpace(workflow.GetBusinessName())), kw) {
		return true
	}
	if strings.Contains(strings.ToLower(strings.TrimSpace(workflow.GetCurrentStepName())), kw) {
		return true
	}
	if workflow.Initiator != nil {
		if strings.Contains(strings.ToLower(strings.TrimSpace(workflow.Initiator.RealName)), kw) {
			return true
		}
		if strings.Contains(strings.ToLower(strings.TrimSpace(workflow.Initiator.Username)), kw) {
			return true
		}
	}
	if workflowFormDataMatchesKeyword(workflow.FormData, kw) {
		return true
	}
	for i := range workflow.Steps {
		if strings.Contains(strings.ToLower(strings.TrimSpace(workflow.Steps[i].Comment)), kw) {
			return true
		}
		if workflowFormDataMatchesKeyword(workflow.Steps[i].FormData, kw) {
			return true
		}
	}

	return false
}

func filterWorkflowsByKeyword(workflows []model.WorkflowInstance, keyword string) []model.WorkflowInstance {
	kw := normalizeWorkflowKeyword(keyword)
	if kw == "" || len(workflows) == 0 {
		return workflows
	}
	result := make([]model.WorkflowInstance, 0, len(workflows))
	for _, wf := range workflows {
		ensureWorkflowFormDataLoaded(&wf)
		if workflowMatchesKeyword(&wf, kw) {
			result = append(result, wf)
		}
	}
	return result
}

func workflowHandleURL(workflow *model.WorkflowInstance) string {
	if workflow == nil || strings.TrimSpace(workflow.ID) == "" {
		return ""
	}
	id := url.PathEscape(strings.TrimSpace(workflow.ID))
	switch workflow.BusinessType {
	case model.BusinessTypePurchaseEntry, model.BusinessTypePurchaseEntryLowValue:
		switch workflow.CurrentStep {
		case 2:
			return "/workflow/" + id + "/asset-receive"
		case 3:
			return "/workflow/" + id + "/it-assign"
		case 4:
			return "/workflow/" + id + "/purchase-reimbursement"
		case 5:
			return "/workflow/" + id + "/finance-card"
		default:
			return "/workflow/" + id + "/purchase-entry"
		}
	case model.BusinessTypePurchaseEntryGeneral:
		switch workflow.CurrentStep {
		case 2:
			return "/workflow/" + id + "/general-receive"
		case 3:
			return "/workflow/" + id + "/general-it-confirm"
		case 4:
			return "/workflow/" + id + "/general-reimbursement"
		}
	case model.BusinessTypeAssetReceive:
		return "/workflow/" + id + "/asset-receive"
	case model.BusinessTypeITAssign:
		return "/workflow/" + id + "/it-assign"
	case model.BusinessTypeFinanceCard:
		return "/workflow/" + id + "/finance-card"
	case model.BusinessTypeScrap:
		return "/workflow/" + id + "/scrap"
	case model.BusinessTypeNewPurchase:
		return "/workflow/" + id + "/new-purchase"
	case model.BusinessTypeRepair:
		return "/workflow/" + id + "/repair"
	case model.BusinessTypeReturn:
		return "/workflow/" + id + "/return"
	case model.BusinessTypeGeneralApply:
		return "/workflow/" + id + "/general-apply"
	case model.BusinessTypeGeneralAssign:
		return "/workflow/" + id + "/general-assign"
	case model.BusinessTypeGeneralReturn:
		return "/workflow/" + id + "/general-return"
	case model.BusinessTypeGeneralScrap:
		return "/workflow/" + id + "/general-scrap"
	case model.BusinessTypeAdminInbound:
		switch workflow.CurrentStep {
		case 2:
			return "/workflow/" + id + "/admin-receive"
		case 3:
			return "/workflow/" + id + "/admin-finance"
		default:
			return "/workflow/" + id + "/admin-inbound"
		}
	case model.BusinessTypeAdminInboundLowValue:
		if workflow.CurrentStep == 2 {
			return "/workflow/" + id + "/admin-receive"
		}
		return "/workflow/" + id + "/admin-inbound"
	case model.BusinessTypeAssetStatusChange:
		return "/workflow/" + id + "/view"
	case model.BusinessTypeAdminCheckout:
		return "/workflow/" + id + "/admin-checkout"
	case model.BusinessTypeAdminReturn:
		return "/workflow/" + id + "/admin-return"
	case model.BusinessTypeAdminScrap:
		return "/workflow/" + id + "/admin-scrap"
	case model.BusinessTypeAdminConsumableApply:
		return "/workflow/" + id + "/admin-consumable-apply"
	case model.BusinessTypeAdminConsumableInbound:
		return "/workflow/" + id + "/admin-consumable-inbound"
	case model.BusinessTypeAdminConsumableReturn:
		return "/workflow/" + id + "/admin-consumable-return"
	case model.BusinessTypeAdminConsumableScrap:
		return "/workflow/" + id + "/admin-consumable-scrap"
	case model.BusinessTypeIntangibleInbound:
		switch workflow.CurrentStep {
		case 2:
			return "/workflow/" + id + "/intangible-register"
		case 3:
			return "/workflow/" + id + "/intangible-finance"
		default:
			return "/workflow/" + id + "/intangible-inbound"
		}
	case model.BusinessTypeIntangibleAssign:
		return "/workflow/" + id + "/intangible-assign"
	case model.BusinessTypeIntangibleReturn:
		return "/workflow/" + id + "/intangible-return"
	case model.BusinessTypeIntangibleScrap:
		return "/workflow/" + id + "/intangible-scrap"
	case model.BusinessTypeTransfer:
		return "/workflow/" + id + "/transfer"
	case model.BusinessTypeWarrantyExpiring:
		return "/workflow/" + id + "/warranty-expiring"
	}
	return "/workflow/" + id + "/view"
}

// GetPendingStats 获取待办数量统计
func (h *WorkflowHandler) GetPendingStats(c *gin.Context) {
	statuses := []string{"pending", "processed", "completed"}
	counts := make(map[string]int64, len(statuses))
	userID := middleware.GetCurrentUserID(c)
	roles := middleware.GetCurrentRoles(c)
	username, _ := c.Get("username")
	usernameStr, _ := username.(string)
	realName := ""
	if userID > 0 {
		var currentUser model.User
		if err := model.DB.Select("username", "real_name").First(&currentUser, userID).Error; err == nil {
			if strings.TrimSpace(usernameStr) == "" {
				usernameStr = currentUser.Username
			}
			realName = currentUser.RealName
		}
	}
	for _, status := range statuses {
		query, err := buildWorkflowPendingQuery(c, status)
		if err != nil {
			util.BadRequest(c, err.Error())
			return
		}
		if status == "pending" {
			var workflows []model.WorkflowInstance
			if err := applyPendingWorkflowFilterSelect(query).Find(&workflows).Error; err != nil {
				util.InternalError(c, "获取待办数量失败: "+err.Error())
				return
			}
			counts[status] = int64(len(filterPendingWorkflowsForUser(workflows, userID, roles, usernameStr, realName)))
			continue
		}
		var total int64
		query.Count(&total)
		counts[status] = total
	}

	util.Success(c, counts)
}

// GetPendingList 获取待办列表API
func (h *WorkflowHandler) GetPendingList(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	status := c.DefaultQuery("status", "pending") // pending | processed | completed | all
	keyword := strings.TrimSpace(c.Query("keyword"))

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	query, err := buildWorkflowPendingQuery(c, status)
	if err != nil {
		util.BadRequest(c, err.Error())
		return
	}

	var workflows []model.WorkflowInstance
	var total int64
	if status == "pending" {
		var pendingWorkflows []model.WorkflowInstance
		if err := applyPendingWorkflowFilterSelect(query).Order("workflow_instances.updated_at DESC").Find(&pendingWorkflows).Error; err != nil {
			util.InternalError(c, "获取待办列表失败: "+err.Error())
			return
		}

		userID := middleware.GetCurrentUserID(c)
		realName := ""
		username, _ := c.Get("username")
		usernameStr, _ := username.(string)
		if userID > 0 {
			var currentUser model.User
			if err := model.DB.Select("username", "real_name").First(&currentUser, userID).Error; err == nil {
				if strings.TrimSpace(usernameStr) == "" {
					usernameStr = currentUser.Username
				}
				realName = currentUser.RealName
			}
		}
		pendingWorkflows = filterPendingWorkflowsForUser(pendingWorkflows, userID, middleware.GetCurrentRoles(c), usernameStr, realName)
		if keyword != "" {
			if len(pendingWorkflows) > 0 {
				ids := make([]string, 0, len(pendingWorkflows))
				for _, wf := range pendingWorkflows {
					if id := strings.TrimSpace(wf.ID); id != "" {
						ids = append(ids, id)
					}
				}
				if len(ids) > 0 {
					var enriched []model.WorkflowInstance
					if err := model.DB.Where("id IN ?", ids).
						Preload("Initiator").
						Preload("Steps", func(db *gorm.DB) *gorm.DB {
							return db.Order("handled_at ASC").Order("created_at ASC").Order("id ASC")
						}).
						Find(&enriched).Error; err == nil {
						enrichedMap := make(map[string]model.WorkflowInstance, len(enriched))
						for _, wf := range enriched {
							enrichedMap[wf.ID] = wf
						}
						for i := range pendingWorkflows {
							if full, ok := enrichedMap[pendingWorkflows[i].ID]; ok {
								pendingWorkflows[i] = full
							}
						}
					}
				}
			}
			pendingWorkflows = filterWorkflowsByKeyword(pendingWorkflows, keyword)
		}

		total = int64(len(pendingWorkflows))
		start := (page - 1) * pageSize
		if start < 0 {
			start = 0
		}
		end := start + pageSize
		if start > len(pendingWorkflows) {
			pendingWorkflows = []model.WorkflowInstance{}
		} else if end >= len(pendingWorkflows) {
			pendingWorkflows = pendingWorkflows[start:]
		} else {
			pendingWorkflows = pendingWorkflows[start:end]
		}

		if len(pendingWorkflows) > 0 {
			pageIDs := make([]string, 0, len(pendingWorkflows))
			for _, wf := range pendingWorkflows {
				if strings.TrimSpace(wf.ID) != "" {
					pageIDs = append(pageIDs, wf.ID)
				}
			}
			if len(pageIDs) > 0 {
				var pageWorkflows []model.WorkflowInstance
				if err := model.DB.Where("id IN ?", pageIDs).
					Preload("Initiator").
					Preload("Steps", func(db *gorm.DB) *gorm.DB {
						return db.Order("handled_at ASC").Order("created_at ASC").Order("id ASC")
					}).
					Preload("Steps.Handler").
					Find(&pageWorkflows).Error; err != nil {
					util.InternalError(c, "获取待办详情失败: "+err.Error())
					return
				}
				pageMap := make(map[string]model.WorkflowInstance, len(pageWorkflows))
				for _, wf := range pageWorkflows {
					pageMap[wf.ID] = wf
				}
				pageResult := make([]model.WorkflowInstance, 0, len(pendingWorkflows))
				for _, wf := range pendingWorkflows {
					if full, ok := pageMap[wf.ID]; ok {
						pageResult = append(pageResult, full)
						continue
					}
					pageResult = append(pageResult, wf)
				}
				workflows = pageResult
			} else {
				workflows = pendingWorkflows
			}
		} else {
			workflows = pendingWorkflows
		}
	} else {
		if keyword != "" {
			if err := query.Preload("Initiator").
				Preload("Steps", func(db *gorm.DB) *gorm.DB {
					return db.Order("handled_at ASC").Order("created_at ASC").Order("id ASC")
				}).
				Preload("Steps.Handler").
				Order("workflow_instances.updated_at DESC").Find(&workflows).Error; err != nil {
				util.InternalError(c, "获取待办列表失败: "+err.Error())
				return
			}
			workflows = filterWorkflowsByKeyword(workflows, keyword)
			total = int64(len(workflows))

			start := (page - 1) * pageSize
			if start < 0 {
				start = 0
			}
			end := start + pageSize
			if start >= len(workflows) {
				workflows = []model.WorkflowInstance{}
			} else if end >= len(workflows) {
				workflows = workflows[start:]
			} else {
				workflows = workflows[start:end]
			}
		} else {
			if err := query.Session(&gorm.Session{}).Count(&total).Error; err != nil {
				util.InternalError(c, "获取待办数量失败: "+err.Error())
				return
			}
			if total > 0 {
				query = query.Offset((page - 1) * pageSize).Limit(pageSize)
				if err := query.Preload("Initiator").
					Preload("Steps", func(db *gorm.DB) *gorm.DB {
						return db.Order("handled_at ASC").Order("created_at ASC").Order("id ASC")
					}).
					Preload("Steps.Handler").
					Order("workflow_instances.updated_at DESC").Find(&workflows).Error; err != nil {
					util.InternalError(c, "获取待办列表失败: "+err.Error())
					return
				}
			}
		}
	}

	generalOrderIDs := make([]int64, 0)
	generalOrderSeen := make(map[int64]struct{})
	for _, wf := range workflows {
		if wf.BusinessType != model.BusinessTypeGeneralApply && wf.BusinessType != model.BusinessTypeGeneralReturn {
			continue
		}
		orderID := wf.BusinessID
		if orderID == 0 {
			if v, ok := wf.FormData["order_id"]; ok {
				orderID = toInt64Value(v)
			}
		}
		if orderID <= 0 {
			continue
		}
		if _, ok := generalOrderSeen[orderID]; ok {
			continue
		}
		generalOrderSeen[orderID] = struct{}{}
		generalOrderIDs = append(generalOrderIDs, orderID)
	}
	generalOrderSummary := make(map[int64]string)
	generalOrderNo := make(map[int64]string)
	if len(generalOrderIDs) > 0 {
		var orders []model.GeneralOrder
		if err := model.DB.Preload("Items").Preload("Items.Item").
			Where("id IN ?", generalOrderIDs).Find(&orders).Error; err == nil {
			for _, order := range orders {
				if order.ID == 0 {
					continue
				}
				generalOrderNo[order.ID] = order.OrderNo
				parts := make([]string, 0, len(order.Items))
				for _, item := range order.Items {
					name := ""
					if item.Item != nil {
						name = strings.TrimSpace(item.Item.Name)
					}
					if name == "" {
						name = fmt.Sprintf("%d", item.ItemID)
					}
					qty := item.Quantity
					if item.ApprovedQuantity > 0 {
						qty = item.ApprovedQuantity
					}
					parts = append(parts, fmt.Sprintf("%s×%d", name, qty))
				}
				if len(parts) > 0 {
					generalOrderSummary[order.ID] = strings.Join(parts, "，")
				}
			}
		}
	}

	type WorkflowWithNames struct {
		model.WorkflowInstance
		BusinessName string `json:"business_name"`
		StepName     string `json:"step_name"`
		NextHandler  string `json:"next_handler"`
		HandleURL    string `json:"handle_url"`
		CanDelegate  bool   `json:"can_delegate"`
		CanWithdraw  bool   `json:"can_withdraw"`
		WithdrawMode string `json:"withdraw_mode,omitempty"`
	}

	currentUserID := middleware.GetCurrentUserID(c)
	currentRoles := middleware.GetCurrentRoles(c)

	response := make([]WorkflowWithNames, 0, len(workflows))
	for _, wf := range workflows {
		ensureWorkflowFormDataLoaded(&wf)
		if wf.BusinessType == model.BusinessTypeGeneralApply || wf.BusinessType == model.BusinessTypeGeneralReturn || wf.BusinessType == model.BusinessTypeGeneralAssign {
			orderID := wf.BusinessID
			if orderID == 0 {
				if v, ok := wf.FormData["order_id"]; ok {
					orderID = toInt64Value(v)
				}
			}
			if orderID > 0 {
				if no := generalOrderNo[orderID]; no != "" {
					wf.FormData["order_no"] = no
				}
				if summary := generalOrderSummary[orderID]; summary != "" {
					wf.FormData["items_summary"] = summary
				}
			}
		}
		stepName := wf.GetCurrentStepName()
		if strings.TrimSpace(stepName) == "" {
			stepName = fmt.Sprintf("步骤%d", wf.CurrentStep)
		}
		if wf.BusinessType == model.BusinessTypeInventory {
			if assigneeName := resolveInventoryWorkflowAssigneeName(wf); assigneeName != "" {
				stepName = fmt.Sprintf("%s盘点", assigneeName)
			} else if names := resolveInventoryWorkflowCandidateNames(wf); len(names) > 0 {
				stepName = fmt.Sprintf("%s盘点", strings.Join(names, "/"))
			} else {
				stepName = "盘点"
			}
		}
		businessName := wf.GetBusinessName()
		// 维修/扩容流程根据 request_category 区分显示名称
		if wf.BusinessType == model.BusinessTypeRepair {
			if cat, ok := wf.FormData["request_category"].(string); ok && cat == model.ITRepairCategoryUpgrade {
				businessName = "资产扩容"
			} else {
				businessName = "资产维修"
			}
		}
		withdrawMode, _ := resolveWorkflowWithdrawMode(&wf, currentUserID, currentRoles)
		response = append(response, WorkflowWithNames{
			WorkflowInstance: wf,
			BusinessName:     businessName,
			StepName:         stepName,
			NextHandler:      resolveWorkflowNextHandlerName(&wf),
			HandleURL:        workflowHandleURL(&wf),
			CanDelegate:      canDelegateWorkflowForUser(&wf, currentUserID, currentRoles),
			CanWithdraw:      withdrawMode != "",
			WithdrawMode:     withdrawMode,
		})
	}

	util.SuccessPage(c, response, total, page, pageSize)
}

// GetWorkflowDetail 获取工作流详情（包含所有步骤处理记录）
func (h *WorkflowHandler) GetWorkflowDetail(c *gin.Context) {
	id := c.Param("id")

	var workflow model.WorkflowInstance
	if err := model.DB.Preload("Initiator").Preload("Steps", func(db *gorm.DB) *gorm.DB {
		return db.Order("step_no ASC")
	}).Preload("Steps.Handler").Where("id = ?", id).First(&workflow).Error; err != nil {
		if resolved, ok := findPurchaseWorkflowByCreatedAssetNo(id); ok {
			workflow = *resolved
		} else {
			util.NotFound(c, "工作流不存在")
			return
		}
	}
	ensureWorkflowFormDataLoaded(&workflow)
	if !canAccessWorkflowForCurrentUser(c, &workflow) {
		if resolved, ok := findPurchaseWorkflowByCreatedAssetNo(id); ok && resolved.ID != workflow.ID {
			workflow = *resolved
			ensureWorkflowFormDataLoaded(&workflow)
		}
		if !canAccessWorkflowForCurrentUser(c, &workflow) {
			util.Forbidden(c, "无权限查看此流程")
			return
		}
	}

	// 构建响应，包含步骤处理详情
	type StepDetail struct {
		StepNo      int        `json:"step_no"`
		StepName    string     `json:"step_name"`
		Role        string     `json:"role"`
		RoleName    string     `json:"role_name"`
		HandlerName string     `json:"handler_name"`
		Action      string     `json:"action"`
		ActionName  string     `json:"action_name"`
		Comment     string     `json:"comment"`
		HandledAt   *time.Time `json:"handled_at"`
	}

	totalSteps := workflow.TotalSteps
	if tpl, err := model.GetWorkflowTemplate(workflow.AssetType, workflow.BusinessType); err == nil && tpl != nil && len(tpl.Steps) > 0 {
		totalSteps = len(tpl.Steps)
	}
	// 获取实际的最大步骤号（考虑withdraw等重复步骤的情况）
	maxStepNo := 0
	for _, step := range workflow.Steps {
		if step.StepNo > maxStepNo {
			maxStepNo = step.StepNo
		}
	}
	if maxStepNo > totalSteps {
		totalSteps = maxStepNo
	}

	stepNames := map[int]string{
		1: "采购申请",
	}

	roleNames := model.SpecialRoleLabels()
	actionNames := map[string]string{
		model.StepActionApprove:  "通过",
		model.StepActionReject:   "拒绝",
		model.StepActionWithdraw: "撤回",
	}

	steps := make([]StepDetail, 0, totalSteps)
	stepMap := make(map[int]*model.WorkflowStep)
	for i := range workflow.Steps {
		step := &workflow.Steps[i]
		stepMap[step.StepNo] = step
	}

	for stepNo := 1; stepNo <= totalSteps; stepNo++ {
		step := stepMap[stepNo]
		stepName := workflow.GetStepName(stepNo)
		if strings.TrimSpace(stepName) == "" {
			stepName = stepNames[stepNo]
		}
		handlerName := "-"
		if step != nil {
			if step.Action == model.StepActionDelegate {
				fromName := "-"
				if step.Handler != nil {
					fromName = getUserDisplayName(step.Handler)
				}
				toUID := toInt64Value(step.FormData["delegate_to_user_id"])
				toName := getUserNameByID(toUID)
				handlerName = fromName + " \u2192 " + toName
			} else if step.Handler != nil {
				handlerName = getUserDisplayName(step.Handler)
			}
		}
		displayRole := workflow.GetStepRole(stepNo)
		if strings.TrimSpace(displayRole) == "" {
			if step != nil {
				displayRole = step.Role
			}
		}
		if step == nil {
			candidates := getWorkflowStepCandidateNames(&workflow, stepNo, displayRole)
			if len(candidates) > 0 {
				handlerName = fmt.Sprintf("候选：%s", strings.Join(candidates, " / "))
			}
		}
		roleName := strings.TrimSpace(roleNames[displayRole])
		if roleName == "" {
			roleName = displayRole
		}
		action := ""
		comment := ""
		var handledAt *time.Time
		if step != nil {
			action = step.Action
			comment = step.Comment
			handledAt = step.HandledAt
		}
		actionName := actionNames[action]
		if strings.TrimSpace(actionName) == "" {
			actionName = action
		}
		steps = append(steps, StepDetail{
			StepNo:      stepNo,
			StepName:    stepName,
			Role:        displayRole,
			RoleName:    roleName,
			HandlerName: handlerName,
			Action:      action,
			ActionName:  actionName,
			Comment:     comment,
			HandledAt:   handledAt,
		})
	}

	nextStepNo := 0
	nextStepName := ""
	nextRole := ""
	nextRoleName := ""
	nextHandlerName := "-"
	if workflow.Status == model.WorkflowStatusPending {
		nextStepNo = workflow.CurrentStep
		nextStepName = workflow.GetCurrentStepName()
		if strings.TrimSpace(nextStepName) == "" {
			nextStepName = fmt.Sprintf("步骤%d", workflow.CurrentStep)
		}
		nextRole = strings.TrimSpace(workflow.GetCurrentStepRole())
		if nextRole == "" {
			nextRole = strings.TrimSpace(workflow.CurrentRole)
		}
		nextRoleName = strings.TrimSpace(roleNames[nextRole])
		if nextRoleName == "" {
			nextRoleName = nextRole
		}
		candidates := getWorkflowStepCandidateNames(&workflow, nextStepNo, nextRole)
		if len(candidates) > 0 {
			nextHandlerName = strings.Join(candidates, " / ")
		}
	}

	// 查询同批次工作流
	var batchWorkflows []model.WorkflowInstance
	if workflow.BatchID != "" {
		model.DB.Where("batch_id = ? AND id != ?", workflow.BatchID, workflow.ID).
			Preload("Initiator").
			Find(&batchWorkflows)
	}

	util.Success(c, gin.H{
		"workflow":          workflow,
		"steps":             steps,
		"next_step_no":      nextStepNo,
		"next_step_name":    nextStepName,
		"next_role":         nextRole,
		"next_role_name":    nextRoleName,
		"next_handler_name": nextHandlerName,
		"batch_workflows":   batchWorkflows,
	})
}

// CreatePurchaseEntryRequest 创建采购入库请求
type CreatePurchaseEntryRequest struct {
	ContractName       string `json:"contract_name" binding:"required"`
	ContractNo         string `json:"contract_no" binding:"required"`
	Supplier           string `json:"supplier" binding:"required"`
	SupplierAddress    string `json:"supplier_address" binding:"required"`
	SupplierContact    string `json:"supplier_contact" binding:"required"`
	SupplierPhone      string `json:"supplier_phone" binding:"required"`
	CheckAppearance    string `json:"check_appearance"`
	CheckAttachment    string `json:"check_attachment"`
	CheckConfig        string `json:"check_config"`
	CheckSafety        string `json:"check_safety"`
	CheckAftersale     string `json:"check_aftersale"`
	CheckFunction      string `json:"check_function"`
	CheckPerformance   string `json:"check_performance"`
	CheckCompatibility string `json:"check_compatibility"`
	CheckOther         string `json:"check_other"`
	DryRun             bool   `json:"dry_run"`
	AssetList          []struct {
		DepartmentID      int64   `json:"department_id"`
		Location          string  `json:"location"`
		Category          string  `json:"category"`
		Name              string  `json:"name"`
		Quantity          int     `json:"quantity"`
		Price             float64 `json:"price"`
		PurchaseRequestNo string  `json:"purchase_request_no"`
		WarrantyYears     int     `json:"warranty_years"`
		Remark            string  `json:"remark"`
		IsFixedAsset      *bool   `json:"is_fixed_asset"` // 是否固定资产，nil/true=固定资产，false=通用资产
		Brand             string  `json:"brand"`
		Model             string  `json:"model"`
	} `json:"asset_list" binding:"required"`
}

// CreatePurchaseEntry 创建采购入库申请
func (h *WorkflowHandler) CreatePurchaseEntry(c *gin.Context) {
	var req CreatePurchaseEntryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	if len(req.AssetList) == 0 {
		util.BadRequest(c, "资产清单不能为空")
		return
	}
	lowValueThreshold := model.GetAssetLowValueThreshold()
	for index, item := range req.AssetList {
		isGeneral := item.IsFixedAsset != nil && !*item.IsFixedAsset
		if !isGeneral && item.Price < lowValueThreshold {
			util.BadRequest(c, fmt.Sprintf("资产清单第%d项单价低于 %.0f 元，IT/研发资产入库单价不得低于 %.0f 元", index+1, lowValueThreshold, lowValueThreshold))
			return
		}
	}

	validCategories := map[string]struct{}{}
	for _, cat := range model.AssetCategoryOptions() {
		validCategories[cat.Value] = struct{}{}
	}

	var departments []model.Department
	if err := model.DB.Select("id", "name").Find(&departments).Error; err != nil {
		util.InternalError(c, "读取部门失败: "+err.Error())
		return
	}
	deptNameByID := make(map[int64]string, len(departments))
	for _, dept := range departments {
		if dept.ID > 0 {
			deptNameByID[dept.ID] = strings.TrimSpace(dept.Name)
		}
	}

	type requiredRole struct {
		Role string
		Name string
	}
	requiredRoles := []requiredRole{
		{Role: model.RoleAssetAdmin, Name: "资产管理员"},
		{Role: model.RoleITEngineer, Name: "IT工程师"},
		{Role: model.RoleFinance, Name: "财务"},
	}
	type previewRoleUser struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}
	type previewRole struct {
		Role                 string            `json:"role"`
		RoleName             string            `json:"role_name"`
		ResolvedDepartmentID int64             `json:"resolved_department_id"`
		ResolvedDepartment   string            `json:"resolved_department_name"`
		ResolvedLocation     string            `json:"resolved_location_name,omitempty"`
		Users                []previewRoleUser `json:"users"`
	}
	type previewRow struct {
		RowNo          int           `json:"row_no"`
		AssetName      string        `json:"asset_name"`
		DepartmentID   int64         `json:"department_id"`
		DepartmentName string        `json:"department_name"`
		Location       string        `json:"location"`
		Roles          []previewRole `json:"roles"`
	}
	type resolvedRole struct {
		Role                 string
		RoleName             string
		ResolvedDepartmentID int64
		ResolvedLocation     string
		UserIDs              []int64
	}
	type resolvedRow struct {
		RowNo        int
		AssetName    string
		DepartmentID int64
		Location     string
		Roles        []resolvedRole
	}

	involvedDeptSet := make(map[int64]struct{})
	resolvedRows := make([]resolvedRow, 0, len(req.AssetList))
	roleUserSet := make(map[int64]struct{})

	for idx, item := range req.AssetList {
		if item.DepartmentID <= 0 {
			util.BadRequest(c, fmt.Sprintf("资产清单第%d行需要选择部门", idx+1))
			return
		}
		if _, ok := deptNameByID[item.DepartmentID]; !ok {
			util.BadRequest(c, fmt.Sprintf("资产清单第%d行部门不存在", idx+1))
			return
		}
		involvedDeptSet[item.DepartmentID] = struct{}{}
		if item.Category == "" {
			util.BadRequest(c, fmt.Sprintf("资产清单第%d行类别不能为空", idx+1))
			return
		}
		if _, ok := validCategories[item.Category]; !ok {
			util.BadRequest(c, fmt.Sprintf("资产清单第%d行类别不受支持", idx+1))
			return
		}
		if item.Name == "" {
			util.BadRequest(c, fmt.Sprintf("资产清单第%d行名称不能为空", idx+1))
			return
		}
		if item.Quantity <= 0 {
			util.BadRequest(c, fmt.Sprintf("资产清单第%d行数量必须大于0", idx+1))
			return
		}
		if item.Price < 0 {
			util.BadRequest(c, fmt.Sprintf("资产清单第%d行单价不能为负", idx+1))
			return
		}
		if item.WarrantyYears <= 0 {
			util.BadRequest(c, fmt.Sprintf("资产清单第%d行保修年限必须大于0", idx+1))
			return
		}

		isGeneral := item.IsFixedAsset != nil && !*item.IsFixedAsset
		itemRequiredRoles := requiredRoles[:2]
		if !isGeneral && model.IsFixedAssetPrice(item.Price) {
			itemRequiredRoles = append(itemRequiredRoles, requiredRoles[2])
		}
		row := resolvedRow{
			RowNo:        idx + 1,
			AssetName:    strings.TrimSpace(item.Name),
			DepartmentID: item.DepartmentID,
			Location:     strings.TrimSpace(item.Location),
			Roles:        make([]resolvedRole, 0, len(itemRequiredRoles)),
		}
		for _, roleItem := range itemRequiredRoles {
			location := strings.TrimSpace(item.Location)
			userIDs := []int64(nil)
			resolvedDeptID := int64(0)
			resolvedLocation := ""
			if location != "" {
				ids, matchedLocation, err := model.ResolveLocationRoleUserIDs(location, roleItem.Role)
				if err != nil {
					util.InternalError(c, "校验存放位置角色配置失败: "+err.Error())
					return
				}
				userIDs = ids
				resolvedLocation = strings.TrimSpace(matchedLocation)
				if len(userIDs) == 0 {
					util.BadRequest(c, fmt.Sprintf("资产清单第%d行（%s）未设置%s（含上级存放位置）", idx+1, location, roleItem.Name))
					return
				}
			} else {
				ids, deptID, err := model.ResolveDepartmentRoleUserIDs(item.DepartmentID, roleItem.Role)
				if err != nil {
					util.InternalError(c, "校验部门角色配置失败: "+err.Error())
					return
				}
				userIDs = ids
				resolvedDeptID = deptID
				if len(userIDs) == 0 || resolvedDeptID <= 0 {
					deptName := strings.TrimSpace(deptNameByID[item.DepartmentID])
					if deptName == "" {
						deptName = fmt.Sprintf("部门%d", item.DepartmentID)
					}
					util.BadRequest(c, fmt.Sprintf("资产清单第%d行（%s）未设置%s（含上级部门）", idx+1, deptName, roleItem.Name))
					return
				}
			}
			for _, uid := range userIDs {
				if uid > 0 {
					roleUserSet[uid] = struct{}{}
				}
			}
			row.Roles = append(row.Roles, resolvedRole{
				Role:                 roleItem.Role,
				RoleName:             roleItem.Name,
				ResolvedDepartmentID: resolvedDeptID,
				ResolvedLocation:     resolvedLocation,
				UserIDs:              userIDs,
			})
		}
		resolvedRows = append(resolvedRows, row)
	}
	if len(involvedDeptSet) == 0 {
		util.BadRequest(c, "资产清单至少需要一个采购部门")
		return
	}
	involvedDeptIDs := make([]int64, 0, len(involvedDeptSet))
	for deptID := range involvedDeptSet {
		involvedDeptIDs = append(involvedDeptIDs, deptID)
	}
	if len(involvedDeptIDs) > 1 {
		slices.Sort(involvedDeptIDs)
	}

	allUserIDs := make([]int64, 0, len(roleUserSet))
	for uid := range roleUserSet {
		allUserIDs = append(allUserIDs, uid)
	}
	userNameByID := make(map[int64]string, len(allUserIDs))
	if len(allUserIDs) > 0 {
		var users []model.User
		if err := model.DB.Select("id", "username", "real_name").Where("id IN ?", allUserIDs).Find(&users).Error; err != nil {
			util.InternalError(c, "读取待处理人失败: "+err.Error())
			return
		}
		for _, u := range users {
			name := strings.TrimSpace(u.RealName)
			if name == "" {
				name = strings.TrimSpace(u.Username)
			}
			if name == "" {
				name = fmt.Sprintf("%d", u.ID)
			}
			userNameByID[u.ID] = name
		}
	}

	previewRows := make([]previewRow, 0, len(resolvedRows))
	for _, row := range resolvedRows {
		deptName := strings.TrimSpace(deptNameByID[row.DepartmentID])
		if deptName == "" {
			deptName = fmt.Sprintf("部门%d", row.DepartmentID)
		}
		preview := previewRow{
			RowNo:          row.RowNo,
			AssetName:      row.AssetName,
			DepartmentID:   row.DepartmentID,
			DepartmentName: deptName,
			Location:       row.Location,
			Roles:          make([]previewRole, 0, len(row.Roles)),
		}
		for _, r := range row.Roles {
			resolvedDeptName := strings.TrimSpace(deptNameByID[r.ResolvedDepartmentID])
			if resolvedDeptName == "" && r.ResolvedDepartmentID > 0 {
				resolvedDeptName = fmt.Sprintf("部门%d", r.ResolvedDepartmentID)
			}
			users := make([]previewRoleUser, 0, len(r.UserIDs))
			for _, uid := range r.UserIDs {
				if uid <= 0 {
					continue
				}
				users = append(users, previewRoleUser{ID: uid, Name: userNameByID[uid]})
			}
			preview.Roles = append(preview.Roles, previewRole{
				Role:                 r.Role,
				RoleName:             r.RoleName,
				ResolvedDepartmentID: r.ResolvedDepartmentID,
				ResolvedDepartment:   resolvedDeptName,
				ResolvedLocation:     r.ResolvedLocation,
				Users:                users,
			})
		}
		previewRows = append(previewRows, preview)
	}

	if req.DryRun {
		util.Success(c, gin.H{
			"check_rows": previewRows,
		})
		return
	}

	userID := middleware.GetCurrentUserID(c)
	hasFixedAsset := false
	hasGeneralAsset := false
	hasLowValueAsset := false
	for _, item := range req.AssetList {
		isGeneral := item.IsFixedAsset != nil && !*item.IsFixedAsset
		if isGeneral {
			hasGeneralAsset = true
		} else if model.IsFixedAssetPrice(item.Price) {
			hasFixedAsset = true
		} else {
			// 已通过入口校验，此处为 1000 ≤ 单价 < 4000 的 IT/研发低值资产
			hasLowValueAsset = true
		}
	}
	if hasFixedAsset {
		if err := model.EnsureWorkflowTemplateEnabled(model.AssetTypeIT, model.BusinessTypePurchaseEntry); err != nil {
			util.BadRequest(c, err.Error())
			return
		}
	}
	if hasGeneralAsset {
		if err := model.EnsureWorkflowTemplateEnabled(model.AssetTypeIT, model.BusinessTypePurchaseEntryGeneral); err != nil {
			util.BadRequest(c, err.Error())
			return
		}
	}
	if hasLowValueAsset {
		if err := model.EnsureWorkflowTemplateEnabled(model.AssetTypeIT, model.BusinessTypePurchaseEntryLowValue); err != nil {
			util.BadRequest(c, err.Error())
			return
		}
	}

	// 保存供应商信息，便于后续自动补全
	if _, err := model.UpsertSupplier(req.Supplier, req.SupplierAddress, req.SupplierContact, req.SupplierPhone, userID); err != nil {
		util.InternalError(c, "保存供应商失败: "+err.Error())
		return
	}

	// 每条资产按数量拆分为独立流程，避免不同处理人被合并到同一个待办中
	var initiator model.User
	model.DB.Select("id", "username", "real_name").First(&initiator, userID)
	initiatorName := strings.TrimSpace(initiator.RealName)
	if initiatorName == "" {
		initiatorName = strings.TrimSpace(initiator.Username)
	}
	if initiatorName == "" {
		initiatorName = fmt.Sprintf("%d", userID)
	}
	// 按部门+资产类型分组，每组创建独立的工作流
	// flowKind: fixed=固定（含财务建卡）/ low=低值（无财务）/ general=通用
	type assetTypeGroup struct {
		DepartmentID int64
		Location     string
		IsGeneral    bool
		FlowKind     string
		AssetList    []map[string]interface{}
	}
	assetGroups := make(map[string]*assetTypeGroup)
	for _, item := range req.AssetList {
		isGeneral := item.IsFixedAsset != nil && !*item.IsFixedAsset
		flowKind := "fixed"
		if isGeneral {
			flowKind = "general"
		} else if !model.IsFixedAssetPrice(item.Price) {
			flowKind = "low"
		}
		location := strings.TrimSpace(item.Location)
		groupKey := fmt.Sprintf("%d:%s:%s", item.DepartmentID, strings.ToLower(location), flowKind)
		if _, exists := assetGroups[groupKey]; !exists {
			assetGroups[groupKey] = &assetTypeGroup{
				DepartmentID: item.DepartmentID,
				Location:     location,
				IsGeneral:    isGeneral,
				FlowKind:     flowKind,
				AssetList:    make([]map[string]interface{}, 0),
			}
		}
		itemMap := map[string]interface{}{
			"department_id":       item.DepartmentID,
			"location":            location,
			"category":            item.Category,
			"name":                item.Name,
			"quantity":            item.Quantity,
			"price":               item.Price,
			"purchase_request_no": item.PurchaseRequestNo,
			"warranty_years":      item.WarrantyYears,
			"remark":              item.Remark,
			"is_fixed_asset":      !isGeneral,
			"brand":               item.Brand,
			"model":               item.Model,
		}
		assetGroups[groupKey].AssetList = append(assetGroups[groupKey].AssetList, itemMap)
	}
	// 为每个分组创建独立的工作流
	createdWorkflows := make([]model.WorkflowInstance, 0, len(assetGroups))
	batchID := strconv.FormatInt(util.GenerateID(), 10) // 同一次采购提交的批次ID
	if err := model.DB.Transaction(func(tx *gorm.DB) error {
		for _, group := range assetGroups {
			workflowID, err := model.GenerateWorkflowID(tx)
			if err != nil {
				return err
			}
			businessType := model.BusinessTypePurchaseEntry
			groupTotalSteps := 4
			switch group.FlowKind {
			case "general":
				// 通用资产使用独立的通用资产采购流程，仅4步（无财务建卡）
				businessType = model.BusinessTypePurchaseEntryGeneral
			case "low":
				// IT/研发低值资产（1000 ≤ 单价 < 4000）：4步，无财务建卡
				businessType = model.BusinessTypePurchaseEntryLowValue
			}
			deptIDs := []int64{group.DepartmentID}
			workflow := model.WorkflowInstance{
				ID:           workflowID,
				AssetType:    model.AssetTypeIT,
				BusinessType: businessType,
				CurrentStep:  1,
				TotalSteps:   groupTotalSteps,
				Status:       model.WorkflowStatusPending,
				InitiatorID:  userID,
				BatchID:      batchID,
				FormData: model.FormData{
					"contract_name":       req.ContractName,
					"contract_no":         req.ContractNo,
					"supplier":            req.Supplier,
					"supplier_address":    req.SupplierAddress,
					"supplier_contact":    req.SupplierContact,
					"supplier_phone":      req.SupplierPhone,
					"check_appearance":    req.CheckAppearance,
					"check_attachment":    req.CheckAttachment,
					"check_config":        req.CheckConfig,
					"check_safety":        req.CheckSafety,
					"check_aftersale":     req.CheckAftersale,
					"check_function":      req.CheckFunction,
					"check_performance":   req.CheckPerformance,
					"check_compatibility": req.CheckCompatibility,
					"check_other":         req.CheckOther,
					"department_ids":      deptIDs,
					"department_id":       group.DepartmentID,
					"location":            group.Location,
					"pending_location":    group.Location,
					"asset_list":          group.AssetList,
				},
			}
			if err := model.ApplyWorkflowTemplateToNewInstance(&workflow); err != nil {
				return err
			}
			if err := tx.Create(&workflow).Error; err != nil {
				return err
			}

			now := time.Now()
			initialRole := workflow.GetStepRole(1)
			if strings.TrimSpace(initialRole) == "" {
				initialRole = model.RolePurchase
			}
			step := model.WorkflowStep{
				ID:         util.GenerateID(),
				InstanceID: workflow.ID,
				StepNo:     1,
				Role:       initialRole,
				HandlerID:  &userID,
				Action:     model.StepActionApprove,
				Comment:    "提交采购入库申请",
				FormData:   cloneFormData(workflow.FormData),
				HandledAt:  &now,
			}
			if err := tx.Create(&step).Error; err != nil {
				return err
			}

			nextStep := 2
			model.SetWorkflowCurrentStep(&workflow, nextStep)
			if err := tx.Save(&workflow).Error; err != nil {
				return err
			}
			createdWorkflows = append(createdWorkflows, workflow)
		}
		return nil
	}); err != nil {
		util.InternalError(c, "创建工作流失败: "+err.Error())
		return
	}

	createdWorkflowIDs := make([]string, 0, len(createdWorkflows))
	for _, workflow := range createdWorkflows {
		createdWorkflowIDs = append(createdWorkflowIDs, workflow.ID)

		// 计算资产总数量
		totalAssetCount := 0
		if assetList, ok := workflow.FormData["asset_list"].([]map[string]interface{}); ok {
			for _, item := range assetList {
				if qty, ok := item["quantity"].(int); ok {
					totalAssetCount += qty
				} else {
					qty := formDataFloat64(item, "quantity")
					if qty > 0 {
						totalAssetCount += int(qty)
					}
				}
			}
		}

		LogOperationWithDetail(
			c,
			model.OpTypeWorkflowCreate,
			"workflow",
			workflow.ID,
			fmt.Sprintf("流程#%s", workflow.DisplayNo()),
			fmt.Sprintf("创建采购入库申请（流程#%s），申请人：%s，合同号：%s，供应商：%s，资产数量：%d", workflow.DisplayNo(), initiatorName, req.ContractNo, req.Supplier, totalAssetCount),
			gin.H{
				"workflow_id":           workflow.ID,
				"business_type":         workflow.BusinessType,
				"department_ids":        workflow.FormData["department_ids"],
				"initiator_id":          workflow.InitiatorID,
				"initiator":             gin.H{"id": initiator.ID, "username": initiator.Username, "real_name": initiator.RealName},
				"contract_no":           req.ContractNo,
				"supplier":              req.Supplier,
				"asset_list":            workflow.FormData["asset_list"],
				"asset_list_item_count": len(req.AssetList),
				"total_asset_count":     totalAssetCount,
			},
		)
		service.EnqueueNotify(func() {
			if notifier := service.GetTodoNotifier(); notifier != nil {
				notifier.NotifyWorkflowAssigned(context.Background(), workflow.ID)
			}
		})
	}

	util.SuccessWithMessage(c, fmt.Sprintf("采购入库申请已提交，共创建%d条流程，包含%d个资产项", len(createdWorkflows), len(req.AssetList)), gin.H{
		"count":        len(createdWorkflows),
		"workflow_ids": createdWorkflowIDs,
		"workflows":    createdWorkflows,
	})
}

type HandleStepRequest struct {
	Action   string                 `json:"action" binding:"required"` // approve/reject
	Comment  string                 `json:"comment"`
	FormData map[string]interface{} `json:"form_data"`
}

func respondWorkflowActionError(c *gin.Context, err error, fallback string) {
	var actionErr *service.AIError
	if !errors.As(err, &actionErr) {
		util.InternalError(c, fallback)
		return
	}
	message := fallback
	if actionErr.Cause != nil && actionErr.Code != service.AIErrorCodeDependencyBadGateway && actionErr.Code != service.AIErrorCodeDependencyTimeout {
		message = actionErr.Cause.Error()
	}
	switch actionErr.Code {
	case service.AIErrorCodeUnauthenticated:
		util.Unauthorized(c, "请先登录")
	case service.AIErrorCodeForbidden:
		util.Forbidden(c, message)
	case service.AIErrorCodeNotFound:
		util.NotFound(c, "工作流不存在")
	case service.AIErrorCodeInvalidArgument, service.AIErrorCodeClarification, service.AIErrorCodeConflict, service.AIErrorCodeGone:
		util.BadRequest(c, message)
	default:
		util.InternalError(c, fallback)
	}
}

type WithdrawWorkflowRequest struct {
	Comment string `json:"comment"`
}

func workflowStepActionTime(step *model.WorkflowStep) time.Time {
	if step == nil {
		return time.Time{}
	}
	if step.HandledAt != nil {
		return *step.HandledAt
	}
	return step.CreatedAt
}

func isWorkflowStepAfter(a, b *model.WorkflowStep) bool {
	if a == nil {
		return false
	}
	if b == nil {
		return true
	}
	aTime := workflowStepActionTime(a)
	bTime := workflowStepActionTime(b)
	if !aTime.Equal(bTime) {
		return aTime.After(bTime)
	}
	return a.ID > b.ID
}

func findLatestHandledWorkflowStep(workflow *model.WorkflowInstance) *model.WorkflowStep {
	if workflow == nil || len(workflow.Steps) == 0 {
		return nil
	}
	var latest *model.WorkflowStep
	for i := range workflow.Steps {
		step := &workflow.Steps[i]
		if strings.TrimSpace(step.Action) == "" {
			continue
		}
		if latest == nil || isWorkflowStepAfter(step, latest) {
			latest = step
		}
	}
	return latest
}

// findInitiatorSubmitStep 查找发起人的第 1 步提交记录（撤回后回退到该步骤重新编辑）
func findInitiatorSubmitStep(workflow *model.WorkflowInstance) *model.WorkflowStep {
	if workflow == nil || len(workflow.Steps) == 0 {
		return nil
	}
	for i := range workflow.Steps {
		step := &workflow.Steps[i]
		if step.StepNo != 1 {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(step.Action), model.StepActionApprove) {
			continue
		}
		if step.HandlerID != nil && *step.HandlerID == workflow.InitiatorID {
			return step
		}
	}
	return nil
}

// workflowHasCreatedAssets 判断流程是否已产生下游资产（资产接收后不可再回退编辑）
func workflowHasCreatedAssets(workflow *model.WorkflowInstance) bool {
	if workflow == nil {
		return false
	}
	if workflow.BusinessID > 0 {
		return true
	}
	ensureWorkflowFormDataLoaded(workflow)
	raw, ok := workflow.FormData["created_asset_ids"]
	if !ok {
		return false
	}
	switch values := raw.(type) {
	case []string:
		return len(values) > 0
	case []interface{}:
		return len(values) > 0
	case []int64:
		return len(values) > 0
	}
	return false
}

func resolveWorkflowWithdrawMode(workflow *model.WorkflowInstance, userID int64, roles []string) (string, *model.WorkflowStep) {
	if workflow == nil || userID <= 0 {
		return "", nil
	}
	if workflow.Status != model.WorkflowStatusPending {
		return "", nil
	}
	if workflow.InitiatorID == userID {
		// 发起人撤回：单据尚未产生下游资产（未接收/未建档）时回退到第 1 步，
		// 回到发起人待办供修改后重新提交；已产生下游资产则维持终止（作废）。
		if stepOne := findInitiatorSubmitStep(workflow); stepOne != nil && !workflowHasCreatedAssets(workflow) {
			return "rollback", stepOne
		}
		return "terminate", nil
	}
	latestStep := findLatestHandledWorkflowStep(workflow)
	if latestStep != nil &&
		latestStep.HandlerID != nil &&
		*latestStep.HandlerID == userID &&
		strings.EqualFold(strings.TrimSpace(latestStep.Action), model.StepActionApprove) &&
		latestStep.StepNo > 0 &&
		workflow.CurrentStep == latestStep.StepNo+1 {
		return "rollback", latestStep
	}
	if containsRole(roles, model.RoleAdmin) {
		return "terminate", nil
	}
	return "", nil
}

// WithdrawWorkflow 流程撤回
func (h *WorkflowHandler) WithdrawWorkflow(c *gin.Context) {
	id := c.Param("id")
	userID := middleware.GetCurrentUserID(c)
	role := middleware.GetCurrentRole(c)
	roles := middleware.GetCurrentRoles(c)

	var req WithdrawWorkflowRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		util.BadRequest(c, "参数错误: "+err.Error())
		return
	}

	var workflow model.WorkflowInstance
	if err := model.DB.
		Preload("Steps", func(db *gorm.DB) *gorm.DB {
			return db.Order("handled_at ASC").Order("created_at ASC").Order("id ASC")
		}).
		Where("id = ?", id).
		First(&workflow).Error; err != nil {
		util.NotFound(c, "工作流不存在")
		return
	}
	if workflow.Status != model.WorkflowStatusPending {
		util.BadRequest(c, "该工作流已结束")
		return
	}

	withdrawMode, rollbackStep := resolveWorkflowWithdrawMode(&workflow, userID, roles)
	if withdrawMode == "" {
		util.Forbidden(c, "无权限撤回该流程")
		return
	}
	if withdrawMode == "rollback" && (rollbackStep == nil || rollbackStep.StepNo <= 0) {
		util.BadRequest(c, "当前流程不可撤回到待处理")
		return
	}

	var operator model.User
	_ = model.DB.Select("id", "username", "real_name").First(&operator, userID).Error
	operatorName := strings.TrimSpace(operator.RealName)
	if operatorName == "" {
		operatorName = strings.TrimSpace(operator.Username)
	}
	if operatorName == "" {
		operatorName = fmt.Sprintf("%d", userID)
	}

	withdrawReason := strings.TrimSpace(req.Comment)
	stepComment := fmt.Sprintf("流程由%s撤回", operatorName)
	if withdrawReason != "" {
		stepComment = fmt.Sprintf("%s；说明：%s", stepComment, withdrawReason)
	}

	now := time.Now()
	handlerRole := strings.TrimSpace(role)
	if handlerRole == "" {
		handlerRole = model.RoleEmployee
	}
	stepNo := workflow.CurrentStep
	if withdrawMode == "rollback" && rollbackStep != nil && rollbackStep.StepNo > 0 {
		stepNo = rollbackStep.StepNo
	}
	step := model.WorkflowStep{
		ID:         util.GenerateID(),
		InstanceID: workflow.ID,
		StepNo:     stepNo,
		Role:       handlerRole,
		HandlerID:  &userID,
		Action:     model.StepActionWithdraw,
		Comment:    stepComment,
		HandledAt:  &now,
	}

	if workflow.FormData == nil {
		workflow.FormData = model.FormData{}
	}
	workflow.FormData["withdraw_by_user_id"] = userID
	workflow.FormData["withdraw_by_user_name"] = operatorName
	workflow.FormData["withdraw_reason"] = withdrawReason
	workflow.FormData["withdraw_mode"] = withdrawMode
	workflow.FormData["withdraw_at"] = now.Format(time.RFC3339)
	if withdrawMode == "rollback" {
		workflow.CurrentStep = rollbackStep.StepNo
		workflow.CurrentRole = strings.TrimSpace(workflow.GetStepRole(workflow.CurrentStep))
		if workflow.CurrentRole == "" {
			workflow.CurrentRole = strings.TrimSpace(rollbackStep.Role)
		}
		workflow.Status = model.WorkflowStatusPending
		workflow.FormData["withdraw_rollback_step_no"] = rollbackStep.StepNo
	} else {
		workflow.Status = model.WorkflowStatusCompleted
		workflow.CurrentRole = ""
	}

	if err := model.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&step).Error; err != nil {
			return fmt.Errorf("记录撤回步骤失败: %w", err)
		}
		if err := tx.Save(&workflow).Error; err != nil {
			return fmt.Errorf("更新流程状态失败: %w", err)
		}
		if withdrawMode == "terminate" {
			if err := service.FinalizeTerminatedWorkflowWithTx(tx, &workflow); err != nil {
				return fmt.Errorf("终止流程关联业务失败: %w", err)
			}
		}
		return nil
	}); err != nil {
		util.InternalError(c, "撤回操作失败: "+err.Error())
		return
	}

	LogOperationWithDetail(
		c,
		model.OpTypeWorkflowHandle,
		"workflow",
		workflow.ID,
		fmt.Sprintf("流程#%s", workflow.DisplayNo()),
		fmt.Sprintf("撤回工作流（流程#%s），模式：%s，当前步骤%d，撤回人：%s，备注：%s", workflow.DisplayNo(), withdrawMode, workflow.CurrentStep, operatorName, stepComment),
		gin.H{
			"workflow_id":      workflow.ID,
			"business_type":    workflow.BusinessType,
			"action":           model.StepActionWithdraw,
			"step_no":          stepNo,
			"role":             role,
			"comment":          stepComment,
			"operator_id":      userID,
			"operator_name":    operatorName,
			"withdraw_reason":  withdrawReason,
			"withdraw_mode":    withdrawMode,
			"workflow_status":  workflow.Status,
			"workflow_updated": workflow.UpdatedAt,
		},
	)

	if withdrawMode == "rollback" {
		util.SuccessWithMessage(c, "流程已撤回到待处理，可继续处理", workflow)
		return
	}
	util.SuccessWithMessage(c, "流程已撤回，需重新发起", workflow)
}

// HandleStep 处理工作流步骤。
func (h *WorkflowHandler) HandleStep(c *gin.Context) {
	actor, err := resolveAssetActionActor(c)
	if err != nil {
		respondWorkflowActionError(c, err, "加载流程处理人信息失败")
		return
	}
	actionService := service.NewWorkflowActionService(model.DB)
	if operationErr := actionService.AuthorizeTrustedHTTP(c.Request.Context(), actor, c.Param("id")); operationErr != nil {
		respondWorkflowActionError(c, operationErr, "处理工作流失败")
		return
	}
	var req HandleStepRequest
	if operationErr := c.ShouldBindJSON(&req); operationErr != nil {
		util.BadRequest(c, "参数错误: "+operationErr.Error())
		return
	}
	result, err := actionService.HandleTrustedHTTP(c.Request.Context(), actor, service.WorkflowActionInput{
		WorkflowID: c.Param("id"), Action: req.Action, Comment: req.Comment,
		FormData: model.FormData(req.FormData),
	})
	if err != nil {
		respondWorkflowActionError(c, err, "处理工作流失败")
		return
	}
	var workflow model.WorkflowInstance
	if err := model.DB.First(&workflow, "id = ?", result.WorkflowID).Error; err != nil {
		util.InternalError(c, "加载工作流处理结果失败")
		return
	}
	message := "已提交，等待下一步处理"
	data := any(workflow)
	if req.Action == model.StepActionReject && workflow.BusinessType == model.BusinessTypeAssetReceive && result.Status == model.WorkflowStatusPending && result.CurrentStep == 2 {
		message = "已退回责任人重新确认领用"
	} else if req.Action == model.StepActionReject {
		message = "已拒绝"
	} else if workflow.BusinessType == model.BusinessTypeAssetReceive && result.Status == model.WorkflowStatusPending && result.CurrentStep == 3 {
		message = "修正信息已提交，等待分配人复核"
	} else if workflow.BusinessType == model.BusinessTypePurchaseEntry && result.Status == model.WorkflowStatusPending && result.CurrentStep == 3 {
		message = "资产已创建（闲置状态），等待IT分配"
		data = buildPurchaseEntryStep2ResponseData(&workflow)
	} else if workflow.BusinessType == model.BusinessTypePurchaseEntryLowValue && result.Status == model.WorkflowStatusPending && result.CurrentStep == 3 {
		message = "低值资产已创建（闲置状态），等待IT确认"
		data = buildPurchaseEntryStep2ResponseData(&workflow)
	} else if workflow.BusinessType == model.BusinessTypePurchaseEntryGeneral && result.Status == model.WorkflowStatusPending && result.CurrentStep == 3 {
		message = "资产接收已确认，等待IT确认"
	} else if model.IsPurchaseEntryBusinessType(workflow.BusinessType) && result.Status == model.WorkflowStatusPending && result.CurrentStep == 4 {
		message = "资产已入库（闲置状态），等待采购填写报销单"
	} else if workflow.BusinessType == model.BusinessTypePurchaseEntryGeneral && result.Status == model.WorkflowStatusPending && result.CurrentStep == 4 {
		message = "通用资产已入库，等待采购填写报销单"
	} else if result.Status == model.WorkflowStatusCompleted {
		message = "流程已完成，财务信息已更新"
	}
	util.SuccessWithMessage(c, message, data)
}

func buildPurchaseEntryStep2ResponseData(workflow *model.WorkflowInstance) gin.H {
	ids := []string{}
	if workflow != nil {
		if stored, ok := workflow.FormData["created_asset_ids"].([]string); ok {
			ids = append(ids, stored...)
		} else {
			for _, id := range toInt64Slice(workflow.FormData["created_asset_ids"]) {
				ids = append(ids, strconv.FormatInt(id, 10))
			}
		}
	}
	return gin.H{
		"workflow":          workflow,
		"created_asset_ids": ids,
	}
}

func (h *WorkflowHandler) GetWorkflow(c *gin.Context) {
	id := c.Param("id")

	var workflow model.WorkflowInstance
	if err := model.DB.Preload("Initiator").Preload("Steps").Preload("Steps.Handler").Where("id = ?", id).First(&workflow).Error; err != nil {
		util.NotFound(c, "工作流不存在")
		return
	}
	if !canAccessWorkflowForCurrentUser(c, &workflow) {
		util.Forbidden(c, "无权限查看此流程")
		return
	}

	if workflow.FormData == nil {
		workflow.FormData = model.FormData{}
	}

	createdAssetIDs := toInt64Slice(workflow.FormData["created_asset_ids"])
	if len(createdAssetIDs) > 0 {
		var assets []model.ITAsset
		if err := model.DB.Where("id IN ?", createdAssetIDs).Find(&assets).Error; err == nil && len(assets) > 0 {
			assetByID := make(map[int64]model.ITAsset, len(assets))
			for _, asset := range assets {
				assetByID[asset.ID] = asset
			}

			orderedAssets := make([]model.ITAsset, len(createdAssetIDs))
			var firstAsset *model.ITAsset
			for i, id := range createdAssetIDs {
				if asset, ok := assetByID[id]; ok {
					orderedAssets[i] = asset
					if firstAsset == nil {
						first := asset
						firstAsset = &first
					}
				}
			}

			if firstAsset != nil {
				first := *firstAsset
				workflow.FormData["asset_name"] = first.Name
				workflow.FormData["asset_category"] = first.Category
				workflow.FormData["asset_brand"] = first.Brand
				workflow.FormData["asset_model"] = first.Model
				workflow.FormData["asset_sn"] = first.SN

				assetList, ok := workflow.FormData["asset_list"].([]interface{})
				if ok && len(assetList) > 0 && len(assetList) == len(orderedAssets) {
					for i := 0; i < len(assetList); i++ {
						row, rowOK := assetList[i].(map[string]interface{})
						if !rowOK || row == nil {
							continue
						}
						asset := orderedAssets[i]
						if asset.ID <= 0 {
							continue
						}
						row["name"] = asset.Name
						row["category"] = asset.Category
						row["brand"] = asset.Brand
						row["model"] = asset.Model
						row["sn"] = asset.SN
						location := strings.TrimSpace(asset.PendingLocation)
						if location == "" {
							location = strings.TrimSpace(asset.Location)
						}
						if location != "" {
							row["location"] = location
						}
					}
					workflow.FormData["asset_list"] = assetList
				}

				projectCurrentAssetsIntoWorkflowFormData(workflow.FormData, orderedAssets)
			}
		}
	}

	// 资产领用流程：在返回前补齐资产基础信息，便于前端无需额外输入
	if workflow.BusinessType == model.BusinessTypeAssetReceive && workflow.BusinessID > 0 {
		var asset model.ITAsset
		if err := model.DB.First(&asset, workflow.BusinessID).Error; err == nil {
			setField := func(key string, value interface{}) {
				workflow.FormData[key] = value
			}

			setField("asset_id", asset.ID)
			setField("asset_no", asset.AssetNo)
			setField("asset_name", asset.Name)
			setField("asset_model", asset.Model)
			setField("asset_brand", asset.Brand)
			setField("asset_sn", asset.SN)
			setField("asset_category", asset.Category)
			location := asset.PendingLocation
			if strings.TrimSpace(location) == "" {
				location = asset.Location
			}
			setField("asset_location", location)

			if asset.PendingUserID != nil {
				setField("pending_user_id", *asset.PendingUserID)
			}
			if asset.PendingDepartmentID != nil {
				setField("pending_department", *asset.PendingDepartmentID)
			}

			assetList, ok := workflow.FormData["asset_list"].([]interface{})
			if !ok || len(assetList) == 0 {
				workflow.FormData["asset_list"] = []map[string]interface{}{
					{
						"name":     asset.Name,
						"category": asset.Category,
						"quantity": 1,
						"price":    asset.PurchasePrice,
						"brand":    asset.Brand,
						"model":    asset.Model,
						"sn":       asset.SN,
						"location": location,
					},
				}
			}
		}
	}

	util.Success(c, workflow)
}

// GetMyAssetFlows 获取当前用户的资产流转历史
// 员工：查看分配给自己的和自己归还的
// 资产管理员/IT工程师：查看自己操作的分配和归还确认
func (h *WorkflowHandler) GetMyAssetFlows(c *gin.Context) {
	userID := middleware.GetCurrentUserID(c)
	if userID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}

	role := middleware.GetCurrentRole(c)
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	status := c.DefaultQuery("status", "completed") // completed 已完成的流转

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	var query *gorm.DB

	// 根据角色决定查询条件
	if role == model.RoleAssetAdmin || role == model.RoleITEngineer || role == model.RoleAdmin {
		// 资产管理员/IT工程师/管理员：查看自己操作的分配和归还
		query = model.DB.Model(&model.ITAssetFlow{}).
			Where("operator_id = ? AND flow_type IN ?", userID, []string{model.ITFlowTypeOutbound, model.ITFlowTypeReturn, model.ITFlowTypeReturn})
	} else {
		// 员工：查看分配给自己的和自己归还的
		query = model.DB.Model(&model.ITAssetFlow{}).
			Where("(to_user_id = ? AND flow_type IN ?) OR (from_user_id = ? AND flow_type IN ?)",
				userID, []string{model.ITFlowTypeOutbound, model.ITFlowTypeOutbound},
				userID, []string{model.ITFlowTypeReturn, model.ITFlowTypeReturn})
	}

	// 只显示已完成的（排除待接受状态的分配）
	if status == "completed" {
		// 仅显示已完成动作：优先使用明确类型（accept/return_confirm），并兼容历史记录（allocate/return + reason 含确认）
		query = query.Where(
			"flow_type IN ? OR (flow_type = ? AND reason LIKE ?) OR (flow_type = ? AND reason LIKE ?)",
			[]string{model.ITFlowTypeOutbound, model.ITFlowTypeReturn},
			model.ITFlowTypeOutbound, "%确认%",
			model.ITFlowTypeReturn, "%确认%",
		)
	}

	var total int64
	query.Count(&total)

	var flows []model.ITAssetFlow
	query.Preload("Asset").Preload("FromUser").Preload("ToUser").Preload("Operator").
		Offset((page - 1) * pageSize).Limit(pageSize).
		Order("created_at DESC").Find(&flows)

	// 构建响应
	type FlowResponse struct {
		ID        int64  `json:"id,string"`
		FlowType  string `json:"flow_type"`
		TypeName  string `json:"type_name"`
		AssetNo   string `json:"asset_no"`
		AssetName string `json:"asset_name"`
		FromUser  string `json:"from_user"`
		ToUser    string `json:"to_user"`
		Operator  string `json:"operator"`
		Reason    string `json:"reason"`
		Remark    string `json:"remark"`
		CreatedAt string `json:"created_at"`
	}

	response := make([]FlowResponse, len(flows))
	for i, f := range flows {
		assetNo := "-"
		assetName := "-"
		if f.Asset != nil {
			assetNo = f.Asset.AssetNo
			assetName = f.Asset.Name
		}
		fromUser := "-"
		if f.FromUser != nil {
			fromUser = f.FromUser.RealName
		}
		toUser := "-"
		if f.ToUser != nil {
			toUser = f.ToUser.RealName
		}
		operator := "-"
		if f.Operator != nil {
			operator = f.Operator.RealName
		}
		response[i] = FlowResponse{
			ID:        f.ID,
			FlowType:  f.FlowType,
			TypeName:  f.GetFlowTypeName(),
			AssetNo:   assetNo,
			AssetName: assetName,
			FromUser:  fromUser,
			ToUser:    toUser,
			Operator:  operator,
			Reason:    f.Reason,
			Remark:    f.Remark,
			CreatedAt: f.CreatedAt.Format("2006-01-02 15:04:05"),
		}
	}

	util.SuccessPage(c, response, total, page, pageSize)
}

func formatDate(date *time.Time) string {
	if date == nil {
		return ""
	}
	return date.Format("2006-01-02")
}
