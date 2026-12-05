package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"

	"ITAssetPro/internal/model"

	"gorm.io/gorm"
)

type AIToolExecutor func(context.Context, ActorContext, map[string]any) (any, error)

type AIToolRegistry struct {
	executors map[string]AIToolExecutor
}

func NewAIToolRegistry(asset *AIAssetQueryService, workflow *AIWorkflowQueryService) *AIToolRegistry {
	registry := &AIToolRegistry{executors: make(map[string]AIToolExecutor, 11)}
	registry.executors["asset.my.list"] = func(ctx context.Context, actor ActorContext, raw map[string]any) (any, error) {
		var filter AssetQueryFilter
		if err := decodeGatewayParameters(raw, &filter); err != nil {
			return nil, err
		}
		if asset == nil {
			return nil, NewDependencyBadGatewayAIError(errors.New("asset query service is unavailable"))
		}
		result, err := asset.ListMyAssets(ctx, actor, filter)
		return result.Items, err
	}
	registry.executors["asset.my.detail"] = func(ctx context.Context, actor ActorContext, raw map[string]any) (any, error) {
		var ref AssetReference
		if err := decodeGatewayParameters(raw, &ref); err != nil {
			return nil, err
		}
		if asset == nil {
			return nil, NewDependencyBadGatewayAIError(errors.New("asset query service is unavailable"))
		}
		return asset.GetMyAssetDetail(ctx, actor, ref)
	}
	registry.executors["asset.my.assignment_history"] = func(ctx context.Context, actor ActorContext, raw map[string]any) (any, error) {
		var ref AssetReference
		if err := decodeGatewayParameters(raw, &ref); err != nil {
			return nil, err
		}
		if asset == nil {
			return nil, NewDependencyBadGatewayAIError(errors.New("asset query service is unavailable"))
		}
		return asset.GetMyAssignmentHistory(ctx, actor, ref)
	}
	registry.executors["asset.my.flow_history"] = func(ctx context.Context, actor ActorContext, raw map[string]any) (any, error) {
		var ref AssetReference
		if err := decodeGatewayParameters(raw, &ref); err != nil {
			return nil, err
		}
		if asset == nil {
			return nil, NewDependencyBadGatewayAIError(errors.New("asset query service is unavailable"))
		}
		return asset.GetMyFlowHistory(ctx, actor, ref)
	}
	registry.executors["asset.scoped.list"] = func(ctx context.Context, actor ActorContext, raw map[string]any) (any, error) {
		var filter AssetQueryFilter
		if err := decodeGatewayParameters(raw, &filter); err != nil {
			return nil, err
		}
		if asset == nil {
			return nil, NewDependencyBadGatewayAIError(errors.New("asset query service is unavailable"))
		}
		result, err := asset.ListScopedAssets(ctx, actor, filter)
		return result.Items, err
	}
	registry.executors["asset.scoped.detail"] = func(ctx context.Context, actor ActorContext, raw map[string]any) (any, error) {
		var ref AssetReference
		if err := decodeGatewayParameters(raw, &ref); err != nil {
			return nil, err
		}
		if asset == nil {
			return nil, NewDependencyBadGatewayAIError(errors.New("asset query service is unavailable"))
		}
		return asset.GetScopedAssetDetail(ctx, actor, ref)
	}
	type keywordLimitParameters struct {
		Keyword string `json:"keyword"`
		Limit   int    `json:"limit"`
	}
	registry.executors["asset.assignable.users"] = func(ctx context.Context, actor ActorContext, raw map[string]any) (any, error) {
		var params keywordLimitParameters
		if err := decodeGatewayParameters(raw, &params); err != nil {
			return nil, err
		}
		if asset == nil {
			return nil, NewDependencyBadGatewayAIError(errors.New("asset query service is unavailable"))
		}
		return asset.ListAssignableUsers(ctx, actor, params.Keyword, params.Limit)
	}
	registry.executors["asset.assignable.departments"] = func(ctx context.Context, actor ActorContext, raw map[string]any) (any, error) {
		if err := decodeGatewayParameters(raw, &struct{}{}); err != nil {
			return nil, err
		}
		if asset == nil {
			return nil, NewDependencyBadGatewayAIError(errors.New("asset query service is unavailable"))
		}
		return asset.ListAssignableDepartments(ctx, actor)
	}
	registry.executors["asset.assignable.locations"] = func(ctx context.Context, actor ActorContext, raw map[string]any) (any, error) {
		if err := decodeGatewayParameters(raw, &struct{}{}); err != nil {
			return nil, err
		}
		if asset == nil {
			return nil, NewDependencyBadGatewayAIError(errors.New("asset query service is unavailable"))
		}
		locations, err := asset.ListAssignableLocations(ctx, actor)
		if err != nil {
			return nil, err
		}
		result := make([]map[string]any, 0, len(locations))
		for _, location := range locations {
			result = append(result, map[string]any{"location": location})
		}
		return result, nil
	}
	type pendingParameters struct {
		Limit int `json:"limit"`
	}
	registry.executors["workflow.my.pending"] = func(ctx context.Context, actor ActorContext, raw map[string]any) (any, error) {
		var params pendingParameters
		if err := decodeGatewayParameters(raw, &params); err != nil {
			return nil, err
		}
		if workflow == nil {
			return nil, NewDependencyBadGatewayAIError(errors.New("workflow query service is unavailable"))
		}
		return workflow.ListMyPending(ctx, actor, params.Limit)
	}
	type workflowDetailParameters struct {
		ID         string `json:"id"`
		WorkflowID string `json:"workflow_id"`
	}
	registry.executors["workflow.my.detail"] = func(ctx context.Context, actor ActorContext, raw map[string]any) (any, error) {
		var params workflowDetailParameters
		if err := decodeGatewayParameters(raw, &params); err != nil {
			return nil, err
		}
		if workflow == nil {
			return nil, NewDependencyBadGatewayAIError(errors.New("workflow query service is unavailable"))
		}
		workflowID := strings.TrimSpace(params.WorkflowID)
		if workflowID == "" {
			workflowID = strings.TrimSpace(params.ID)
		}
		return workflow.GetMyWorkflowDetail(ctx, actor, workflowID)
	}
	return registry
}

