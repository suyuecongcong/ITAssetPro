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

	"ITAssetPro/internal/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	defaultAIAssetQueryLimit = 50
	maxAIAssetQueryLimit     = 100
	maxAIAssetHistoryItems   = 100
)

type AssetQueryFilter struct {
	Keyword      string `json:"keyword,omitempty"`
	Category     string `json:"category,omitempty"`
	Status       string `json:"status,omitempty"`
	DepartmentID string `json:"department_id,omitempty"`
	Location     string `json:"location,omitempty"`
	Limit        int    `json:"limit,omitempty"`
}

type AssetReference struct {
	ID      string `json:"id,omitempty"`
	AssetNo string `json:"asset_no,omitempty"`
	Query   string `json:"query,omitempty"`
}

type AssetSafeSummary struct {
	AssetNo  string `json:"asset_no"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Brand    string `json:"brand"`
	Model    string `json:"model"`
	Status   string `json:"status"`
}

type AssetListResult struct {
	Items []AssetSafeSummary `json:"items"`
	Total int64              `json:"total"`
}

type AssetSafeDetail struct {
	AssetNo        string     `json:"asset_no"`
	Name           string     `json:"name"`
	Category       string     `json:"category"`
	Brand          string     `json:"brand"`
	Model          string     `json:"model"`
	SerialNumber   string     `json:"serial_number"`
	CPU            string     `json:"cpu"`
	Memory         string     `json:"memory"`
	Disk           string     `json:"disk"`
	GPU            string     `json:"gpu"`
	OS             string     `json:"os"`
	WarrantyExpiry *time.Time `json:"warranty_expiry,omitempty"`
	Status         string     `json:"status"`
}

type AssetCandidate struct {
	AssetNo  string `json:"asset_no"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Brand    string `json:"brand"`
	Model    string `json:"model"`
	Status   string `json:"status"`
}

type ErrClarificationRequired struct {
	*AIError
	Candidates []AssetCandidate `json:"Candidates"`
}

func (e *ErrClarificationRequired) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.AIError
}

type AssignmentHistoryItem struct {
	AssetNo   string    `json:"asset_no"`
	EventType string    `json:"event_type"`
	At        time.Time `json:"at"`
}

type SafeFlowItem struct {
	AssetNo  string    `json:"asset_no"`
	FlowType string    `json:"flow_type"`
	From     string    `json:"from,omitempty"`
	To       string    `json:"to,omitempty"`
	At       time.Time `json:"at"`
}

type AssignableUser struct {
	ID           string  `json:"id"`
	Username     string  `json:"username"`
	RealName     string  `json:"real_name"`
	DepartmentID *string `json:"department_id,omitempty"`
}

type AssignableDepartment struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type AIAssetQueryService struct {
	DB *gorm.DB
}

func (s *AIAssetQueryService) ListMyAssets(ctx context.Context, actor ActorContext, filter AssetQueryFilter) (AssetListResult, error) {
	db, err := s.queryDB(actor)
	if err != nil {
		return AssetListResult{}, err
	}
	query, err := applyAssetQueryFilter(db.WithContext(ctx).Model(&model.ITAsset{}).Where("responsible_user_id = ?", actor.UserID), filter)
	if err != nil {
		return AssetListResult{}, err
	}
	return loadAssetList(query, filter.Limit)
}

func (s *AIAssetQueryService) GetMyAssetDetail(ctx context.Context, actor ActorContext, ref AssetReference) (AssetSafeDetail, error) {
	db, err := s.queryDB(actor)
	if err != nil {
		return AssetSafeDetail{}, err
	}
	asset, err := resolveAssetReference(ctx, db, ref, func(query *gorm.DB) (*gorm.DB, bool) {
		return query.Where("responsible_user_id = ?", actor.UserID), true
	})
	if err != nil {
		return AssetSafeDetail{}, err
	}
	if asset.ResponsibleUserID == nil || *asset.ResponsibleUserID != actor.UserID {
		return AssetSafeDetail{}, NewForbiddenAIError(errors.New("asset is not currently assigned to actor"))
	}
	return safeAssetDetail(asset), nil
}

