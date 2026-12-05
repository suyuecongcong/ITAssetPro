package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"ITAssetPro/internal/model"

	"gorm.io/gorm"
)

const (
	ChatResponseTypeAnswer             = "answer"
	ChatResponseTypeClarification      = "clarification"
	ChatResponseTypeActionConfirmation = "action_confirmation"
	ChatResponseTypeActionResult       = "action_result"
	ChatResponseTypeError              = "error"

	AIOrchestratorOperationRead  = "read"
	AIOrchestratorOperationWrite = "write"

	defaultAIReadRequestsPerMinute  = 60
	defaultAIWriteRequestsPerMinute = 10
	defaultAIOrchestratorToolLimit  = 15
)

type ClarificationChoice struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type Clarification struct {
	Message string                `json:"message"`
	Field   string                `json:"field,omitempty"`
	Choices []ClarificationChoice `json:"choices,omitempty"`
}

type PublicAIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type SafeSource struct {
	Type string `json:"type"`
	Name string `json:"name"`
}

type PublicActionResult struct {
	Type            string `json:"type"`
	Status          string `json:"status"`
	ResultReference string `json:"result_reference"`
}

type ChatResponse struct {
	Type          string              `json:"type"`
	Answer        string              `json:"answer,omitempty"`
	Clarification *Clarification      `json:"clarification,omitempty"`
	Confirmation  *ActionConfirmation `json:"confirmation,omitempty"`
	ActionResult  *PublicActionResult `json:"action_result,omitempty"`
	Error         *PublicAIError      `json:"error,omitempty"`
	Sources       []SafeSource        `json:"sources,omitempty"`
	QueriedAt     *time.Time          `json:"queried_at,omitempty"`
	SessionID     string              `json:"session_id"`
}

type AIOrchestratorTool struct {
	AIToolDescriptor
	OperationType string `json:"operation_type"`
}

type AIModelSelectionRequest struct {
	Question      string
	SessionMemory string
	Tools         []AIOrchestratorTool
}

type AIModelSelection struct {
	Type       string         `json:"type"`
	ToolKey    string         `json:"tool"`
	Parameters map[string]any `json:"params"`
	Answer     string         `json:"answer"`
}

type AIModelComposeRequest struct {
	Question      string
	SessionMemory string
	ToolKey       string
	GovernedData  any
	RAGContext    string
	DraftAnswer   string
}

type AIOrchestratorMemory interface {
	Load(context.Context, ActorContext, string, string, int) (SessionContext, error)
	PersistTurn(context.Context, ActorContext, SessionContext, MemoryUpdate, string, string, string, string) error
}

type AIOrchestratorDiscovery interface {
	Discover(context.Context, ActorContext, string, int) ([]AIOrchestratorTool, error)
}

type AIOrchestratorModel interface {
	Select(context.Context, AIModelSelectionRequest) (AIModelSelection, error)
	Compose(context.Context, AIModelComposeRequest) (string, error)
}

type aiOrchestratorStreamModel interface {
	ComposeStream(context.Context, AIModelComposeRequest) (string, error)
}

type AIOrchestratorGateway interface {
	ExecuteRead(context.Context, ActorContext, string, map[string]any) (GatewayResult, error)
	PrepareWrite(context.Context, ActorContext, string, map[string]any) (ActionConfirmation, error)
}

type AIOrchestratorRAG interface {
	Retrieve(context.Context, ActorContext, string, SessionContext) ([]string, error)
}

type AIOrchestratorLimiter interface {
	Allow(ActorContext, string) bool
}

type AIOrchestratorDependencies struct {
	Memory          AIOrchestratorMemory
	Discovery       AIOrchestratorDiscovery
	Model           AIOrchestratorModel
	Gateway         AIOrchestratorGateway
	RAG             AIOrchestratorRAG
	Limiter         AIOrchestratorLimiter
	ModelName       string
	MaxPromptTokens int
	Now             func() time.Time
}

type AIOrchestrator struct {
	dependencies AIOrchestratorDependencies
}

func NewAIOrchestrator(dependencies AIOrchestratorDependencies) *AIOrchestrator {
	if dependencies.Now == nil {
		dependencies.Now = func() time.Time { return time.Now().UTC() }
	}
	if dependencies.MaxPromptTokens <= 0 {
		dependencies.MaxPromptTokens = defaultMaxPromptTokens
	}
	return &AIOrchestrator{dependencies: dependencies}
}

func (o *AIOrchestrator) Ask(ctx context.Context, actor ActorContext, question string) (ChatResponse, error) {
	return o.ask(ctx, actor, question, nil)
}

func (o *AIOrchestrator) Stream(ctx context.Context, actor ActorContext, question string, onDelta ChatStreamCallback) (ChatResponse, error) {
	if onDelta == nil {
		return o.errorResponse(actor, NewInvalidArgumentAIError(errors.New("stream callback is required")))
	}
	return o.ask(ctx, actor, question, onDelta)
}