func (r *AIToolRegistry) Lookup(implementationKey string) (AIToolExecutor, bool) {
	if r == nil {
		return nil, false
	}
	executor, ok := r.executors[strings.TrimSpace(implementationKey)]
	return executor, ok
}

// IsCompiledAIToolImplementation reports whether an implementation is wired
// into the in-process read or write registry for the declared operation.
func IsCompiledAIToolImplementation(implementationKey, operationType string) bool {
	implementationKey = strings.TrimSpace(implementationKey)
	switch operationType {
	case model.AIToolOperationRead:
		return isStaticReadImplementationKey(implementationKey)
	case model.AIToolOperationWrite:
		_, ok := staticWriteImplementationKeys[implementationKey]
		return ok
	default:
		return false
	}
}

func isStaticReadImplementationKey(key string) bool {
	_, ok := staticReadImplementationKeys[strings.TrimSpace(key)]
	return ok
}

var staticReadImplementationKeys = map[string]struct{}{
	"asset.my.list": {}, "asset.my.detail": {}, "asset.my.assignment_history": {}, "asset.my.flow_history": {},
	"asset.scoped.list": {}, "asset.scoped.detail": {}, "asset.assignable.users": {},
	"asset.assignable.departments": {}, "asset.assignable.locations": {},
	"workflow.my.pending": {}, "workflow.my.detail": {},
}

type GatewayResult struct {
	ToolKey         string           `json:"tool_key"`
	Payload         any              `json:"payload"`
	TrustedEntities SelectedEntities `json:"-"`
}

type AIActionGateway struct {
	db       *gorm.DB
	registry *AIToolRegistry
	policy   *AIPolicyEngine
	proposal *AIActionProposalService
}

func NewAIActionGateway(db *gorm.DB, registry *AIToolRegistry, policy *AIPolicyEngine) *AIActionGateway {
	if policy == nil {
		policy = &AIPolicyEngine{}
	}
	return &AIActionGateway{
		db: db, registry: registry, policy: policy,
		proposal: NewAIActionProposalService(db, NewAssetActionService(db), NewWorkflowActionService(db), policy),
	}
}

func (g *AIActionGateway) PrepareWrite(ctx context.Context, actor ActorContext, toolKey string, raw map[string]any) (ActionConfirmation, error) {
	if g == nil || g.proposal == nil {
		return ActionConfirmation{}, NewDependencyBadGatewayAIError(errors.New("AI write gateway is unavailable"))
	}
	return g.proposal.Prepare(ctx, actor, toolKey, raw)
}