func (s *AIAssetQueryService) GetMyAssignmentHistory(ctx context.Context, actor ActorContext, ref AssetReference) ([]AssignmentHistoryItem, error) {
	db, err := s.queryDB(actor)
	if err != nil {
		return nil, err
	}
	asset, err := resolveAssetReference(ctx, db, ref, func(query *gorm.DB) (*gorm.DB, bool) {
		return applyActorAssetInvolvement(query, actor.UserID), true
	})
	if err != nil {
		return nil, err
	}
	allowed, err := actorWasInvolvedWithAsset(ctx, db, actor.UserID, asset.ID)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, NewForbiddenAIError(errors.New("actor has no assignment history for asset"))
	}

	var flows []model.ITAssetFlow
	if err := db.WithContext(ctx).
		Where("asset_id = ? AND to_user_id = ? AND flow_type IN ?", asset.ID, actor.UserID, []string{model.ITFlowTypeOutbound, "accept", "allocate"}).
		Order("created_at ASC, id ASC").Limit(maxAIAssetHistoryItems).
		Find(&flows).Error; err != nil {
		return nil, assetQueryDependencyError("load assignment history", err)
	}
	result := make([]AssignmentHistoryItem, 0, len(flows))
	for _, flow := range flows {
		result = append(result, AssignmentHistoryItem{AssetNo: asset.AssetNo, EventType: flow.FlowType, At: flow.CreatedAt})
	}
	return result, nil
}

func (s *AIAssetQueryService) GetMyFlowHistory(ctx context.Context, actor ActorContext, ref AssetReference) ([]SafeFlowItem, error) {
	db, err := s.queryDB(actor)
	if err != nil {
		return nil, err
	}
	asset, err := resolveAssetReference(ctx, db, ref, func(query *gorm.DB) (*gorm.DB, bool) {
		return applyActorAssetInvolvement(query, actor.UserID), true
	})
	if err != nil {
		return nil, err
	}
	allowed, err := actorWasInvolvedWithAsset(ctx, db, actor.UserID, asset.ID)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, NewForbiddenAIError(errors.New("actor has no flow history for asset"))
	}

	var flows []model.ITAssetFlow
	if err := db.WithContext(ctx).
		Where("asset_id = ? AND (from_user_id = ? OR to_user_id = ?)", asset.ID, actor.UserID, actor.UserID).
		Order("created_at ASC, id ASC").Limit(maxAIAssetHistoryItems).
		Find(&flows).Error; err != nil {
		return nil, assetQueryDependencyError("load flow history", err)
	}
	result := make([]SafeFlowItem, 0, len(flows))
	for _, flow := range flows {
		item := SafeFlowItem{AssetNo: asset.AssetNo, FlowType: flow.FlowType, At: flow.CreatedAt}
		if flow.FromUserID != nil && *flow.FromUserID == actor.UserID {
			item.From = "me"
		}
		if flow.ToUserID != nil && *flow.ToUserID == actor.UserID {
			item.To = "me"
		}
		result = append(result, item)
	}
	return result, nil
}

func (s *AIAssetQueryService) ListScopedAssets(ctx context.Context, actor ActorContext, filter AssetQueryFilter) (AssetListResult, error) {
	db, err := s.queryDB(actor)
	if err != nil {
		return AssetListResult{}, err
	}
	if !actorCanReadScopedAssets(actor) {
		return AssetListResult{}, NewForbiddenAIError(errors.New("actor lacks scoped asset role"))
	}
	query, hasScope := applyActorAssetScope(db.WithContext(ctx).Model(&model.ITAsset{}), actor)
	if !hasScope {
		return emptyAssetList(), nil
	}
	query, err = applyAssetQueryFilter(query, filter)
	if err != nil {
		return AssetListResult{}, err
	}
	return loadAssetList(query, filter.Limit)
}

