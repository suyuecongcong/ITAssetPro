package model

import (
	"time"

	"gorm.io/gorm"
)

// DepartmentITEngineerAssignment 二级部门 IT 工程师关联表
// 一个部门可配置多个 IT 工程师
// department_it_engineer_assignments
// (department_id, user_id) 作为复合主键
type DepartmentITEngineerAssignment struct {
	DepartmentID int64     `gorm:"primaryKey" json:"department_id"`
	UserID       int64     `gorm:"primaryKey" json:"user_id"`
	CreatedAt    time.Time `json:"created_at"`
}

func (DepartmentITEngineerAssignment) TableName() string {
	return "department_it_engineer_assignments"
}

// SetDepartmentITEngineers 为部门设置 IT 工程师列表（覆盖式）
func SetDepartmentITEngineers(departmentID int64, userIDs []int64) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("department_id = ?", departmentID).Delete(&DepartmentITEngineerAssignment{}).Error; err != nil {
			return err
		}
		if len(userIDs) == 0 {
			return nil
		}
		for _, userID := range userIDs {
			if userID <= 0 {
				continue
			}
			assignment := DepartmentITEngineerAssignment{
				DepartmentID: departmentID,
				UserID:       userID,
			}
			if err := tx.Create(&assignment).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// GetDepartmentITEngineerDepartmentIDs 获取用户关联的 IT 工程师部门ID列表
func GetDepartmentITEngineerDepartmentIDs(userID int64) ([]int64, error) {
	if userID <= 0 {
		return nil, nil
	}
	var assignments []DepartmentITEngineerAssignment
	if err := DB.Where("user_id = ?", userID).Find(&assignments).Error; err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(assignments))
	seen := map[int64]struct{}{}
	for _, a := range assignments {
		if a.DepartmentID <= 0 {
			continue
		}
		if _, ok := seen[a.DepartmentID]; ok {
			continue
		}
		seen[a.DepartmentID] = struct{}{}
		ids = append(ids, a.DepartmentID)
	}
	return ids, nil
}

// GetDepartmentITEngineerUserIDs 获取部门的 IT 工程师用户ID列表
func GetDepartmentITEngineerUserIDs(departmentID int64) ([]int64, error) {
	if departmentID <= 0 {
		return nil, nil
	}
	var assignments []DepartmentITEngineerAssignment
	if err := DB.Where("department_id = ?", departmentID).Find(&assignments).Error; err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(assignments))
	seen := map[int64]struct{}{}
	for _, a := range assignments {
		if a.UserID <= 0 {
			continue
		}
		if _, ok := seen[a.UserID]; ok {
			continue
		}
		seen[a.UserID] = struct{}{}
		ids = append(ids, a.UserID)
	}
	return ids, nil
}

// GetDepartmentITEngineerUserIDsByInitiator 根据发起人所在部门获取 IT 工程师用户ID
func GetDepartmentITEngineerUserIDsByInitiator(initiatorID int64) ([]int64, error) {
	deptID, err := GetUserDepartmentID(initiatorID)
	if err != nil || deptID <= 0 {
		return nil, err
	}
	ids, _, err := ResolveDepartmentITEngineerUserIDs(deptID)
	return ids, err
}

// GetUserDepartmentID 获取用户部门ID
func GetUserDepartmentID(userID int64) (int64, error) {
	if userID <= 0 {
		return 0, nil
	}
	var user User
	if err := DB.Select("department_id").First(&user, userID).Error; err != nil {
		return 0, err
	}
	if user.DepartmentID == nil {
		return 0, nil
	}
	return *user.DepartmentID, nil
}

// ResolveDepartmentITEngineerUserIDs 根据部门ID逐级兜底解析 IT 工程师配置
// 规则：优先当前部门；若无可用用户，再向父级部门回退；命中首个部门即停止
func ResolveDepartmentITEngineerUserIDs(departmentID int64) ([]int64, int64, error) {
	if departmentID <= 0 {
		return nil, 0, nil
	}
	ancestorIDs, err := GetDepartmentAncestorIDs(departmentID)
	if err != nil {
		return nil, 0, err
	}
	deptChain := make([]int64, 0, len(ancestorIDs)+1)
	deptChain = append(deptChain, departmentID)
	for _, id := range ancestorIDs {
		if id > 0 {
			deptChain = append(deptChain, id)
		}
	}

	var assignments []DepartmentITEngineerAssignment
	if err := DB.Select("department_id", "user_id").
		Where("department_id IN ?", deptChain).
		Find(&assignments).Error; err != nil {
		return nil, 0, err
	}
	if len(assignments) == 0 {
		return nil, 0, nil
	}

	usersByDept := make(map[int64][]int64)
	for _, assignment := range assignments {
		if assignment.DepartmentID <= 0 || assignment.UserID <= 0 {
			continue
		}
		usersByDept[assignment.DepartmentID] = append(usersByDept[assignment.DepartmentID], assignment.UserID)
	}

	allCandidate := make([]int64, 0, len(assignments))
	allCandidateSet := make(map[int64]struct{}, len(assignments))
	for _, deptUserIDs := range usersByDept {
		for _, uid := range deptUserIDs {
			if uid <= 0 {
				continue
			}
			if _, ok := allCandidateSet[uid]; ok {
				continue
			}
			allCandidateSet[uid] = struct{}{}
			allCandidate = append(allCandidate, uid)
		}
	}
	if len(allCandidate) == 0 {
		return nil, 0, nil
	}

	var activeIDs []int64
	if err := DB.Model(&User{}).
		Where("id IN ? AND status = ?", allCandidate, UserStatusActive).
		Pluck("id", &activeIDs).Error; err != nil {
		return nil, 0, err
	}
	if len(activeIDs) == 0 {
		return nil, 0, nil
	}
	activeSet := make(map[int64]struct{}, len(activeIDs))
	for _, id := range activeIDs {
		activeSet[id] = struct{}{}
	}

	for _, deptID := range deptChain {
		deptUserIDs := usersByDept[deptID]
		if len(deptUserIDs) == 0 {
			continue
		}
		current := make([]int64, 0, len(deptUserIDs))
		seenCurrent := map[int64]struct{}{}
		for _, uid := range deptUserIDs {
			if uid <= 0 {
				continue
			}
			if _, ok := activeSet[uid]; !ok {
				continue
			}
			if _, ok := seenCurrent[uid]; ok {
				continue
			}
			seenCurrent[uid] = struct{}{}
			current = append(current, uid)
		}
		if len(current) > 0 {
			return current, deptID, nil
		}
	}
	return nil, 0, nil
}

