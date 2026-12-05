package service

import (
	"context"
	"errors"
	"strings"

	"ITAssetPro/internal/model"

	"gorm.io/gorm"
)

const maxAIToolCatalogResults = 50

type AIToolDescriptor struct {
	ToolKey           string `json:"tool_key"`
	Title             string `json:"title"`
	Description       string `json:"description"`
	InputSchema       string `json:"input_schema"`
	Version           int    `json:"version"`
	ImplementationKey string `json:"implementation_key"`
}

type AIToolCatalog struct {
	db     *gorm.DB
	policy *AIPolicyEngine
}

func NewAIToolCatalog(db *gorm.DB, policy *AIPolicyEngine) *AIToolCatalog {
	if policy == nil {
		policy = &AIPolicyEngine{}
	}
	return &AIToolCatalog{db: db, policy: policy}
}

type aiToolCatalogRow struct {
	ToolKey             string
	Title               string
	Description         string
	VersionID           int64
	Version             int
	ImplementationKey   string
	OperationType       string
	RequiredPermissions string
	InputSchema         string
	ParameterPolicy     string
	OutputPolicy        string
}

func (c *AIToolCatalog) Discover(ctx context.Context, actor ActorContext, query string, limit int) ([]AIToolDescriptor, error) {
	if c == nil || c.db == nil {
		return nil, NewDependencyBadGatewayAIError(errors.New("AI tool catalog database is unavailable"))
	}
	settings, err := LoadAIToolSettings(c.db)
	if err != nil {
		return nil, err
	}
	if !settings.ReadEnabled {
		return []AIToolDescriptor{}, nil
	}
	limit = normalizeAIToolCatalogLimit(limit)
	var rows []aiToolCatalogRow
	err = c.db.WithContext(ctx).Table("tool_definitions AS td").
		Select(`td.name AS tool_key, td.title, td.description,
			v.id AS version_id, v.version, v.implementation_key, v.operation_type,
			v.required_permissions, v.input_schema, v.parameter_policy, v.output_policy`).
		Joins("JOIN ai_tool_versions AS v ON v.id = td.active_version_id AND v.tool_definition_id = td.id").
		Where("td.enabled = ? AND td.ai_enabled = ?", true, true).
		Where("v.review_status = ? AND v.operation_type = ? AND v.confirmation_required = ?", model.AIToolReviewApproved, model.AIToolOperationRead, false).
		Order("td.name ASC").Scan(&rows).Error
	if err != nil {
		return nil, NewDependencyBadGatewayAIError(errors.New("AI tool catalog is unavailable"))
	}
	descriptors := make([]AIToolDescriptor, 0, len(rows))
	for _, row := range rows {
		if !isStaticReadImplementationKey(row.ImplementationKey) {
			continue
		}
		version := model.AIToolVersion{
			ID: row.VersionID, Version: row.Version, ImplementationKey: row.ImplementationKey,
			OperationType: row.OperationType, RequiredPermissions: row.RequiredPermissions,
			InputSchema: row.InputSchema, ParameterPolicy: row.ParameterPolicy, OutputPolicy: row.OutputPolicy,
			ReviewStatus: model.AIToolReviewApproved,
		}
		if !c.policy.AuthorizeTool(actor, version).Allowed {
			continue
		}
		descriptors = append(descriptors, AIToolDescriptor{
			ToolKey: row.ToolKey, Title: row.Title, Description: row.Description,
			InputSchema: row.InputSchema, Version: row.Version, ImplementationKey: row.ImplementationKey,
		})
	}
	return rankAIToolDescriptors(strings.TrimSpace(query), descriptors, limit), nil
}

func normalizeAIToolCatalogLimit(limit int) int {
	if limit <= 0 {
		return 10
	}
	if limit > maxAIToolCatalogResults {
		return maxAIToolCatalogResults
	}
	return limit
}