func (s *AIAssetQueryService) GetScopedAssetDetail(ctx context.Context, actor ActorContext, ref AssetReference) (AssetSafeDetail, error) {
	db, err := s.queryDB(actor)
	if err != nil {
		return AssetSafeDetail{}, err
	}
	if !actorCanReadScopedAssets(actor) {
		return AssetSafeDetail{}, NewForbiddenAIError(errors.New("actor lacks scoped asset role"))
	}
	asset, err := resolveAssetReference(ctx, db, ref, func(query *gorm.DB) (*gorm.DB, bool) {
		return applyActorAssetScope(query, actor)
	})
	if err != nil {
		return AssetSafeDetail{}, err
	}
	query, hasScope := applyActorAssetScope(db.WithContext(ctx).Model(&model.ITAsset{}).Where("id = ?", asset.ID), actor)
	if !hasScope {
		return AssetSafeDetail{}, NewForbiddenAIError(errors.New("actor has no asset scope"))
	}
	var count int64
	if err := query.Count(&count).Error; err != nil {
		return AssetSafeDetail{}, assetQueryDependencyError("authorize asset scope", err)
	}
	if count == 0 {
		return AssetSafeDetail{}, NewForbiddenAIError(errors.New("asset is outside actor scope"))
	}
	return safeAssetDetail(asset), nil
}

func (s *AIAssetQueryService) ListAssignableUsers(ctx context.Context, actor ActorContext, keyword string, limit int) ([]AssignableUser, error) {
	db, err := s.queryDB(actor)
	if err != nil {
		return nil, err
	}
	if !actorCanReadScopedAssets(actor) {
		return nil, NewForbiddenAIError(errors.New("actor lacks assignment scope role"))
	}
	limit, err = normalizeQueryLimit(limit, 20)
	if err != nil {
		return nil, err
	}
	query := db.WithContext(ctx).Model(&model.User{}).Where("status = ?", model.UserStatusActive)
	if !actor.GlobalDepartmentScope {
		if len(actor.DepartmentScopes) == 0 {
			return []AssignableUser{}, nil
		}
		assignmentSubquery := db.WithContext(ctx).Model(&model.UserDepartmentAssignment{}).
			Select("user_id").Where("department_id IN ?", actor.DepartmentScopes)
		query = query.Where("department_id IN ? OR id IN (?)", actor.DepartmentScopes, assignmentSubquery)
	}
	var exactID int64
	if keyword = strings.TrimSpace(keyword); keyword != "" {
		pattern := "%" + strings.ToLower(keyword) + "%"
		if id, parseErr := strconv.ParseInt(keyword, 10, 64); parseErr == nil && id > 0 {
			exactID = id
			query = query.Where("LOWER(username) LIKE ? OR LOWER(real_name) LIKE ? OR id = ?", pattern, pattern, id)
		} else {
			query = query.Where("LOWER(username) LIKE ? OR LOWER(real_name) LIKE ?", pattern, pattern)
		}
	}
	if exactID > 0 {
		query = query.Clauses(clause.OrderBy{Expression: clause.Expr{
			SQL:  "CASE WHEN id = ? THEN 0 ELSE 1 END, real_name ASC, username ASC, id ASC",
			Vars: []interface{}{exactID},
		}})
	} else {
		query = query.Order("real_name ASC, username ASC, id ASC")
	}
	var users []model.User
	if findErr := query.Limit(limit).Find(&users).Error; findErr != nil {
		return nil, assetQueryDependencyError("load assignable users", findErr)
	}
	departmentByUser, err := loadAssignableDepartmentIDs(ctx, db, users, actor)
	if err != nil {
		return nil, err
	}
	result := make([]AssignableUser, 0, len(users))
	for _, user := range users {
		item := AssignableUser{ID: strconv.FormatInt(user.ID, 10), Username: user.Username, RealName: user.RealName}
		if departmentID := departmentByUser[user.ID]; departmentID > 0 {
			encoded := strconv.FormatInt(departmentID, 10)
			item.DepartmentID = &encoded
		}
		result = append(result, item)
	}
	return result, nil
}

