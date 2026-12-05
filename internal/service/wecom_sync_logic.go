package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"

	pkglogger "ITAssetPro/internal/pkg/logger"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// WeComSyncResult 同步结果
type WeComSyncResult struct {
	DepartmentIDs []int    `json:"department_ids"`
	Synced        int      `json:"synced"`
	Updated       int      `json:"updated"`
	Skipped       int      `json:"skipped"`
	Deleted       int      `json:"deleted"`     // 离职删除
	Inactivated   int      `json:"inactivated"` // 已弃用，保留以兼容旧 JSON 调用方；当前策略是"有设备即保留 active"
	Restored      int      `json:"restored"`    // 重新同步已软删除用户
	Errors        []string `json:"errors,omitempty"`
}

type weComDirectoryClient interface {
	GetDepartmentList(int) (*util.DepartmentListResponse, error)
	GetDepartmentDetailList(int) (*util.UserDetailListResponse, error)
}

var weComUserSyncMu sync.Mutex

// SyncWeComUsersDirect 直接同步企业微信成员（供定时任务与接口复用）
func SyncWeComUsersDirect(departmentID int, includeChildren bool, defaultRole, defaultStatus string) (*WeComSyncResult, error) {
	if departmentID <= 0 {
		return nil, fmt.Errorf("invalid department id")
	}

	client, err := util.GetDefaultWeChatClient()
	if err != nil {
		return nil, err
	}
	return syncWeComUsersWithClient(client, departmentID, includeChildren, defaultRole, defaultStatus)
}

