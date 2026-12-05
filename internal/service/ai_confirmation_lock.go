package service

import (
	"errors"

	"ITAssetPro/internal/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var aiConfirmationSettingKeys = []string{
	AIToolReadEnabledSettingKey,
	AIToolWriteEnabledSettingKey,
	"permission.assign_roles",
	model.PersonnelStorageLocationSettingKey,
}

func lockAIConfirmationAuthorizationSnapshot(tx *gorm.DB, userID int64) error {
	if tx == nil || userID <= 0 {
		return NewDependencyBadGatewayAIError(errors.New("AI confirmation authorization database is unavailable"))
	}
	if tx.Dialector.Name() == "postgres" {
		if err := tx.Exec(`LOCK TABLE app_settings, tool_definitions, ai_tool_versions, users, user_department_assignments, department_role_assignments, department_it_engineer_assignments, departments IN SHARE MODE`).Error; err != nil {
			return NewDependencyBadGatewayAIError(errors.New("AI confirmation authorization snapshot cannot be locked"))
		}
	}

	lock := clause.Locking{Strength: "UPDATE"}
	var settings []model.AppSetting
	if err := tx.Clauses(lock).Where("key IN ?", aiConfirmationSettingKeys).Find(&settings).Error; err != nil {
		return NewDependencyBadGatewayAIError(errors.New("AI confirmation settings cannot be locked"))
	}
	var user model.User
	if err := tx.Clauses(lock).First(&user, userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return NewUnauthenticatedAIError(errors.New("user not found"))
		}
		return NewDependencyBadGatewayAIError(errors.New("AI confirmation actor cannot be locked"))
	}
	var userDepartments []model.UserDepartmentAssignment
	if err := tx.Clauses(lock).Where("user_id = ?", userID).Find(&userDepartments).Error; err != nil {
		return NewDependencyBadGatewayAIError(errors.New("AI confirmation department assignments cannot be locked"))
	}
	var roleAssignments []model.DepartmentRoleAssignment
	if err := tx.Clauses(lock).Where("user_id = ?", userID).Find(&roleAssignments).Error; err != nil {
		return NewDependencyBadGatewayAIError(errors.New("AI confirmation role assignments cannot be locked"))
	}
	var itAssignments []model.DepartmentITEngineerAssignment
	if err := tx.Clauses(lock).Where("user_id = ?", userID).Find(&itAssignments).Error; err != nil {
		return NewDependencyBadGatewayAIError(errors.New("AI confirmation IT assignments cannot be locked"))
	}
	var departments []model.Department
	if err := tx.Clauses(lock).Select("id", "parent_id").Find(&departments).Error; err != nil {
		return NewDependencyBadGatewayAIError(errors.New("AI confirmation department scope cannot be locked"))
	}
	return nil
}

func lockAIConfirmationAsset(tx *gorm.DB, assetID int64) (model.ITAsset, error) {
	if tx == nil || assetID <= 0 {
		return model.ITAsset{}, NewConflictAIError(errors.New("AI confirmation asset is invalid"))
	}
	var asset model.ITAsset
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&asset, assetID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return model.ITAsset{}, NewConflictAIError(errors.New("AI confirmation asset no longer exists"))
		}
		return model.ITAsset{}, NewDependencyBadGatewayAIError(errors.New("AI confirmation asset cannot be locked"))
	}
	return asset, nil
}