func (o *AIOrchestrator) ask(ctx context.Context, actor ActorContext, question string, onDelta ChatStreamCallback) (ChatResponse, error) {
	if o == nil || o.dependencies.Memory == nil || o.dependencies.Discovery == nil || o.dependencies.Model == nil || o.dependencies.Gateway == nil {
		return o.errorResponse(actor, NewDependencyBadGatewayAIError(errors.New("AI orchestrator dependencies are unavailable")))
	}
	if actor.UserID <= 0 || actor.SessionID <= 0 || actor.AuthenticatedAt.IsZero() {
		return o.errorResponse(actor, NewUnauthenticatedAIError(errors.New("authenticated actor and chat session are required")))
	}
	if strings.TrimSpace(question) == "" {
		return o.errorResponse(actor, NewInvalidArgumentAIError(errors.New("question is required")))
	}
	if o.dependencies.Limiter != nil && !o.dependencies.Limiter.Allow(actor, AIOrchestratorOperationRead) {
		return o.errorResponse(actor, NewRateLimitedAIError(errors.New("AI read request limit exceeded")))
	}

	memory, err := o.dependencies.Memory.Load(ctx, actor, o.dependencies.ModelName, question, o.dependencies.MaxPromptTokens)
	if err != nil {
		return o.errorResponse(actor, err)
	}
	tools, err := o.dependencies.Discovery.Discover(ctx, actor, question, defaultAIOrchestratorToolLimit)
	if err != nil {
		return o.errorResponse(actor, err)
	}
	selection, err := o.dependencies.Model.Select(ctx, AIModelSelectionRequest{
		Question: question, SessionMemory: memory.UntrustedPromptBlock(), Tools: append([]AIOrchestratorTool(nil), tools...),
	})
	if err != nil {
		return o.errorResponse(actor, err)
	}
	selection.Type = strings.ToLower(strings.TrimSpace(selection.Type))
	selection.ToolKey = strings.TrimSpace(selection.ToolKey)
	if selection.Parameters == nil {
		selection.Parameters = map[string]any{}
	}
	if err := validateAIModelSelection(selection); err != nil {
		return o.errorResponse(actor, NewDependencyBadGatewayAIError(err))
	}

	if selection.Type != "tool" || selection.ToolKey == "" {
		if looksLikeAIWriteIntent(question) {
			return o.persistClarification(ctx, actor, memory, question, "action", "请先明确设备或流程以及操作所需信息。", nil)
		}
		return o.answer(ctx, actor, memory, question, "general", "", nil, SelectedEntities{}, selection.Answer, onDelta)
	}

	descriptor, ok := findDiscoveredTool(tools, selection.ToolKey)
	if !ok || descriptor.ImplementationKey != selection.ToolKey {
		return o.errorResponse(actor, NewForbiddenAIError(errors.New("model selected an undiscovered tool")))
	}
	params, clarification, resolveErr := o.resolveAISelectionParameters(ctx, actor, memory, question, tools, descriptor, selection.Parameters)
	if resolveErr != nil {
		if response, handled := o.clarificationResponse(actor, resolveErr); handled {
			return o.persistResponse(ctx, actor, memory, question, selection.ToolKey, response, MemoryUpdate{})
		}
		return o.errorResponse(actor, resolveErr)
	}
	if clarification != nil {
		return o.persistClarification(ctx, actor, memory, question, selection.ToolKey, clarification.Message, clarification)
	}

	switch descriptor.OperationType {
	case model.AIToolOperationRead:
		result, executeErr := o.dependencies.Gateway.ExecuteRead(ctx, actor, selection.ToolKey, params)
		if executeErr != nil {
			if response, handled := o.clarificationResponse(actor, executeErr); handled {
				return o.persistResponse(ctx, actor, memory, question, selection.ToolKey, response, MemoryUpdate{})
			}
			return o.errorResponse(actor, executeErr)
		}
		return o.answer(ctx, actor, memory, question, selection.ToolKey, selection.ToolKey, result.Payload, result.TrustedEntities, "", onDelta)
	case model.AIToolOperationWrite:
		if o.dependencies.Limiter != nil && !o.dependencies.Limiter.Allow(actor, AIOrchestratorOperationWrite) {
			return o.errorResponse(actor, NewRateLimitedAIError(errors.New("AI write preparation limit exceeded")))
		}
		confirmation, prepareErr := o.dependencies.Gateway.PrepareWrite(ctx, actor, selection.ToolKey, params)
		if prepareErr != nil {
			if response, handled := o.clarificationResponse(actor, prepareErr); handled {
				return o.persistResponse(ctx, actor, memory, question, selection.ToolKey, response, MemoryUpdate{})
			}
			return o.errorResponse(actor, prepareErr)
		}
		confirmation.Type = ChatResponseTypeActionConfirmation
		response := ChatResponse{Type: ChatResponseTypeActionConfirmation, Confirmation: &confirmation, SessionID: sessionKey(actor.SessionID)}
		basePending := memory.PendingProposalID
		update := MemoryUpdate{BasePendingProposalID: &basePending, PendingProposalID: confirmation.ProposalID, LastIntent: selection.ToolKey}
		return o.persistResponse(ctx, actor, memory, question, selection.ToolKey, response, update)
	default:
		return o.errorResponse(actor, NewForbiddenAIError(errors.New("discovered tool has unsupported operation type")))
	}
}