func syncWeComUsersWithClient(client weComDirectoryClient, departmentID int, includeChildren bool, defaultRole, defaultStatus string) (*WeComSyncResult, error) {
	// 定时、手动和单部门同步共享顺序，防止旧结果覆盖较新的在职或部门信息。
	weComUserSyncMu.Lock()
	defer weComUserSyncMu.Unlock()

	// 以本轮拉取前的本地名单为基准，避免将同步期间才导入的成员当作缺失。
	var previousBindings []model.WxUser
	if err := model.DB.Find(&previousBindings).Error; err != nil {
		return nil, err
	}
	deptResp, err := client.GetDepartmentList(departmentID)
	if err != nil {
		return nil, err
	}
	if deptResp == nil || deptResp.Department == nil {
		return nil, fmt.Errorf("企微部门列表响应不完整，未判断员工离职")
	}
	completeCompanyRead := departmentID == 1 && includeChildren
	hasRoot := false
	for _, department := range deptResp.Department {
		if department.ID <= 0 {
			return nil, fmt.Errorf("企微部门数据缺少有效ID，未判断员工离职")
		}
		if department.ID == 1 {
			hasRoot = true
		}
	}
	if completeCompanyRead && !hasRoot {
		return nil, fmt.Errorf("全量通讯录缺少企业根部门，未判断员工离职")
	}

	departmentIDs := []int{departmentID}
	if includeChildren {
		departmentIDs = collectWeComDepartmentIDs(deptResp.Department, departmentID)
	}
	if len(departmentIDs) == 0 {
		departmentIDs = []int{departmentID}
	}

	// 同步企微部门结构到参考表（不影响本地 departments 表）
	syncWxDepartmentReference(deptResp.Department)

	role := strings.TrimSpace(defaultRole)
	if role == "" {
		role = model.RoleEmployee
	}
	status := strings.TrimSpace(defaultStatus)
	if status == "" {
		status = model.UserStatusActive
	}

	result := &WeComSyncResult{DepartmentIDs: departmentIDs}
	processedUsers := make(map[string]struct{})
	// 记录本次同步中企微仍然活跃/存在的用户名，用于后续检测离职
	activeWxUserIDs := make(map[string]bool)
	departedWxUserIDs := make(map[string]bool)
	failedSync := func(syncErr error) (*WeComSyncResult, error) {
		// 同步中断时只保存已明确的状态，不以未完成的部门列表判断离职。
		deleted, inactivated, employmentErr := syncWeComDepartures(activeWxUserIDs, departedWxUserIDs, false, previousBindings)
		result.Deleted = deleted
		result.Inactivated = inactivated
		return result, errors.Join(syncErr, employmentErr)
	}

	for _, id := range departmentIDs {
		memberResp, memberErr := client.GetDepartmentDetailList(id)
		if memberErr != nil {
			return failedSync(fmt.Errorf("获取部门(%d)成员失败: %w", id, memberErr))
		}
		if memberResp == nil || memberResp.UserList == nil {
			return failedSync(fmt.Errorf("部门(%d)成员响应不完整，未判断缺失员工离职", id))
		}

		for _, member := range memberResp.UserList {
			username := strings.ToLower(strings.TrimSpace(member.UserID))
			if username == "" {
				result.Skipped++
				return failedSync(fmt.Errorf("部门(%d)成员缺少 userid，未判断缺失员工离职", id))
			}

			// 退出成员可能仍由部门接口返回，不能据此清除离职标记或恢复账号。
			// 同一成员跨部门重复返回时，明确退出优先于较早的在职响应。
			if member.Status == 5 {
				departedWxUserIDs[username] = true
				delete(activeWxUserIDs, username)
				if _, exists := processedUsers[username]; !exists {
					result.Skipped++
				}
				processedUsers[username] = struct{}{}
				continue
			}

			if _, exists := processedUsers[username]; exists {
				continue
			}

			// 记录活跃用户
			activeWxUserIDs[username] = true

			// 将明确的主部门放在首位，其他部门继续保留为成员关联。
			member.Department = weComMemberDepartmentIDs(member)
			var wxDeptID *int
			var wxDeptName string
			var wxDeptIDsJSON string
			if len(member.Department) > 0 {
				wxDeptID = &member.Department[0]
				wxDeptName = resolveWxDeptName(*wxDeptID, deptResp.Department)
				rawJSON, _ := json.Marshal(member.Department)
				wxDeptIDsJSON = string(rawJSON)
			}

			user, action, syncErr := syncWeComMemberUser(member, username, wxDeptID, wxDeptName, wxDeptIDsJSON, role, status)
			if syncErr != nil {
				result.Skipped++
				result.Errors = append(result.Errors, fmt.Sprintf("同步用户(%s)失败: %v", username, syncErr))
				continue
			}
			if mappingErr := autoMapWxDepartmentsToLocal(user.ID, member.Department); mappingErr != nil {
				return failedSync(fmt.Errorf("同步用户(%s)部门失败: %w", username, mappingErr))
			}
			switch action {
			case "created":
				result.Synced++
			case "updated":
				result.Updated++
			case "restored":
				result.Restored++
			default:
				result.Skipped++
			}
			processedUsers[username] = struct{}{}
			if bindingErr := upsertWxUserBinding(user.ID, member.UserID); bindingErr != nil {
				return failedSync(fmt.Errorf("同步用户(%s)企微关联失败: %w", username, bindingErr))
			}
		}
	}

	if len(result.Errors) > 0 {
		return failedSync(fmt.Errorf("部分成员同步失败：%s", strings.Join(result.Errors, "; ")))
	}
	// 全公司全部部门读取成功后，按 userid 与本地企微用户比较新增和离职。
	deleted, inactivated, err := syncWeComDepartures(activeWxUserIDs, departedWxUserIDs, completeCompanyRead, previousBindings)
	result.Deleted = deleted
	result.Inactivated = inactivated
	if err != nil {
		return result, err
	}
	result.Restored += restoreUsersWithActiveAssets()

	return result, nil
}

func weComMemberDepartmentIDs(member util.WeChatDetailUser) []int {
	ids := make([]int, 0, len(member.Department)+1)
	seen := make(map[int]bool, len(member.Department)+1)
	for _, id := range append([]int{member.MainDepartment}, member.Department...) {
		if id > 0 && !seen[id] {
			ids = append(ids, id)
			seen[id] = true
		}
	}
	return ids
}