func (s *AIAssetQueryService) ListAssignableDepartments(ctx context.Context, actor ActorContext) ([]AssignableDepartment, error) {
	db, err := s.queryDB(actor)
	if err != nil {
		return nil, err
	}
	if !actorCanReadScopedAssets(actor) {
		return nil, NewForbiddenAIError(errors.New("actor lacks assignment scope role"))
	}
	query := db.WithContext(ctx).Model(&model.Department{})
	if !actor.GlobalDepartmentScope {
		if len(actor.DepartmentScopes) == 0 {
			return []AssignableDepartment{}, nil
		}
		query = query.Where("id IN ?", actor.DepartmentScopes)
	}
	var departments []model.Department
	if err := query.Order("name ASC, id ASC").Find(&departments).Error; err != nil {
		return nil, assetQueryDependencyError("load assignable departments", err)
	}
	result := make([]AssignableDepartment, 0, len(departments))
	for _, department := range departments {
		result = append(result, AssignableDepartment{ID: strconv.FormatInt(department.ID, 10), Name: department.Name})
	}
	return result, nil
}

func (s *AIAssetQueryService) ListAssignableLocations(ctx context.Context, actor ActorContext) ([]string, error) {
	db, err := s.queryDB(actor)
	if err != nil {
		return nil, err
	}
	if !actorCanReadScopedAssets(actor) {
		return nil, NewForbiddenAIError(errors.New("actor lacks assignment scope role"))
	}
	names := make(map[string]string)
	if !actor.GlobalLocationScope {
		for _, scope := range actor.LocationScopes {
			name := strings.TrimSpace(scope.Name)
			if name != "" {
				names[strings.ToLower(name)] = name
			}
		}
		return sortedLocationNames(names), nil
	}

	var setting model.AppSetting
	if err := db.WithContext(ctx).Where("key = ?", model.PersonnelStorageLocationSettingKey).First(&setting).Error; err == nil {
		var locations []model.PersonnelStorageLocation
		if decodeErr := json.Unmarshal([]byte(setting.Value), &locations); decodeErr == nil {
			for _, location := range locations {
				name := strings.TrimSpace(location.Name)
				if name != "" {
					names[strings.ToLower(name)] = name
				}
			}
		} else {
			var legacy []string
			if legacyErr := json.Unmarshal([]byte(setting.Value), &legacy); legacyErr != nil {
				return nil, assetQueryDependencyError("decode assignable locations", decodeErr)
			}
			for _, value := range legacy {
				name := strings.TrimSpace(value)
				if name != "" {
					names[strings.ToLower(name)] = name
				}
			}
		}
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, assetQueryDependencyError("load assignable locations", err)
	}
	var assetLocations []string
	if err := db.WithContext(ctx).Model(&model.ITAsset{}).
		Where("location <> ''").Distinct().Pluck("location", &assetLocations).Error; err != nil {
		return nil, assetQueryDependencyError("load asset locations", err)
	}
	for _, value := range assetLocations {
		name := strings.TrimSpace(value)
		if name != "" {
			names[strings.ToLower(name)] = name
		}
	}
	return sortedLocationNames(names), nil
}

func (s *AIAssetQueryService) queryDB(actor ActorContext) (*gorm.DB, error) {
	if s == nil || s.DB == nil {
		return nil, NewDependencyBadGatewayAIError(errors.New("asset query database is unavailable"))
	}
	if actor.UserID <= 0 || actor.AuthenticatedAt.IsZero() {
		return nil, NewUnauthenticatedAIError(errors.New("invalid actor context"))
	}
	return s.DB, nil
}

func applyAssetQueryFilter(query *gorm.DB, filter AssetQueryFilter) (*gorm.DB, error) {
	if filter.Limit < 0 {
		return nil, NewInvalidArgumentAIError(errors.New("limit cannot be negative"))
	}
	if keyword := strings.TrimSpace(filter.Keyword); keyword != "" {
		pattern := "%" + strings.ToLower(keyword) + "%"
		query = query.Where("LOWER(asset_no) LIKE ? OR LOWER(name) LIKE ? OR LOWER(brand) LIKE ? OR LOWER(model) LIKE ? OR LOWER(sn) LIKE ?", pattern, pattern, pattern, pattern, pattern)
	}
	if category := strings.TrimSpace(filter.Category); category != "" {
		query = query.Where("category = ?", category)
	}
	if status := strings.TrimSpace(filter.Status); status != "" {
		query = query.Where("status = ?", status)
	}
	if rawDepartmentID := strings.TrimSpace(filter.DepartmentID); rawDepartmentID != "" {
		departmentID, err := strconv.ParseInt(rawDepartmentID, 10, 64)
		if err != nil || departmentID <= 0 {
			return nil, NewInvalidArgumentAIError(errors.New("department_id must be a positive decimal string"))
		}
		query = query.Where("responsible_department_id = ? OR pending_department_id = ?", departmentID, departmentID)
	}
	if location := strings.TrimSpace(filter.Location); location != "" {
		lower := strings.ToLower(location)
		query = query.Where("LOWER(location) = ? OR LOWER(location) LIKE ?", lower, lower+"-%")
	}
	return query, nil
}