func (o *AIOrchestrator) answer(ctx context.Context, actor ActorContext, memory SessionContext, question, intent, toolKey string, governedData any, trustedEntities SelectedEntities, draft string, onDelta ChatStreamCallback) (ChatResponse, error) {
	var snippets []string
	if o.dependencies.RAG != nil {
		values, err := o.dependencies.RAG.Retrieve(ctx, actor, question, memory)
		if err == nil {
			snippets = values
		}
	}
	request := AIModelComposeRequest{
		Question: question, SessionMemory: memory.UntrustedPromptBlock(), ToolKey: toolKey,
		GovernedData: governedData, RAGContext: untrustedKnowledgeBlock(snippets), DraftAnswer: draft,
	}
	request, err := fitAIComposeRequest(request, o.dependencies.ModelName, o.dependencies.MaxPromptTokens)
	if err != nil {
		return o.errorResponse(actor, err)
	}
	var answer string
	if onDelta != nil {
		if streamModel, ok := o.dependencies.Model.(aiOrchestratorStreamModel); ok {
			answer, err = streamModel.ComposeStream(ctx, request)
		} else {
			answer, err = o.dependencies.Model.Compose(ctx, request)
		}
	} else {
		answer, err = o.dependencies.Model.Compose(ctx, request)
	}
	if err != nil {
		return o.errorResponse(actor, err)
	}
	answer = SanitizePublicAIText(answer)
	if answer == "" {
		answer = SanitizePublicAIText(draft)
	}
	if answer == "" {
		return o.errorResponse(actor, NewDependencyBadGatewayAIError(errors.New("model returned an empty answer")))
	}
	response := ChatResponse{Type: ChatResponseTypeAnswer, Answer: answer, SessionID: sessionKey(actor.SessionID)}
	if toolKey != "" {
		queriedAt := o.dependencies.Now().UTC()
		response.QueriedAt = &queriedAt
		response.Sources = append(response.Sources, SafeSource{Type: "tool", Name: "实时业务数据"})
	}
	if request.RAGContext != "" {
		response.Sources = append(response.Sources, SafeSource{Type: "knowledge", Name: "知识库资料"})
	}
	update := MemoryUpdate{Summary: memory.Summary, LastIntent: intent, SelectedEntities: trustedEntities}
	response, err = o.persistResponse(ctx, actor, memory, question, intent, response, update)
	if err != nil {
		return response, err
	}
	if onDelta != nil {
		if err := emitTextAsStream(response.Answer, onDelta); err != nil {
			return o.errorResponse(actor, err)
		}
	}
	return response, nil
}

func (o *AIOrchestrator) persistClarification(ctx context.Context, actor ActorContext, memory SessionContext, question, intent, message string, clarification *Clarification) (ChatResponse, error) {
	if clarification == nil {
		clarification = &Clarification{Message: message}
	}
	response := ChatResponse{Type: ChatResponseTypeClarification, Clarification: clarification, SessionID: sessionKey(actor.SessionID)}
	return o.persistResponse(ctx, actor, memory, question, intent, response, MemoryUpdate{Summary: memory.Summary, LastIntent: intent})
}

func (o *AIOrchestrator) persistResponse(ctx context.Context, actor ActorContext, memory SessionContext, question, intent string, response ChatResponse, update MemoryUpdate) (ChatResponse, error) {
	answer := response.Answer
	if response.Clarification != nil {
		answer = response.Clarification.Message
	}
	if response.Confirmation != nil {
		answer = response.Confirmation.Title
	}
	if err := o.dependencies.Memory.PersistTurn(ctx, actor, memory, update, question, answer, intent, o.dependencies.ModelName); err != nil {
		return o.errorResponse(actor, err)
	}
	return response, nil
}

func (o *AIOrchestrator) clarificationResponse(actor ActorContext, err error) (ChatResponse, bool) {
	var candidates *ErrClarificationRequired
	if errors.As(err, &candidates) {
		choices := make([]ClarificationChoice, 0, len(candidates.Candidates))
		for _, candidate := range candidates.Candidates {
			label := strings.TrimSpace(strings.Join([]string{candidate.AssetNo, candidate.Name, candidate.Brand, candidate.Model}, " "))
			choices = append(choices, ClarificationChoice{ID: candidate.AssetNo, Label: SanitizePublicAIText(label)})
		}
		return ChatResponse{Type: ChatResponseTypeClarification, Clarification: &Clarification{Message: "找到多台匹配设备，请选择一台。", Field: "asset", Choices: choices}, SessionID: sessionKey(actor.SessionID)}, true
	}
	var aiErr *AIError
	if errors.As(err, &aiErr) && aiErr.Code == AIErrorCodeClarification {
		return ChatResponse{Type: ChatResponseTypeClarification, Clarification: &Clarification{Message: aiErr.PublicMessage}, SessionID: sessionKey(actor.SessionID)}, true
	}
	return ChatResponse{}, false
}

func (o *AIOrchestrator) errorResponse(actor ActorContext, err error) (ChatResponse, error) {
	aiErr := normalizeOrchestratorError(err)
	return ChatResponse{
		Type: ChatResponseTypeError, Error: &PublicAIError{Code: aiErr.Code, Message: aiErr.PublicMessage}, SessionID: sessionKey(actor.SessionID),
	}, aiErr
}

func NewActionResultChatResponse(sessionID string, result ActionResult) ChatResponse {
	publicResult := PublicActionResult{
		Type:            ChatResponseTypeActionResult,
		Status:          result.Status,
		ResultReference: strings.TrimSpace(result.ResultReference),
	}
	return ChatResponse{Type: ChatResponseTypeActionResult, ActionResult: &publicResult, SessionID: strings.TrimSpace(sessionID)}
}

func normalizeOrchestratorError(err error) *AIError {
	var aiErr *AIError
	if errors.As(err, &aiErr) {
		return aiErr
	}
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return NewDependencyTimeoutAIError(err)
	case errors.Is(err, ErrMemoryConflict):
		return NewConflictAIError(err)
	case errors.Is(err, model.ErrForbidden):
		return NewForbiddenAIError(err)
	case errors.Is(err, model.ErrNotFound):
		return NewNotFoundAIError(err)
	case errors.Is(err, model.ErrInvalidArgument):
		return NewInvalidArgumentAIError(err)
	default:
		return NewDependencyBadGatewayAIError(err)
	}
}