func collectWeComDepartmentIDs(departments []util.WeChatDepartment, rootID int) []int {
	seen := make(map[int]struct{})
	var ids []int
	for _, dept := range departments {
		if dept.ID <= 0 {
			continue
		}
		if _, ok := seen[dept.ID]; ok {
			continue
		}
		seen[dept.ID] = struct{}{}
		ids = append(ids, dept.ID)
	}
	if rootID > 0 {
		if _, ok := seen[rootID]; !ok {
			ids = append([]int{rootID}, ids...)
		}
	}
	return ids
}

// syncWxDepartmentReference 将企微部门结构写入参考表 wx_departments
func syncWxDepartmentReference(wecomDepts []util.WeChatDepartment) {
	if len(wecomDepts) == 0 {
		return
	}

	now := time.Now()
	seenWxIDs := make(map[int]bool)

	for _, dept := range wecomDepts {
		if dept.ID <= 0 || dept.Name == "" {
			continue
		}
		seenWxIDs[dept.ID] = true

		var wxDept model.WxDepartment
		err := model.DB.Where("wx_id = ?", dept.ID).First(&wxDept).Error
		if err == nil {
			// 更新
			model.DB.Model(&wxDept).Updates(map[string]interface{}{
				"name":         dept.Name,
				"parent_wx_id": dept.ParentID,
				"order":        dept.Order,
				"synced_at":    now,
			})
		} else {
			// 创建
			model.DB.Create(&model.WxDepartment{
				ID:         util.GenerateID(),
				WxID:       dept.ID,
				Name:       dept.Name,
				ParentWxID: dept.ParentID,
				Order:      dept.Order,
				SyncedAt:   now,
			})
		}
	}

	// 删除不再存在的企微部门
	if len(seenWxIDs) > 0 {
		ids := make([]int, 0, len(seenWxIDs))
		for id := range seenWxIDs {
			ids = append(ids, id)
		}
		model.DB.Where("wx_id NOT IN ?", ids).Delete(&model.WxDepartment{})
	}
}

// resolveWxDeptName 根据企微部门ID解析完整路径名
func resolveWxDeptName(wxDeptID int, wxDepts []util.WeChatDepartment) string {
	deptMap := make(map[int]util.WeChatDepartment)
	for _, d := range wxDepts {
		deptMap[d.ID] = d
	}

	var parts []string
	current := wxDeptID
	maxDepth := 20 // 防止循环
	for maxDepth > 0 {
		maxDepth--
		dept, ok := deptMap[current]
		if !ok {
			break
		}
		parts = append([]string{dept.Name}, parts...)
		if dept.ParentID <= 0 || dept.ParentID == current {
			break
		}
		current = dept.ParentID
	}
	return strings.Join(parts, "/")
}

func syncWeComMemberUser(member util.WeChatDetailUser, username string, wxDeptID *int, wxDeptName string, wxDeptIDsJSON string, role string, status string) (*model.User, string, error) {
	var user model.User
	tx := model.DB.Where("LOWER(username) = ?", username).Limit(1).Find(&user)
	if tx.Error != nil {
		return nil, "", fmt.Errorf("查询用户失败: %w", tx.Error)
	}
	if tx.RowsAffected > 0 {
		if changed := updateUserFromWeComDetail(&user, member, wxDeptID, wxDeptName, wxDeptIDsJSON); changed > 0 {
			return &user, "updated", nil
		}
		return &user, "skipped", nil
	}

	var deletedUser model.User
	tx = model.DB.Unscoped().Where("LOWER(username) = ?", username).Limit(1).Find(&deletedUser)
	if tx.Error != nil {
		return nil, "", fmt.Errorf("查询已删除用户失败: %w", tx.Error)
	}
	if tx.RowsAffected > 0 && deletedUser.DeletedAt.Valid {
		if err := restoreDeletedUserFromWeComDetail(&deletedUser, member, wxDeptID, wxDeptName, wxDeptIDsJSON, role, status); err != nil {
			return nil, "", fmt.Errorf("恢复已删除用户失败: %w", err)
		}
		return &deletedUser, "restored", nil
	}

	// 创建新用户，随后由部门映射设置 DepartmentID；无映射时留待管理员分配。
	user = model.User{
		ID:              util.GenerateID(),
		Username:        username,
		WxUserID:        strings.ToLower(strings.TrimSpace(member.UserID)),
		WxDepartmentID:  wxDeptID,
		WxDeptName:      wxDeptName,
		WxDepartmentIDs: wxDeptIDsJSON,
		RealName:        member.Name,
		Email:           member.Email,
		Phone:           member.Mobile,
		Role:            role,
		Status:          status,
		PasswordHash:    mustHashPassword("Init123!"),
	}
	if err := model.DB.Create(&user).Error; err != nil {
		return nil, "", fmt.Errorf("创建用户失败: %w", err)
	}
	return &user, "created", nil
}