func loadAssetList(query *gorm.DB, requestedLimit int) (AssetListResult, error) {
	limit, err := normalizeQueryLimit(requestedLimit, defaultAIAssetQueryLimit)
	if err != nil {
		return AssetListResult{}, err
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return AssetListResult{}, assetQueryDependencyError("count assets", err)
	}
	var assets []model.ITAsset
	if err := query.Order("asset_no ASC, id ASC").Limit(limit).Find(&assets).Error; err != nil {
		return AssetListResult{}, assetQueryDependencyError("load assets", err)
	}
	items := make([]AssetSafeSummary, 0, len(assets))
	for _, asset := range assets {
		items = append(items, safeAssetSummary(asset))
	}
	return AssetListResult{Items: items, Total: total}, nil
}

func emptyAssetList() AssetListResult {
	return AssetListResult{Items: []AssetSafeSummary{}, Total: 0}
}

func normalizeQueryLimit(limit, defaultLimit int) (int, error) {
	if limit < 0 {
		return 0, NewInvalidArgumentAIError(errors.New("limit cannot be negative"))
	}
	if limit == 0 {
		limit = defaultLimit
	}
	if limit > maxAIAssetQueryLimit {
		limit = maxAIAssetQueryLimit
	}
	return limit, nil
}

func resolveAssetReference(ctx context.Context, db *gorm.DB, ref AssetReference, scope func(*gorm.DB) (*gorm.DB, bool)) (model.ITAsset, error) {
	if rawID := strings.TrimSpace(ref.ID); rawID != "" {
		id, err := strconv.ParseInt(rawID, 10, 64)
		if err != nil || id <= 0 {
			return model.ITAsset{}, NewInvalidArgumentAIError(errors.New("asset id must be a positive decimal string"))
		}
		return loadExactAsset(ctx, db, "id = ?", id)
	}
	if assetNo := strings.TrimSpace(ref.AssetNo); assetNo != "" {
		if len(assetNo) > 100 {
			return model.ITAsset{}, NewInvalidArgumentAIError(errors.New("asset number is too long"))
		}
		return loadExactAsset(ctx, db, "asset_no = ?", assetNo)
	}
	queryText := strings.TrimSpace(ref.Query)
	if queryText == "" {
		return model.ITAsset{}, NewInvalidArgumentAIError(errors.New("asset reference is required"))
	}
	if len(queryText) > 200 {
		return model.ITAsset{}, NewInvalidArgumentAIError(errors.New("asset query is too long"))
	}
	query := db.WithContext(ctx).Model(&model.ITAsset{})
	if scope != nil {
		var hasScope bool
		query, hasScope = scope(query)
		if !hasScope {
			return model.ITAsset{}, NewNotFoundAIError(errors.New("no visible asset matches reference"))
		}
	}
	pattern := "%" + strings.ToLower(queryText) + "%"
	var assets []model.ITAsset
	if err := query.
		Where("LOWER(asset_no) LIKE ? OR LOWER(name) LIKE ? OR LOWER(brand) LIKE ? OR LOWER(model) LIKE ? OR LOWER(sn) LIKE ?", pattern, pattern, pattern, pattern, pattern).
		Order("asset_no ASC, id ASC").Limit(11).Find(&assets).Error; err != nil {
		return model.ITAsset{}, assetQueryDependencyError("resolve asset reference", err)
	}
	if len(assets) == 0 {
		return model.ITAsset{}, NewNotFoundAIError(errors.New("asset reference did not match"))
	}
	if len(assets) == 1 {
		return assets[0], nil
	}
	limit := len(assets)
	if limit > 10 {
		limit = 10
	}
	candidates := make([]AssetCandidate, 0, limit)
	for _, asset := range assets[:limit] {
		candidates = append(candidates, AssetCandidate{
			AssetNo: asset.AssetNo, Name: asset.Name, Category: asset.Category,
			Brand: asset.Brand, Model: asset.Model, Status: asset.Status,
		})
	}
	return model.ITAsset{}, &ErrClarificationRequired{
		AIError:    NewClarificationAIError(errors.New("asset reference matched multiple visible assets")),
		Candidates: candidates,
	}
}