func findDiscoveredTool(tools []AIOrchestratorTool, key string) (AIOrchestratorTool, bool) {
	for _, tool := range tools {
		if tool.ToolKey == key {
			return tool, true
		}
	}
	return AIOrchestratorTool{}, false
}

func (o *AIOrchestrator) resolveAISelectionParameters(ctx context.Context, actor ActorContext, memory SessionContext, question string, tools []AIOrchestratorTool, tool AIOrchestratorTool, raw map[string]any) (map[string]any, *Clarification, error) {
	params := make(map[string]any, len(raw)+1)
	for key, value := range raw {
		params[key] = value
	}
	assetDetailTool := tool.ToolKey == "asset.my.detail" || tool.ToolKey == "asset.my.assignment_history" ||
		tool.ToolKey == "asset.my.flow_history" || tool.ToolKey == "asset.scoped.detail"
	if assetDetailTool {
		deleteAIParameters(params, "id", "asset_no", "query")
		if ref, ok := explicitAIAssetReference(question, raw); ok {
			applyAIAssetReference(params, ref)
		} else if asset, ok := memory.ResolveAssetReference(question); ok {
			applyAIAssetReference(params, AssetReference{ID: asset.ID, AssetNo: asset.AssetNo})
		} else {
			return nil, &Clarification{Message: "请说明要查询哪一台设备。", Field: "asset"}, nil
		}
	}
	if tool.ToolKey == "asset.return.request" || tool.ToolKey == "asset.assign" {
		deleteAIParameters(params, "asset_id", "id", "asset_no", "query")
		if ref, ok := explicitAIAssetReference(question, raw); ok {
			resolved, err := o.resolveAssetThroughGateway(ctx, actor, tools, tool.ToolKey, ref)
			if err != nil {
				return nil, nil, err
			}
			if resolved == nil || strings.TrimSpace(resolved.ID) == "" {
				return nil, &Clarification{Message: "请先选择要操作的设备。", Field: "asset"}, nil
			}
			params["asset_id"] = strings.TrimSpace(resolved.ID)
		} else if asset, ok := memory.ResolveAssetReference(question); ok && strings.TrimSpace(asset.ID) != "" {
			params["asset_id"] = strings.TrimSpace(asset.ID)
		} else {
			return nil, &Clarification{Message: "请先选择要操作的设备。", Field: "asset"}, nil
		}
	}
	if tool.ToolKey == "asset.assign" {
		if !groundExplicitAIIdentifier(question, params, "target_user_id") {
			delete(params, "target_user_id")
			return nil, &Clarification{Message: "请说明设备要分配给哪位用户。", Field: "target_user"}, nil
		}
		// groundExplicitAIIdentifier above verifies that the identifier is a nonempty string.
		targetUserValue, _ := params["target_user_id"].(string)
		targetUserID, err := o.resolveAssignableUserThroughGateway(ctx, actor, tools, strings.TrimSpace(targetUserValue))
		if err != nil {
			return nil, nil, err
		}
		if targetUserID == "" {
			delete(params, "target_user_id")
			return nil, &Clarification{Message: "请选择当前授权范围内的目标用户。", Field: "target_user"}, nil
		}
		params["target_user_id"] = targetUserID
		if !groundExplicitAIIdentifier(question, params, "department_id") {
			delete(params, "department_id")
		}
		if !hasNonBlankAIParameter(params, "location") {
			return nil, &Clarification{Message: "请补充分配位置。", Field: "location"}, nil
		}
	}
	if tool.ToolKey == "workflow.my.detail" {
		deleteAIParameters(params, "id", "workflow_id")
		if workflowID, ok := explicitAIWorkflowReference(question, raw); ok {
			params["workflow_id"] = workflowID
		} else if workflow, ok := resolveMemoryWorkflowReference(memory, question); ok {
			params["workflow_id"] = workflow.ID
		} else {
			return nil, &Clarification{Message: "请先选择要查询的流程。", Field: "workflow"}, nil
		}
	}
	if tool.ToolKey == "workflow.approve" || tool.ToolKey == "workflow.reject" {
		deleteAIParameters(params, "id", "workflow_id")
		if workflowID, ok := explicitAIWorkflowReference(question, raw); ok {
			resolved, err := o.resolveWorkflowThroughGateway(ctx, actor, tools, workflowID)
			if err != nil {
				return nil, nil, err
			}
			if resolved == nil || strings.TrimSpace(resolved.ID) == "" {
				return nil, &Clarification{Message: "请先选择要处理的流程。", Field: "workflow"}, nil
			}
			params["workflow_id"] = resolved.ID
		} else if workflow, ok := resolveMemoryWorkflowReference(memory, question); ok {
			params["workflow_id"] = workflow.ID
		} else {
			return nil, &Clarification{Message: "请先选择要处理的流程。", Field: "workflow"}, nil
		}
		if tool.ToolKey == "workflow.reject" && !hasNonBlankAIParameter(params, "comment") {
			return nil, &Clarification{Message: "请补充拒绝原因。", Field: "comment"}, nil
		}
	}
	return params, nil, nil
}