// handleDepartedUsers 处理离职用户
// 对比本次同步中活跃用户与本地已绑定企微的用户，检测离职
func handleDepartedUsers(activeWxUserIDs map[string]bool) (deleted int, inactivated int) {
	// 查找所有有企微绑定的本地用户
	var wxUsers []model.WxUser
	if err := model.DB.Find(&wxUsers).Error; err != nil {
		return 0, 0
	}
	return reconcileWeComEmployment(wxUsers, activeWxUserIDs)
}

func reconcileWeComEmployment(wxUsers []model.WxUser, activeWxUserIDs map[string]bool) (deleted int, inactivated int) {
	for _, wu := range wxUsers {
		if activeWxUserIDs[strings.ToLower(strings.TrimSpace(wu.WxUserID))] {
			model.DB.Model(&model.User{}).Where("id = ? AND wecom_departed_at IS NOT NULL", wu.UserID).Update("wecom_departed_at", nil)
			continue // 仍在企微中活跃
		}

		var user model.User
		if err := model.DB.Where("id = ?", wu.UserID).First(&user).Error; err != nil {
			continue
		}

		// 检查名下资产数量（主表 it_assets + 遗留 assets，活跃 = 非 Disposed 且非 Scrapped）
		assetCount := countActiveAssetsForUser(user.ID)
		if user.WeComDepartedAt == nil {
			now := time.Now()
			if err := model.DB.Model(&user).Update("wecom_departed_at", now).Error; err != nil {
				pkglogger.Error("保存员工离职标记失败", "user_id", user.ID, "err", err)
				continue
			}
		}

		if assetCount == 0 {
			// 无资产，删除用户
			if err := model.DB.Delete(&user).Error; err != nil {
				pkglogger.Error("删除离职用户失败", "username", user.Username, "err", err)
				continue
			}
			model.DB.Where("user_id = ?", user.ID).Delete(&model.WxUser{})
			deleted++
			pkglogger.Info("离职用户已删除（无资产）", "username", user.Username, "real_name", user.RealName)
		} else {
			// 有活跃设备 → 保留账户，且确保 active（规则：账户存活 ⇔ 名下有活跃设备）
			if user.Status != model.UserStatusActive {
				if err := model.DB.Model(&user).Update("status", model.UserStatusActive).Error; err != nil {
					pkglogger.Error("恢复离职用户状态为 active 失败", "user_id", user.ID, "err", err)
				}
			}
			pkglogger.Info("离职用户保留账户（名下有活跃设备）", "user_id", user.ID, "asset_count", assetCount)
		}
	}
	return
}

// countActiveAssetsForUser 统计该用户名下"非处置/非报废"状态的活跃设备数。
// 兼容遗留的 assets 表与主表 it_assets。
func countActiveAssetsForUser(userID int64) int64 {
	var itCount int64
	model.DB.Model(&model.ITAsset{}).
		Where("responsible_user_id = ? AND status NOT IN ?", userID,
			[]string{model.ITAssetStatusDisposed, model.ITAssetStatusScrapped}).
		Count(&itCount)
	var legacyCount int64
	model.DB.Model(&model.Asset{}).
		Where("responsible_user_id = ? AND status NOT IN ?", userID,
			[]string{model.AssetStatusDisposed, model.AssetStatusScrapped}).
		Count(&legacyCount)
	return itCount + legacyCount
}