func loadExactAsset(ctx context.Context, db *gorm.DB, condition string, value any) (model.ITAsset, error) {
	var asset model.ITAsset
	if err := db.WithContext(ctx).Where(condition, value).First(&asset).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return model.ITAsset{}, NewNotFoundAIError(errors.New("asset not found"))
		}
		return model.ITAsset{}, assetQueryDependencyError("load asset", err)
	}
	return asset, nil
}

func safeAssetSummary(asset model.ITAsset) AssetSafeSummary {
	return AssetSafeSummary{
		AssetNo: asset.AssetNo, Name: asset.Name, Category: asset.Category,
		Brand: asset.Brand, Model: asset.Model, Status: asset.Status,
	}
}

func safeAssetDetail(asset model.ITAsset) AssetSafeDetail {
	return AssetSafeDetail{
		AssetNo: asset.AssetNo, Name: asset.Name, Category: asset.Category,
		Brand: asset.Brand, Model: asset.Model, SerialNumber: asset.SN,
		CPU: asset.Specifications.CPU, Memory: asset.Specifications.Memory,
		Disk: asset.Specifications.Storage, GPU: asset.Specifications.GPU,
		OS: safeOperatingSystem(asset.Specifications.Other), WarrantyExpiry: asset.WarrantyEndDate,
		Status: asset.Status,
	}
}

func safeOperatingSystem(other string) string {
	for _, field := range strings.Split(other, ";") {
		field = strings.TrimSpace(field)
		for _, prefix := range []string{"系统:", "系统：", "os:", "os："} {
			if len(field) >= len(prefix) && strings.EqualFold(field[:len(prefix)], prefix) {
				return strings.TrimSpace(field[len(prefix):])
			}
		}
	}
	return ""
}

func applyActorAssetInvolvement(query *gorm.DB, userID int64) *gorm.DB {
	flowSubquery := query.Session(&gorm.Session{NewDB: true}).Model(&model.ITAssetFlow{}).
		Select("asset_id").Where("from_user_id = ? OR to_user_id = ?", userID, userID)
	return query.Where("responsible_user_id = ? OR id IN (?)", userID, flowSubquery)
}

func actorWasInvolvedWithAsset(ctx context.Context, db *gorm.DB, userID, assetID int64) (bool, error) {
	var assetCount int64
	if err := db.WithContext(ctx).Model(&model.ITAsset{}).
		Where("id = ? AND responsible_user_id = ?", assetID, userID).Count(&assetCount).Error; err != nil {
		return false, assetQueryDependencyError("authorize current assignment", err)
	}
	if assetCount > 0 {
		return true, nil
	}
	var flowCount int64
	if err := db.WithContext(ctx).Model(&model.ITAssetFlow{}).
		Where("asset_id = ? AND (from_user_id = ? OR to_user_id = ?)", assetID, userID, userID).
		Count(&flowCount).Error; err != nil {
		return false, assetQueryDependencyError("authorize asset history", err)
	}
	return flowCount > 0, nil
}

func actorCanReadScopedAssets(actor ActorContext) bool {
	return actorHasRole(actor.EffectiveRoles, model.RoleAdmin) ||
		actorHasRole(actor.EffectiveRoles, model.RoleAssetAdmin) ||
		actorHasRole(actor.EffectiveRoles, model.RoleITEngineer)
}

