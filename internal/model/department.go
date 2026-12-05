package model

import (
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
)

// Department 部门模型
type Department struct {
	ID          int64        `gorm:"primaryKey" json:"id"`
	Name        string       `gorm:"size:100;not null" json:"name"`
	Code        string       `gorm:"uniqueIndex;size:20;not null" json:"code"`
	ParentID    *int64       `gorm:"index" json:"parent_id"`
	Parent      *Department  `gorm:"foreignKey:ParentID" json:"parent,omitempty"`
	ManagerID   *int64       `gorm:"index" json:"manager_id"`
	Manager     *User        `gorm:"foreignKey:ManagerID" json:"manager,omitempty"`
	Managers    []User       `gorm:"many2many:department_manager_assignments;joinForeignKey:DepartmentID;joinReferences:UserID" json:"managers,omitempty"`
	ITEngineers []User       `gorm:"many2many:department_it_engineer_assignments;joinForeignKey:DepartmentID;joinReferences:UserID" json:"it_engineers,omitempty"`
	Children    []Department `gorm:"foreignKey:ParentID" json:"children,omitempty"`
	FullPath    string       `gorm:"-" json:"full_path,omitempty"`
	CreatedAt   time.Time    `json:"created_at"`
}

// TableName 指定表名
func (Department) TableName() string {
	return "departments"
}

// BuildDepartmentPathMap 根据部门列表构建完整路径映射
func BuildDepartmentPathMap(departments []Department) map[int64]string {
	if len(departments) == 0 {
		return map[int64]string{}
	}

	deptMap := make(map[int64]*Department, len(departments))
	for i := range departments {
		dept := &departments[i]
		deptMap[dept.ID] = dept
	}

	cache := make(map[int64]string, len(departments))
	var build func(id int64) string
	build = func(id int64) string {
		if path, ok := cache[id]; ok {
			return path
		}
		dept, ok := deptMap[id]
		if !ok {
			return ""
		}
		name := strings.TrimSpace(dept.Name)
		if dept.ParentID == nil || *dept.ParentID == 0 {
			cache[id] = name
			return cache[id]
		}
		parentPath := build(*dept.ParentID)
		if parentPath == "" {
			cache[id] = name
		} else if name == "" {
			cache[id] = parentPath
		} else {
			cache[id] = parentPath + "/" + name
		}
		return cache[id]
	}

	result := make(map[int64]string, len(departments))
	for id := range deptMap {
		result[id] = build(id)
	}
	return result
}

// AssignDepartmentFullPaths 为部门切片填充完整路径字段并返回映射
func AssignDepartmentFullPaths(departments []Department) map[int64]string {
	pathMap := BuildDepartmentPathMap(departments)
	for i := range departments {
		if path, ok := pathMap[departments[i].ID]; ok {
			departments[i].FullPath = path
		}
	}
	return pathMap
}

// LoadDepartmentFullPathMap 从数据库加载部门并返回完整路径映射
func LoadDepartmentFullPathMap() (map[int64]string, error) {
	return departmentPathCache.Load()
}

func LoadDepartmentFullPathMapWithDB(db *gorm.DB) (map[int64]string, error) {
	if db == nil {
		return map[int64]string{}, nil
	}
	var departments []Department
	if err := db.Order("id ASC").Find(&departments).Error; err != nil {
		return nil, err
	}
	return AssignDepartmentFullPaths(departments), nil
}

var departmentPathCache = &deptPathCache{}

type deptPathCache struct {
	mu    sync.RWMutex
	paths map[int64]string
}

func (c *deptPathCache) Load() (map[int64]string, error) {
	c.mu.RLock()
	if c.paths != nil {
		defer c.mu.RUnlock()
		return c.paths, nil
	}
	c.mu.RUnlock()

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.paths != nil {
		return c.paths, nil
	}

	var departments []Department
	if err := DB.Order("id ASC").Find(&departments).Error; err != nil {
		return nil, err
	}
	c.paths = AssignDepartmentFullPaths(departments)
	return c.paths, nil
}

func (c *deptPathCache) Invalidate() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.paths = nil
}

// InvalidateDepartmentPathCache 清空缓存，确保下次读取最新路径
func InvalidateDepartmentPathCache() {
	departmentPathCache.Invalidate()
}