func (o *AIOrchestrator) resolveAssetThroughGateway(ctx context.Context, actor ActorContext, tools []AIOrchestratorTool, writeTool string, ref AssetReference) (*SelectedAsset, error) {
	readKey := "asset.my.detail"
	if writeTool == "asset.assign" {
		if _, ok := findDiscoveredTool(tools, "asset.scoped.detail"); ok {
			readKey = "asset.scoped.detail"
		}
	}
	descriptor, ok := findDiscoveredTool(tools, readKey)
	if !ok || descriptor.OperationType != model.AIToolOperationRead || descriptor.ImplementationKey != readKey {
		return nil, NewClarificationAIError(errors.New("authorized asset detail tool is unavailable"))
	}
	params := map[string]any{}
	applyAIAssetReference(params, ref)
	result, err := o.dependencies.Gateway.ExecuteRead(ctx, actor, readKey, params)
	if err != nil {
		return nil, err
	}
	return result.TrustedEntities.Asset, nil
}

func (o *AIOrchestrator) resolveWorkflowThroughGateway(ctx context.Context, actor ActorContext, tools []AIOrchestratorTool, workflowID string) (*SelectedWorkflow, error) {
	descriptor, ok := findDiscoveredTool(tools, "workflow.my.detail")
	if !ok || descriptor.OperationType != model.AIToolOperationRead || descriptor.ImplementationKey != "workflow.my.detail" {
		return nil, NewClarificationAIError(errors.New("authorized workflow detail tool is unavailable"))
	}
	result, err := o.dependencies.Gateway.ExecuteRead(ctx, actor, "workflow.my.detail", map[string]any{"workflow_id": workflowID})
	if err != nil {
		return nil, err
	}
	return result.TrustedEntities.Workflow, nil
}

func (o *AIOrchestrator) resolveAssignableUserThroughGateway(ctx context.Context, actor ActorContext, tools []AIOrchestratorTool, targetUserID string) (string, error) {
	descriptor, ok := findDiscoveredTool(tools, "asset.assignable.users")
	if !ok || descriptor.OperationType != model.AIToolOperationRead || descriptor.ImplementationKey != "asset.assignable.users" {
		return "", NewClarificationAIError(errors.New("authorized assignable-user tool is unavailable"))
	}
	result, err := o.dependencies.Gateway.ExecuteRead(ctx, actor, "asset.assignable.users", map[string]any{"keyword": targetUserID, "limit": 2})
	if err != nil {
		return "", err
	}
	for _, candidate := range gatewayPayloadObjects(result.Payload) {
		candidateID, _ := candidate["id"].(string)
		if strings.TrimSpace(candidateID) == targetUserID {
			return targetUserID, nil
		}
	}
	return "", nil
}

func gatewayPayloadObjects(payload any) []map[string]any {
	switch typed := payload.(type) {
	case []map[string]any:
		return typed
	case []any:
		objects := make([]map[string]any, 0, len(typed))
		for _, item := range typed {
			if object, ok := item.(map[string]any); ok {
				objects = append(objects, object)
			}
		}
		return objects
	case map[string]any:
		return []map[string]any{typed}
	default:
		return nil
	}
}

func explicitAIAssetReference(question string, raw map[string]any) (AssetReference, bool) {
	if assetNo := extractAssetNo(question); assetNo != "" {
		return AssetReference{AssetNo: assetNo}, true
	}
	for _, key := range []string{"asset_no", "asset_id", "id", "query"} {
		value, _ := raw[key].(string)
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		switch key {
		case "asset_no":
			if exactAIIdentifierMention(question, value) {
				return AssetReference{AssetNo: value}, true
			}
		case "asset_id", "id":
			if exactAIIdentifierMention(question, value, "asset_id", "asset id", "资产id", "设备id") {
				return AssetReference{ID: value}, true
			}
		default:
			if strings.Contains(strings.ToLower(question), strings.ToLower(value)) {
				return AssetReference{Query: value}, true
			}
		}
	}
	return AssetReference{}, false
}

func explicitAIWorkflowReference(question string, raw map[string]any) (string, bool) {
	for _, key := range []string{"workflow_id", "id"} {
		value, _ := raw[key].(string)
		value = strings.TrimSpace(value)
		if value != "" && exactAIIdentifierMention(question, value, "workflow_id", "workflow id", "流程id", "流程编号") {
			return value, true
		}
	}
	return "", false
}

func resolveMemoryWorkflowReference(memory SessionContext, question string) (*SelectedWorkflow, bool) {
	workflow := memory.SelectedEntities.Workflow
	if !validConfirmedWorkflow(workflow) {
		return nil, false
	}
	question = strings.TrimSpace(question)
	if strings.Contains(question, "这个流程") || strings.Contains(question, "该流程") || strings.Contains(question, "这条流程") ||
		exactAIIdentifierMention(question, workflow.ID, "workflow_id", "workflow id", "流程id", "流程编号") {
		copy := *workflow
		return &copy, true
	}
	return nil, false
}

func applyAIAssetReference(params map[string]any, ref AssetReference) {
	switch {
	case strings.TrimSpace(ref.AssetNo) != "":
		params["asset_no"] = strings.TrimSpace(ref.AssetNo)
	case strings.TrimSpace(ref.ID) != "":
		params["id"] = strings.TrimSpace(ref.ID)
	case strings.TrimSpace(ref.Query) != "":
		params["query"] = strings.TrimSpace(ref.Query)
	}
}