func (g *AIActionGateway) ExecuteRead(ctx context.Context, actor ActorContext, toolKey string, raw map[string]any) (GatewayResult, error) {
	started := time.Now()
	audit := newReadAudit(actor, toolKey, raw)
	reject := func(err error) (GatewayResult, error) {
		var aiErr *AIError
		if !errors.As(err, &aiErr) {
			aiErr = NewDependencyBadGatewayAIError(errors.New("governed read failed"))
			err = aiErr
		}
		audit.PolicyDecision = "denied"
		audit.DenialReason = aiErr.PublicMessage
		audit.ExecutionStatus = "rejected"
		audit.ErrorCode = aiErr.Code
		audit.LatencyMS = time.Since(started).Milliseconds()
		if auditErr := g.persistAudit(ctx, &audit); auditErr != nil {
			return GatewayResult{}, auditErr
		}
		return GatewayResult{}, err
	}
	if g == nil || g.db == nil || g.registry == nil {
		return reject(NewDependencyBadGatewayAIError(errors.New("AI action gateway is unavailable")))
	}
	settings, err := LoadAIToolSettings(g.db)
	if err != nil {
		return reject(err)
	}
	if !settings.ReadEnabled {
		return reject(NewForbiddenAIError(errors.New("AI read tools are disabled")))
	}
	logical, version, err := g.loadExecutableRead(ctx, toolKey)
	if err != nil {
		return reject(err)
	}
	audit.ToolKey = logical.Name
	audit.ToolVersion = version.Version
	audit.OperationType = version.OperationType
	decision := g.policy.AuthorizeTool(actor, *version)
	if !decision.Allowed {
		return reject(NewForbiddenAIError(errors.New(decision.Reason)))
	}
	normalized, err := g.policy.ValidateParameters(*version, raw)
	if err != nil {
		return reject(err)
	}
	executor, ok := g.registry.Lookup(version.ImplementationKey)
	if !ok {
		return reject(NewForbiddenAIError(errors.New("approved implementation is not compiled")))
	}
	payload, err := executor(ctx, actor, normalized)
	if err != nil {
		return reject(err)
	}
	normalizedPayload, err := normalizeGatewayPayload(payload)
	if err != nil {
		return reject(err)
	}
	filtered, err := FilterToolOutput(version.ImplementationKey, version.OutputPolicy, normalizedPayload)
	if err != nil {
		return reject(err)
	}
	trusted, err := trustedGatewayEntities(ctx, g.db, version.ImplementationKey, filtered)
	if err != nil {
		return reject(err)
	}
	audit.PolicyDecision = "allowed"
	audit.ExecutionStatus = "succeeded"
	audit.LatencyMS = time.Since(started).Milliseconds()
	if err := g.persistAudit(ctx, &audit); err != nil {
		return GatewayResult{}, err
	}
	return GatewayResult{ToolKey: logical.Name, Payload: filtered, TrustedEntities: trusted}, nil
}

func trustedGatewayEntities(ctx context.Context, db *gorm.DB, implementationKey string, payload any) (SelectedEntities, error) {
	var entities SelectedEntities
	switch strings.TrimSpace(implementationKey) {
	case "asset.my.detail", "asset.my.assignment_history", "asset.my.flow_history", "asset.scoped.detail":
		assetNo := trustedPayloadString(payload, "asset_no")
		if assetNo == "" {
			return entities, nil
		}
		var asset model.ITAsset
		if err := db.WithContext(ctx).Select("id", "asset_no", "name").Where("asset_no = ?", assetNo).First(&asset).Error; err != nil {
			return entities, assetQueryDependencyError("load trusted gateway asset", err)
		}
		entities.Asset = &SelectedAsset{ID: strconv.FormatInt(asset.ID, 10), AssetNo: asset.AssetNo, Name: asset.Name, Confirmed: true}
	case "workflow.my.detail":
		workflowID := trustedPayloadString(payload, "id")
		if workflowID != "" {
			entities.Workflow = &SelectedWorkflow{
				ID: workflowID, BusinessType: trustedPayloadString(payload, "business_type"),
				Status: trustedPayloadString(payload, "status"), Confirmed: true,
			}
		}
	}
	return entities, nil
}