// restoreUsersWithActiveAssets 恢复被软删除但名下仍有活跃设备的用户。
// 规则：账户存活 ⇔ 名下有活跃设备（含 it_assets 主表与 legacy assets 表）。
// 注意：仅恢复 users 表的 deleted_at 与 status，不动 wx_users 绑定（绑定关系会由后续同步按企微回执重建）。
func restoreUsersWithActiveAssets() (restored int) {
	var deletedUsers []model.User
	if err := model.DB.Unscoped().
		Where("deleted_at IS NOT NULL").
		Find(&deletedUsers).Error; err != nil {
		pkglogger.Error("查询已软删用户失败", "err", err)
		return 0
	}
	for _, u := range deletedUsers {
		if countActiveAssetsForUser(u.ID) == 0 {
			continue
		}
		// 必须使用 Unscoped + map 形式，否则 GORM 会跳过零值字段（含 nil 的 deleted_at）
		if err := model.DB.Unscoped().Model(&model.User{}).
			Where("id = ?", u.ID).
			Updates(map[string]interface{}{
				"deleted_at": nil,
				"status":     model.UserStatusActive,
			}).Error; err != nil {
			pkglogger.Error("恢复用户失败", "user_id", u.ID, "err", err)
			continue
		}
		restored++
		pkglogger.Info("自动恢复用户（名下仍有活跃设备）", "user_id", u.ID)
	}
	return restored
}

// updateUserFromWeComDetail 使用详细成员信息更新用户
func updateUserFromWeComDetail(user *model.User, member util.WeChatDetailUser, wxDeptID *int, wxDeptName string, wxDeptIDsJSON string) int {
	changes := map[string]interface{}{}
	if user.WeComDepartedAt != nil {
		changes["wecom_departed_at"] = nil
	}
	if member.Name != "" && user.RealName != member.Name {
		changes["real_name"] = member.Name
	}
	if member.UserID != "" {
		wxID := strings.ToLower(strings.TrimSpace(member.UserID))
		if wxID != "" && user.WxUserID != wxID {
			changes["wx_user_id"] = wxID
		}
	}
	if member.Email != "" && user.Email != member.Email {
		changes["email"] = member.Email
	}
	if member.Mobile != "" && user.Phone != member.Mobile {
		changes["phone"] = member.Mobile
	}
	// 更新企微部门参考
	if wxDeptID != nil {
		changes["wx_department_id"] = *wxDeptID
	}
	if wxDeptName != "" {
		changes["wx_dept_name"] = wxDeptName
	}
	if wxDeptIDsJSON != "" {
		changes["wx_department_ids"] = wxDeptIDsJSON
	}
	// 本地 DepartmentID 和部门关联由后续 autoMapWxDepartmentsToLocal 统一更新。

	if len(changes) == 0 {
		return 0
	}
	if err := model.DB.Model(user).Updates(changes).Error; err != nil {
		return 0
	}
	return 1
}