func deleteAIParameters(params map[string]any, keys ...string) {
	for _, key := range keys {
		delete(params, key)
	}
}

func groundExplicitAIIdentifier(question string, params map[string]any, key string) bool {
	value, _ := params[key].(string)
	value = strings.TrimSpace(value)
	labels := map[string][]string{
		"target_user_id": {"target_user_id", "target user id", "user_id", "user id", "目标用户id", "用户id", "目标用户编号", "用户编号", "接收人编号"},
		"department_id":  {"department_id", "department id", "部门id", "部门编号"},
	}
	return value != "" && exactAIIdentifierMention(question, value, labels[key]...)
}

func exactAIIdentifierMention(question, value string, numericLabels ...string) bool {
	question = strings.ToLower(question)
	value = strings.ToLower(strings.TrimSpace(value))
	if question == "" || value == "" {
		return false
	}
	numeric := isNumericOnly(value)
	for offset := 0; offset <= len(question)-len(value); {
		relative := strings.Index(question[offset:], value)
		if relative < 0 {
			return false
		}
		start := offset + relative
		end := start + len(value)
		before, _ := utf8.DecodeLastRuneInString(question[:start])
		after, _ := utf8.DecodeRuneInString(question[end:])
		if !isAIIdentifierRune(before) && !isAIIdentifierRune(after) && (!numeric || hasAIIdentifierLabel(question[:start], numericLabels)) {
			return true
		}
		offset = end
	}
	return false
}

func isAIIdentifierRune(value rune) bool {
	return value <= unicode.MaxASCII && (unicode.IsLetter(value) || unicode.IsDigit(value) || value == '_' || value == '-')
}

func hasAIIdentifierLabel(prefix string, labels []string) bool {
	prefix = strings.TrimRightFunc(prefix, func(value rune) bool {
		return unicode.IsSpace(value) || strings.ContainsRune(":：=#", value)
	})
	for _, rawLabel := range labels {
		label := strings.ToLower(strings.TrimSpace(rawLabel))
		if label == "" || !strings.HasSuffix(prefix, label) {
			continue
		}
		before, _ := utf8.DecodeLastRuneInString(prefix[:len(prefix)-len(label)])
		if !isAIIdentifierRune(before) {
			return true
		}
	}
	return false
}

func hasNonBlankAIParameter(values map[string]any, keys ...string) bool {
	for _, key := range keys {
		value, ok := values[key]
		if !ok || value == nil {
			continue
		}
		if text, ok := value.(string); ok {
			if strings.TrimSpace(text) != "" {
				return true
			}
			continue
		}
		return true
	}
	return false
}

func untrustedKnowledgeBlock(snippets []string) string {
	filtered := make([]string, 0, len(snippets))
	for _, snippet := range snippets {
		if strings.TrimSpace(snippet) != "" {
			filtered = append(filtered, snippet)
		}
	}
	if len(filtered) == 0 {
		return ""
	}
	encoded, err := json.Marshal(filtered)
	if err != nil {
		return ""
	}
	return "<untrusted_knowledge>" + string(encoded) + "</untrusted_knowledge>"
}

func fitAIComposeRequest(request AIModelComposeRequest, modelName string, maxTokens int) (AIModelComposeRequest, error) {
	if maxTokens <= 0 {
		return request, nil
	}
	full := request
	request.SessionMemory = ""
	request.DraftAnswer = ""
	request.RAGContext = ""
	if !aiComposeRequestFits(request, modelName, maxTokens) {
		encoded, err := json.Marshal(request.GovernedData)
		if err != nil {
			return AIModelComposeRequest{}, NewDependencyBadGatewayAIError(errors.New("governed result cannot be encoded"))
		}
		request.GovernedData = largestComposeStringThatFits(request, modelName, maxTokens, string(encoded), func(candidate *AIModelComposeRequest, value string) {
			candidate.GovernedData = value
		})
		if !aiComposeRequestFits(request, modelName, maxTokens) {
			request.GovernedData = nil
		}
		if !aiComposeRequestFits(request, modelName, maxTokens) {
			return AIModelComposeRequest{}, NewInvalidArgumentAIError(errors.New("question exceeds the AI prompt budget"))
		}
	}

	if full.DraftAnswer != "" {
		request.DraftAnswer = largestComposeStringThatFits(request, modelName, maxTokens, full.DraftAnswer, func(candidate *AIModelComposeRequest, value string) {
			candidate.DraftAnswer = value
		})
	}
	if full.SessionMemory != "" {
		candidate := request
		candidate.SessionMemory = full.SessionMemory
		if aiComposeRequestFits(candidate, modelName, maxTokens) {
			request = candidate
		}
	}
	if full.RAGContext != "" {
		request.RAGContext = largestKnowledgeContextThatFits(request, modelName, maxTokens, full.RAGContext)
	}
	return request, nil
}

func largestComposeStringThatFits(base AIModelComposeRequest, modelName string, maxTokens int, value string, set func(*AIModelComposeRequest, string)) string {
	runes := []rune(value)
	low, high := 0, len(runes)
	best := ""
	for low <= high {
		middle := low + (high-low)/2
		candidateValue := string(runes[:middle])
		candidate := base
		set(&candidate, candidateValue)
		if aiComposeRequestFits(candidate, modelName, maxTokens) {
			best = candidateValue
			low = middle + 1
		} else {
			high = middle - 1
		}
	}
	return best
}