func trustedPayloadString(payload any, key string) string {
	var object map[string]any
	switch typed := payload.(type) {
	case map[string]any:
		object = typed
	case []map[string]any:
		if len(typed) > 0 {
			object = typed[0]
		}
	case []any:
		if len(typed) > 0 {
			object, _ = typed[0].(map[string]any)
		}
	}
	value, _ := object[key].(string)
	return strings.TrimSpace(value)
}

func (g *AIActionGateway) loadExecutableRead(ctx context.Context, toolKey string) (*model.ToolDefinition, *model.AIToolVersion, error) {
	toolKey = strings.TrimSpace(toolKey)
	if toolKey == "" {
		return nil, nil, NewNotFoundAIError(errors.New("tool key is required"))
	}
	var logical model.ToolDefinition
	if err := g.db.WithContext(ctx).Where("name = ?", toolKey).First(&logical).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, NewNotFoundAIError(errors.New("AI tool is not registered"))
		}
		return nil, nil, NewDependencyBadGatewayAIError(errors.New("AI tool governance is unavailable"))
	}
	if !logical.Enabled || !logical.AIEnabled || logical.ActiveVersionID == nil {
		return nil, nil, NewForbiddenAIError(errors.New("AI tool is not enabled with an active version"))
	}
	var version model.AIToolVersion
	if err := g.db.WithContext(ctx).
		Where("id = ? AND tool_definition_id = ? AND review_status = ?", *logical.ActiveVersionID, logical.ID, model.AIToolReviewApproved).
		First(&version).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, NewForbiddenAIError(errors.New("active AI tool version is not approved"))
		}
		return nil, nil, NewDependencyBadGatewayAIError(errors.New("AI tool governance is unavailable"))
	}
	if version.OperationType != model.AIToolOperationRead || version.ConfirmationRequired {
		return nil, nil, NewForbiddenAIError(errors.New("tool version is not an executable read"))
	}
	return &logical, &version, nil
}

func decodeGatewayParameters(raw map[string]any, target any) error {
	if raw == nil {
		raw = map[string]any{}
	}
	encoded, err := json.Marshal(raw)
	if err != nil {
		return NewInvalidArgumentAIError(errors.New("tool parameters are not JSON-compatible"))
	}
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return NewInvalidArgumentAIError(errors.New("tool parameters have invalid types"))
	}
	return nil
}

func normalizeGatewayPayload(payload any) (any, error) {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, NewDependencyBadGatewayAIError(errors.New("tool result cannot be encoded"))
	}
	var normalized any
	if err := json.Unmarshal(encoded, &normalized); err != nil {
		return nil, NewDependencyBadGatewayAIError(errors.New("tool result cannot be decoded"))
	}
	return normalized, nil
}

func newReadAudit(actor ActorContext, toolKey string, raw map[string]any) model.AIToolAuditLog {
	roles, _ := json.Marshal(actor.EffectiveRoles)
	departments, _ := json.Marshal(actor.DepartmentScopes)
	locations, _ := json.Marshal(actor.LocationScopes)
	keys := make([]string, 0, len(raw))
	for key := range raw {
		keys = append(keys, strings.TrimSpace(key))
	}
	sort.Strings(keys)
	sanitized, _ := json.Marshal(map[string]any{"parameter_keys": keys, "parameter_count": len(keys)})
	return model.AIToolAuditLog{
		TraceID: actor.RequestID, RequestID: actor.RequestID, SessionID: strconv.FormatInt(actor.SessionID, 10),
		UserID: actor.UserID, EffectiveRoles: string(roles), DepartmentScopes: string(departments),
		LocationScopes: string(locations), ToolKey: strings.TrimSpace(toolKey), OperationType: model.AIToolOperationRead,
		SanitizedParams: string(sanitized), ClientIP: actor.ClientIP, UserAgent: actor.UserAgent,
	}
}

func (g *AIActionGateway) persistAudit(ctx context.Context, audit *model.AIToolAuditLog) error {
	if g == nil || g.db == nil || audit == nil {
		return NewDependencyBadGatewayAIError(errors.New("AI audit database is unavailable"))
	}
	if err := g.db.WithContext(ctx).Create(audit).Error; err != nil {
		return NewDependencyBadGatewayAIError(errors.New("AI audit persistence failed"))
	}
	return nil
}