func restoreDeletedUserFromWeComDetail(user *model.User, member util.WeChatDetailUser, wxDeptID *int, wxDeptName string, wxDeptIDsJSON string, role string, status string) error {
	if user == nil || user.ID == 0 {
		return fmt.Errorf("invalid user")
	}

	updates := map[string]interface{}{
		"deleted_at":        nil,
		"status":            status,
		"wecom_departed_at": nil,
	}
	if strings.TrimSpace(user.Role) == "" {
		updates["role"] = role
	}
	if strings.TrimSpace(user.PasswordHash) == "" {
		updates["password_hash"] = mustHashPassword("Init123!")
	}
	if member.Name != "" {
		updates["real_name"] = member.Name
	}
	if wxID := strings.ToLower(strings.TrimSpace(member.UserID)); wxID != "" {
		updates["wx_user_id"] = wxID
	}
	if member.Email != "" {
		updates["email"] = member.Email
	}
	if member.Mobile != "" {
		updates["phone"] = member.Mobile
	}
	if wxDeptID != nil {
		updates["wx_department_id"] = *wxDeptID
	}
	if wxDeptName != "" {
		updates["wx_dept_name"] = wxDeptName
	}
	if wxDeptIDsJSON != "" {
		updates["wx_department_ids"] = wxDeptIDsJSON
	}

	if err := model.DB.Unscoped().Model(&model.User{}).Where("id = ?", user.ID).Updates(updates).Error; err != nil {
		return err
	}
	return model.DB.First(user, user.ID).Error
}

// upsertWxUserBinding 将用户与企微UserID绑定到 wx_users 表（幂等）
func upsertWxUserBinding(userID int64, wxUserID string) error {
	wxUserID = strings.ToLower(strings.TrimSpace(wxUserID))
	if wxUserID == "" || userID == 0 {
		return nil
	}
	var existing model.WxUser
	err := model.DB.Where("user_id = ?", userID).First(&existing).Error
	if err == nil {
		if existing.WxUserID == wxUserID {
			return nil
		}
		return model.DB.Model(&model.WxUser{}).Where("user_id = ?", userID).Update("wx_user_id", wxUserID).Error
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.DB.Create(&model.WxUser{ID: util.GenerateID(), UserID: userID, WxUserID: wxUserID}).Error
	}
	return err
}

func mustHashPassword(raw string) string {
	if raw == "" {
		raw = "Init123!"
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(raw), bcrypt.DefaultCost)
	if err != nil {
		return "$2a$10$CwTycUXWue0Thq9StjUM0uJ8CA0nPddrzNRXS6jttuPAoBs64K6G6"
	}
	return string(hash)
}

// autoMapWxDepartmentsToLocal 按企微部门顺序替换本地部门关联及主部门。
// 没有可用映射时保留管理员的本地分配。
func autoMapWxDepartmentsToLocal(userID int64, wxDeptIDs []int) error {
	if len(wxDeptIDs) == 0 || userID <= 0 {
		return nil
	}
	var wxDepts []model.WxDepartment
	if err := model.DB.Where("wx_id IN ?", wxDeptIDs).Find(&wxDepts).Error; err != nil {
		return err
	}

	var localDepts []model.Department
	if err := model.DB.Select("id, name, code").Find(&localDepts).Error; err != nil {
		return err
	}

	codeToDeptID := make(map[string]int64, len(localDepts))
	nameToDeptID := make(map[string]int64, len(localDepts))
	nameCounts := make(map[string]int, len(localDepts))
	for _, d := range localDepts {
		codeToDeptID[d.Code] = d.ID
		nameToDeptID[d.Name] = d.ID
		nameCounts[d.Name]++
	}

	wxToLocal := make(map[int]int64, len(wxDepts))
	// 导入部门的编码是稳定映射，不受改名或不同分支的部门同名影响。
	for _, wxID := range wxDeptIDs {
		if localID, ok := codeToDeptID[fmt.Sprintf("QYWX-%d", wxID)]; ok {
			wxToLocal[wxID] = localID
		}
	}
	for _, wxd := range wxDepts {
		if _, mapped := wxToLocal[wxd.WxID]; !mapped && nameCounts[wxd.Name] == 1 {
			wxToLocal[wxd.WxID] = nameToDeptID[wxd.Name]
		}
	}
	var departmentIDs []int64
	seen := make(map[int64]bool)
	for _, wxID := range wxDeptIDs {
		if localID, ok := wxToLocal[wxID]; ok && !seen[localID] {
			departmentIDs = append(departmentIDs, localID)
			seen[localID] = true
		}
	}
	if len(departmentIDs) == 0 {
		return nil
	}
	return model.SyncUserDepartments(userID, departmentIDs)
}