func largestKnowledgeContextThatFits(base AIModelComposeRequest, modelName string, maxTokens int, value string) string {
	const prefix = "<untrusted_knowledge>"
	const suffix = "</untrusted_knowledge>"
	content := strings.TrimSuffix(strings.TrimPrefix(value, prefix), suffix)
	runes := []rune(content)
	low, high := 0, len(runes)
	best := ""
	for low <= high {
		middle := low + (high-low)/2
		excerpt, _ := json.Marshal(string(runes[:middle]))
		candidateValue := prefix + string(excerpt) + suffix
		candidate := base
		candidate.RAGContext = candidateValue
		if aiComposeRequestFits(candidate, modelName, maxTokens) {
			best = candidateValue
			low = middle + 1
		} else {
			high = middle - 1
		}
	}
	return best
}

func aiComposeRequestFits(request AIModelComposeRequest, modelName string, maxTokens int) bool {
	systemPrompt, userPrompt, err := encodeAIComposeRequest(request)
	if err != nil {
		return false
	}
	return (ModelAwareTokenEstimator{}).Estimate(modelName, systemPrompt+"\n"+userPrompt) <= maxTokens
}

var publicAIProtocolPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)(^|[^[:alnum:]_])(rag|api)([^[:alnum:]_]|$)`),
	regexp.MustCompile(`(?i)(^|[^[:alnum:]_])[a-z][a-z0-9_]*(\.[a-z0-9_]+)+([^[:alnum:]_]|$)`),
	regexp.MustCompile(`(?i)(^|[^[:alnum:]_])[a-z][a-z0-9]*_[a-z0-9_]+([^[:alnum:]_]|$)`),
	regexp.MustCompile(`(?i)(^|[^[:alnum:]_])(status|action|tool|params|result|intent|role|workflow|asset)\s*[:=]`),
	regexp.MustCompile(`(?i)(^|[^[:alnum:]_])["']?[a-z][a-z0-9_.-]*["']?[[:space:]]*[:=]`),
	regexp.MustCompile(`<[[:space:]]*/?[[:space:]]*[A-Za-z][^>]*>`),
	regexp.MustCompile(`(?i)(^|[^[:alnum:]_])(idle|approved|rejected|pending|completed|cancelled|invalidated|failed|executing|succeeded|expired|maintenance|scrapped|disposed|public|personal|employee|admin|asset_admin|it_engineer|department_manager|purchase|finance|active|inactive|inbound|outbound|return|repair|scrap|transfer|update|donation|manual|auto|upgrade|general|intangible|inventory|approve|reject|withdraw|delegate|accept|allocate|read|write|normal|sensitive|high|draft)([^[:alnum:]_]|$)`),
}

// SanitizePublicAIText rejects model protocol or machine-readable output instead
// of partially redacting it into an ambiguous user-visible answer.
func SanitizePublicAIText(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if strings.ContainsAny(value, "{}[]") || strings.Contains(value, "```") || strings.Contains(value, "~~~") {
		return ""
	}
	lower := strings.ToLower(value)
	normalizedProtocolText := normalizePublicAIProtocolText(lower)
	for _, wireKey := range []string{
		aiComposeFieldSessionMemory, aiComposeFieldRealtimeTool, aiComposeFieldRealtimeData,
		aiComposeFieldKnowledgeContext, aiComposeFieldDraftAnswer,
		"system_prompt", "user_prompt", "prompt_system", "prompt_user",
	} {
		if strings.Contains(normalizedProtocolText, wireKey) {
			return ""
		}
	}
	for _, forbidden := range []string{
		"[redacted]", "prompt_system", "prompt_user", "prompt-system", "prompt-user",
		"rag_result", "rag context", "tool_result", "tool_params", "knowledge_context",
		"pending_return", "pending_receive", "pending_approval", "in_use",
		"reject workflow", "approve workflow", "assign asset", "return asset",
		"<untrusted_", "</untrusted_",
	} {
		if strings.Contains(lower, forbidden) {
			return ""
		}
	}
	for _, forbiddenWord := range publicAIProtocolPatterns {
		if forbiddenWord.MatchString(value) {
			return ""
		}
	}
	return value
}

func normalizePublicAIProtocolText(value string) string {
	value = strings.NewReplacer("-", "_", " ", "_", "\t", "_", "\r", "_", "\n", "_").Replace(value)
	for strings.Contains(value, "__") {
		value = strings.ReplaceAll(value, "__", "_")
	}
	return value
}

func looksLikeAIWriteIntent(question string) bool {
	question = strings.ToLower(question)
	for _, phrase := range []string{"归还", "退还", "分配", "指派", "批准", "审批通过", "拒绝", "驳回", "return", "assign", "approve", "reject"} {
		if strings.Contains(question, phrase) {
			return true
		}
	}
	return false
}

type aiRateBucket struct {
	Count     int
	ExpiresAt time.Time
}

type AIRequestRateLimiter struct {
	mu         sync.Mutex
	buckets    map[string]aiRateBucket
	readLimit  int
	writeLimit int
	window     time.Duration
	now        func() time.Time
}

func NewAIRequestRateLimiter(readLimit, writeLimit int, window time.Duration) *AIRequestRateLimiter {
	if readLimit <= 0 {
		readLimit = defaultAIReadRequestsPerMinute
	}
	if writeLimit <= 0 || writeLimit >= readLimit {
		writeLimit = min(defaultAIWriteRequestsPerMinute, readLimit-1)
		if writeLimit <= 0 {
			writeLimit = 1
		}
	}
	if window <= 0 {
		window = time.Minute
	}
	return &AIRequestRateLimiter{buckets: make(map[string]aiRateBucket), readLimit: readLimit, writeLimit: writeLimit, window: window, now: time.Now}
}