func applyActorAssetScope(query *gorm.DB, actor ActorContext) (*gorm.DB, bool) {
	if actor.GlobalDepartmentScope || actor.GlobalLocationScope {
		return query, true
	}
	clauses := make([]string, 0, 2)
	args := make([]any, 0)
	if len(actor.DepartmentScopes) > 0 {
		assignmentSubquery := query.Session(&gorm.Session{NewDB: true}).Model(&model.UserDepartmentAssignment{}).
			Select("user_id").Where("department_id IN ?", actor.DepartmentScopes)
		userSubquery := query.Session(&gorm.Session{NewDB: true}).Model(&model.User{}).Select("id").
			Where("department_id IN ? OR id IN (?)", actor.DepartmentScopes, assignmentSubquery)
		clauses = append(clauses, "responsible_department_id IN ? OR pending_department_id IN ? OR responsible_user_id IN (?) OR pending_user_id IN (?)")
		args = append(args, actor.DepartmentScopes, actor.DepartmentScopes, userSubquery, userSubquery)
	}
	locationClause, locationArgs := actorLocationScopeSQL(actor.LocationScopes)
	if locationClause != "" {
		clauses = append(clauses, locationClause)
		args = append(args, locationArgs...)
	}
	if len(clauses) == 0 {
		return query, false
	}
	return query.Where("("+strings.Join(clauses, ") OR (")+")", args...), true
}

func actorLocationScopeSQL(scopes []model.LocationAccessScope) (string, []any) {
	parts := make([]string, 0, len(scopes))
	args := make([]any, 0, len(scopes)*2)
	for _, scope := range scopes {
		name := strings.ToLower(strings.TrimSpace(scope.Name))
		if name == "" {
			continue
		}
		part := "(LOWER(location) = ? OR LOWER(location) LIKE ?)"
		partArgs := []any{name, name + "-%"}
		for _, excluded := range scope.Exclude {
			excluded = strings.ToLower(strings.TrimSpace(excluded))
			if excluded == "" {
				continue
			}
			part = "(" + part + " AND LOWER(location) <> ? AND LOWER(location) NOT LIKE ?)"
			partArgs = append(partArgs, excluded, excluded+"-%")
		}
		parts = append(parts, part)
		args = append(args, partArgs...)
	}
	if len(parts) == 0 {
		return "", nil
	}
	return "(" + strings.Join(parts, " OR ") + ")", args
}

func loadAssignableDepartmentIDs(ctx context.Context, db *gorm.DB, users []model.User, actor ActorContext) (map[int64]int64, error) {
	result := make(map[int64]int64, len(users))
	userIDs := make([]int64, 0, len(users))
	allowed := make(map[int64]struct{}, len(actor.DepartmentScopes))
	for _, id := range actor.DepartmentScopes {
		allowed[id] = struct{}{}
	}
	for _, user := range users {
		userIDs = append(userIDs, user.ID)
		if user.DepartmentID != nil {
			if actor.GlobalDepartmentScope {
				result[user.ID] = *user.DepartmentID
			} else if _, ok := allowed[*user.DepartmentID]; ok {
				result[user.ID] = *user.DepartmentID
			}
		}
	}
	if len(userIDs) == 0 || actor.GlobalDepartmentScope || len(actor.DepartmentScopes) == 0 {
		return result, nil
	}
	var assignments []model.UserDepartmentAssignment
	if err := db.WithContext(ctx).Where("user_id IN ? AND department_id IN ?", userIDs, actor.DepartmentScopes).
		Order("department_id ASC").Find(&assignments).Error; err != nil {
		return nil, assetQueryDependencyError("load assignable user departments", err)
	}
	for _, assignment := range assignments {
		if result[assignment.UserID] == 0 {
			result[assignment.UserID] = assignment.DepartmentID
		}
	}
	return result, nil
}

func sortedLocationNames(values map[string]string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		result = append(result, value)
	}
	sort.Slice(result, func(i, j int) bool { return strings.ToLower(result[i]) < strings.ToLower(result[j]) })
	return result
}

func assetQueryDependencyError(operation string, err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return NewDependencyTimeoutAIError(fmt.Errorf("%s: %w", operation, err))
	}
	return NewDependencyBadGatewayAIError(fmt.Errorf("%s: %w", operation, err))
}