// ResolveDepartmentITEngineerScopeForUser 计算 IT 工程师可处理的部门范围
// handledDeptIDs: 当前用户可处理的部门（命中当前部门或任一祖先部门配置即向下兼容）
// assignedDeptIDs: 任意部门命中至少一个祖先链 IT 配置的范围（用于判断未配置部门）
func ResolveDepartmentITEngineerScopeForUser(userID int64) ([]int64, []int64, error) {
	if userID <= 0 {
		return nil, nil, nil
	}
	var departments []Department
	if err := DB.Select("id", "parent_id").Find(&departments).Error; err != nil {
		return nil, nil, err
	}
	parentMap := make(map[int64]int64, len(departments))
	for _, dept := range departments {
		if dept.ID <= 0 {
			continue
		}
		if dept.ParentID != nil {
			parentMap[dept.ID] = *dept.ParentID
		} else {
			parentMap[dept.ID] = 0
		}
	}
	var assignments []DepartmentITEngineerAssignment
	if err := DB.Find(&assignments).Error; err != nil {
		return nil, nil, err
	}
	assignmentMap := make(map[int64][]int64)
	for _, a := range assignments {
		if a.DepartmentID <= 0 || a.UserID <= 0 {
			continue
		}
		assignmentMap[a.DepartmentID] = append(assignmentMap[a.DepartmentID], a.UserID)
	}
	assignedSet := map[int64]struct{}{}
	handledSet := map[int64]struct{}{}
	for _, dept := range departments {
		if dept.ID <= 0 {
			continue
		}
		current := dept.ID
		visited := map[int64]struct{}{}
		isAssigned := false
		isHandled := false
		for current > 0 {
			if _, ok := visited[current]; ok {
				break
			}
			visited[current] = struct{}{}
			if users := assignmentMap[current]; len(users) > 0 {
				isAssigned = true
				for _, uid := range users {
					if uid == userID {
						isHandled = true
						break
					}
				}
			}
			parentID := parentMap[current]
			if parentID <= 0 {
				break
			}
			current = parentID
		}
		if isAssigned {
			assignedSet[dept.ID] = struct{}{}
		}
		if isHandled {
			handledSet[dept.ID] = struct{}{}
		}
	}

	assigned := make([]int64, 0, len(assignedSet))
	for id := range assignedSet {
		assigned = append(assigned, id)
	}
	handled := make([]int64, 0, len(handledSet))
	for id := range handledSet {
		handled = append(handled, id)
	}
	return handled, assigned, nil
}

// FilterSecondLevelDepartmentIDs 过滤出二级部门ID列表
// 二级部门的判定：本部门有父级，且父级没有父级
func FilterSecondLevelDepartmentIDs(ids []int64) ([]int64, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var departments []Department
	if err := DB.Select("id", "parent_id").Where("id IN ?", ids).Find(&departments).Error; err != nil {
		return nil, err
	}
	parentIDs := make([]int64, 0, len(departments))
	for _, dept := range departments {
		if dept.ParentID != nil && *dept.ParentID > 0 {
			parentIDs = append(parentIDs, *dept.ParentID)
		}
	}
	parentMap := map[int64]*Department{}
	if len(parentIDs) > 0 {
		var parents []Department
		if err := DB.Select("id", "parent_id").Where("id IN ?", parentIDs).Find(&parents).Error; err != nil {
			return nil, err
		}
		for i := range parents {
			parent := parents[i]
			parentMap[parent.ID] = &parent
		}
	}

	filtered := make([]int64, 0, len(departments))
	seen := map[int64]struct{}{}
	for _, dept := range departments {
		if dept.ParentID == nil || *dept.ParentID == 0 {
			continue
		}
		parent := parentMap[*dept.ParentID]
		if parent != nil && parent.ParentID != nil && *parent.ParentID > 0 {
			continue
		}
		if _, ok := seen[dept.ID]; ok {
			continue
		}
		seen[dept.ID] = struct{}{}
		filtered = append(filtered, dept.ID)
	}
	return filtered, nil
}