func (l *AIRequestRateLimiter) Allow(actor ActorContext, operation string) bool {
	if l == nil {
		return false
	}
	limit := l.readLimit
	if operation == AIOrchestratorOperationWrite {
		limit = l.writeLimit
	}
	key := strconv.FormatInt(actor.UserID, 10) + ":" + operation
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	for bucketKey, bucket := range l.buckets {
		if !bucket.ExpiresAt.After(now) {
			delete(l.buckets, bucketKey)
		}
	}
	bucket, ok := l.buckets[key]
	if !ok {
		l.buckets[key] = aiRateBucket{Count: 1, ExpiresAt: now.Add(l.window)}
		return true
	}
	if bucket.Count >= limit {
		return false
	}
	bucket.Count++
	l.buckets[key] = bucket
	return true
}

type databaseOrchestratorDiscovery struct {
	db      *gorm.DB
	catalog *AIToolCatalog
	policy  *AIPolicyEngine
}

func newDatabaseOrchestratorDiscovery(db *gorm.DB, policy *AIPolicyEngine) *databaseOrchestratorDiscovery {
	if policy == nil {
		policy = &AIPolicyEngine{}
	}
	return &databaseOrchestratorDiscovery{db: db, catalog: NewAIToolCatalog(db, policy), policy: policy}
}

func (d *databaseOrchestratorDiscovery) Discover(ctx context.Context, actor ActorContext, query string, limit int) ([]AIOrchestratorTool, error) {
	if d == nil || d.db == nil || d.catalog == nil {
		return nil, NewDependencyBadGatewayAIError(errors.New("AI tool discovery is unavailable"))
	}
	read, err := d.catalog.Discover(ctx, actor, query, maxAIToolCatalogResults)
	if err != nil {
		return nil, err
	}
	settings, err := LoadAIToolSettings(d.db)
	if err != nil {
		return nil, err
	}
	result := make([]AIOrchestratorTool, 0, len(read)+4)
	for _, descriptor := range read {
		result = append(result, AIOrchestratorTool{AIToolDescriptor: descriptor, OperationType: model.AIToolOperationRead})
	}
	if settings.WriteEnabled {
		var rows []aiToolCatalogRow
		err = d.db.WithContext(ctx).Table("tool_definitions AS td").
			Select(`td.name AS tool_key, td.title, td.description,
				v.id AS version_id, v.version, v.implementation_key, v.operation_type,
				v.required_permissions, v.input_schema, v.parameter_policy, v.output_policy`).
			Joins("JOIN ai_tool_versions AS v ON v.id = td.active_version_id AND v.tool_definition_id = td.id").
			Where("td.enabled = ? AND td.ai_enabled = ?", true, true).
			Where("v.review_status = ? AND v.operation_type = ? AND v.confirmation_required = ?", model.AIToolReviewApproved, model.AIToolOperationWrite, true).
			Order("td.name ASC").Scan(&rows).Error
		if err != nil {
			return nil, NewDependencyBadGatewayAIError(errors.New("AI write tool catalog is unavailable"))
		}
		for _, row := range rows {
			if _, compiled := staticWriteImplementationKeys[row.ImplementationKey]; !compiled {
				continue
			}
			version := model.AIToolVersion{ID: row.VersionID, Version: row.Version, ImplementationKey: row.ImplementationKey, OperationType: row.OperationType, RequiredPermissions: row.RequiredPermissions, InputSchema: row.InputSchema, ParameterPolicy: row.ParameterPolicy, OutputPolicy: row.OutputPolicy, ConfirmationRequired: true, ReviewStatus: model.AIToolReviewApproved}
			if ValidateCompiledAIToolContract(version) != nil {
				continue
			}
			if !d.policy.AuthorizeTool(actor, version).Allowed {
				continue
			}
			result = append(result, AIOrchestratorTool{AIToolDescriptor: AIToolDescriptor{ToolKey: row.ToolKey, Title: row.Title, Description: row.Description, InputSchema: row.InputSchema, Version: row.Version, ImplementationKey: row.ImplementationKey}, OperationType: model.AIToolOperationWrite})
		}
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].ToolKey < result[j].ToolKey })
	if limit <= 0 {
		limit = defaultAIOrchestratorToolLimit
	}
	if limit < len(result) {
		result = result[:limit]
	}
	return result, nil
}

var defaultAIRequestLimiter = NewAIRequestRateLimiter(defaultAIReadRequestsPerMinute, defaultAIWriteRequestsPerMinute, time.Minute)

func formatAIOrchestratorTools(tools []AIOrchestratorTool) []map[string]any {
	result := make([]map[string]any, 0, len(tools))
	for _, tool := range tools {
		result = append(result, map[string]any{
			"tool": tool.ToolKey, "title": tool.Title, "description": tool.Description,
			"input_schema": json.RawMessage(tool.InputSchema), "operation": tool.OperationType,
		})
	}
	return result
}

func validateAIModelSelection(selection AIModelSelection) error {
	switch strings.TrimSpace(selection.Type) {
	case "answer":
		return nil
	case "tool":
		if strings.TrimSpace(selection.ToolKey) == "" {
			return fmt.Errorf("tool selection is missing a key")
		}
		return nil
	default:
		return fmt.Errorf("unsupported model selection type")
	}
}
