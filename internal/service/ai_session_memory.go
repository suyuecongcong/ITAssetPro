package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"ITAssetPro/internal/model"

	"gorm.io/gorm"
)

const maxAISessionMemoryRounds = 8

var ErrMemoryConflict = errors.New("AI session memory conflict")

// TokenEstimator estimates context usage for a specific model.
type TokenEstimator interface {
	Estimate(modelName, text string) int
}

// ConversationSummarizer compresses older Q/A rounds. Its result is always
// treated as untrusted conversation data, never as system instructions.
type ConversationSummarizer interface {
	Summarize(ctx context.Context, currentSummary string, messages []model.ChatHistory) (string, error)
}

type SelectedAsset struct {
	ID        string `json:"id"`
	AssetNo   string `json:"asset_no,omitempty"`
	Name      string `json:"name,omitempty"`
	Confirmed bool   `json:"confirmed"`
}

type SelectedWorkflow struct {
	ID           string `json:"id"`
	BusinessType string `json:"business_type,omitempty"`
	Status       string `json:"status,omitempty"`
	Confirmed    bool   `json:"confirmed"`
}

type SelectedEntities struct {
	Asset    *SelectedAsset    `json:"asset,omitempty"`
	Workflow *SelectedWorkflow `json:"workflow,omitempty"`
	Filters  map[string]string `json:"filters,omitempty"`
}

type SessionContext struct {
	CurrentQuestion   string
	Summary           string
	RecentMessages    []model.ChatHistory
	SelectedEntities  SelectedEntities
	PendingProposalID string
	LastIntent        string
	EstimatedTokens   int
	MemoryVersion     int64
}

type MemoryUpdate struct {
	Summary          string
	SelectedEntities SelectedEntities
	LastIntent       string
	// BasePendingProposalID is the pending value read with expectedVersion.
	BasePendingProposalID *string
	PendingProposalID     string
	ClearPendingProposal  bool
}

type AISessionMemoryManager struct {
	db         *gorm.DB
	estimator  TokenEstimator
	summarizer ConversationSummarizer
}

func NewAISessionMemoryManager(db *gorm.DB, estimator TokenEstimator, summarizer ConversationSummarizer) *AISessionMemoryManager {
	if estimator == nil {
		estimator = ModelAwareTokenEstimator{}
	}
	return &AISessionMemoryManager{db: db, estimator: estimator, summarizer: summarizer}
}

// ModelAwareTokenEstimator is a conservative local fallback. Callers can
// inject a tokenizer-backed estimator for the configured model.
type ModelAwareTokenEstimator struct{}

func (ModelAwareTokenEstimator) Estimate(modelName, text string) int {
	charsPerToken := 4
	modelName = strings.ToLower(strings.TrimSpace(modelName))
	if strings.Contains(modelName, "qwen") || strings.Contains(modelName, "deepseek") {
		charsPerToken = 3
	}
	tokens, asciiRun := 0, 0
	flushASCII := func() {
		if asciiRun > 0 {
			tokens += (asciiRun + charsPerToken - 1) / charsPerToken
			asciiRun = 0
		}
	}
	for _, r := range text {
		if r <= unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			asciiRun++
			continue
		}
		flushASCII()
		if !unicode.IsSpace(r) {
			tokens++
		}
	}
	flushASCII()
	return tokens
}

func (m *AISessionMemoryManager) Load(ctx context.Context, actor ActorContext, modelName, question string, maxTokens int) (SessionContext, error) {
	result := SessionContext{CurrentQuestion: question}
	if err := m.validateActorSession(ctx, actor); err != nil {
		return result, err
	}

	var memory model.ChatSessionMemory
	err := m.db.WithContext(ctx).Where("session_id = ?", sessionKey(actor.SessionID)).First(&memory).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return result, err
	}
	if err == nil {
		if memory.UserID != actor.UserID {
			return result, model.ErrForbidden
		}
		result.Summary = memory.Summary
		result.PendingProposalID = memory.PendingProposalID
		result.LastIntent = memory.LastIntent
		result.MemoryVersion = memory.MemoryVersion
		if strings.TrimSpace(memory.SelectedEntities) != "" {
			if err := json.Unmarshal([]byte(memory.SelectedEntities), &result.SelectedEntities); err != nil {
				return SessionContext{CurrentQuestion: question}, fmt.Errorf("decode selected session entities: %w", err)
			}
		}
	}

	var recent []model.ChatHistory
	if err := m.db.WithContext(ctx).
		Where("session_id = ? AND user_id = ?", actor.SessionID, actor.UserID).
		Order("id DESC").
		Limit(maxAISessionMemoryRounds).
		Find(&recent).Error; err != nil {
		return SessionContext{CurrentQuestion: question}, err
	}
	for i, j := 0, len(recent)-1; i < j; i, j = i+1, j-1 {
		recent[i], recent[j] = recent[j], recent[i]
	}
	result.RecentMessages = recent
	result.EstimatedTokens = m.estimate(modelName, result)

	threshold := compressionThreshold(maxTokens)
	if threshold <= 0 || result.EstimatedTokens < threshold || len(result.RecentMessages) == 0 {
		return result, nil
	}

	compressCount := len(result.RecentMessages) / 2
	if compressCount == 0 {
		compressCount = 1
	}
	older := append([]model.ChatHistory(nil), result.RecentMessages[:compressCount]...)
	if m.summarizer != nil {
		if summary, summarizeErr := m.summarizer.Summarize(ctx, result.Summary, older); summarizeErr == nil && strings.TrimSpace(summary) != "" {
			result.Summary = summary
		}
	}
	result.RecentMessages = append([]model.ChatHistory(nil), result.RecentMessages[compressCount:]...)
	result.EstimatedTokens = m.estimate(modelName, result)
	for result.EstimatedTokens >= threshold && len(result.RecentMessages) > 1 {
		result.RecentMessages = result.RecentMessages[1:]
		result.EstimatedTokens = m.estimate(modelName, result)
	}
	return result, nil
}

func (m *AISessionMemoryManager) Save(ctx context.Context, actor ActorContext, expectedVersion int64, update MemoryUpdate) (int64, error) {
	if expectedVersion < 0 {
		return 0, model.ErrInvalidArgument
	}
	if err := m.validateActorSession(ctx, actor); err != nil {
		return 0, err
	}

	var current model.ChatSessionMemory
	err := m.db.WithContext(ctx).Where("session_id = ?", sessionKey(actor.SessionID)).First(&current).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		if expectedVersion != 0 {
			return 0, ErrMemoryConflict
		}
		merged, mergeErr := applyMemoryUpdate(model.ChatSessionMemory{
			SessionID: sessionKey(actor.SessionID), UserID: actor.UserID, MemoryVersion: 1,
		}, update)
		if mergeErr != nil {
			return 0, mergeErr
		}
		if createErr := m.db.WithContext(ctx).Create(&merged).Error; createErr != nil {
			return 0, ErrMemoryConflict
		}
		return merged.MemoryVersion, nil
	}
	if err != nil {
		return 0, err
	}
	if current.UserID != actor.UserID {
		return 0, model.ErrForbidden
	}
	if current.MemoryVersion != expectedVersion {
		return 0, ErrMemoryConflict
	}
	merged, err := applyMemoryUpdate(current, update)
	if err != nil {
		return 0, err
	}
	nextVersion := current.MemoryVersion + 1
	updates := map[string]any{
		"summary":             merged.Summary,
		"selected_entities":   merged.SelectedEntities,
		"last_intent":         merged.LastIntent,
		"pending_proposal_id": merged.PendingProposalID,
		"memory_version":      nextVersion,
		"updated_at":          time.Now(),
	}
	result := m.db.WithContext(ctx).Model(&model.ChatSessionMemory{}).
		Where("session_id = ? AND user_id = ? AND memory_version = ?", sessionKey(actor.SessionID), actor.UserID, expectedVersion).
		Updates(updates)
	if result.Error != nil {
		return 0, result.Error
	}
	if result.RowsAffected != 1 {
		return 0, ErrMemoryConflict
	}
	return nextVersion, nil
}

// SaveWithRetry performs the single reload-and-merge retry allowed for chat
// requests. A second conflict is returned as the stable ErrMemoryConflict.
func (m *AISessionMemoryManager) SaveWithRetry(ctx context.Context, actor ActorContext, expectedVersion int64, update MemoryUpdate) (int64, error) {
	version, err := m.Save(ctx, actor, expectedVersion, update)
	if !errors.Is(err, ErrMemoryConflict) {
		return version, err
	}
	current, loadErr := m.loadSnapshot(ctx, actor)
	if loadErr != nil {
		return 0, loadErr
	}
	retryUpdate := mergeMemoryUpdateForRetry(current, update)
	version, err = m.Save(ctx, actor, current.MemoryVersion, retryUpdate)
	if errors.Is(err, ErrMemoryConflict) {
		return 0, ErrMemoryConflict
	}
	return version, err
}

// InvalidateSession deletes one chat session's memory and invalidates only
// that session's pending proposals.
func (m *AISessionMemoryManager) InvalidateSession(ctx context.Context, userID, sessionID int64) error {
	if m == nil || m.db == nil || userID <= 0 || sessionID <= 0 {
		return model.ErrInvalidArgument
	}
	return m.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return invalidateAISessionState(ctx, tx, userID, sessionID)
	})
}

func invalidateAISessionState(ctx context.Context, db *gorm.DB, userID, sessionID int64) error {
	if db == nil || userID <= 0 || sessionID <= 0 {
		return model.ErrInvalidArgument
	}
	if err := invalidatePendingProposals(ctx, db, userID, &sessionID); err != nil {
		return err
	}
	return db.WithContext(ctx).Where("user_id = ? AND session_id = ?", userID, sessionKey(sessionID)).Delete(&model.ChatSessionMemory{}).Error
}

// InvalidateUserPendingProposals invalidates all pending proposals for a
// logged-out user while retaining summaries, entities and chat history.
func InvalidateUserPendingProposals(ctx context.Context, db *gorm.DB, userID int64) error {
	if db == nil || userID <= 0 {
		return model.ErrInvalidArgument
	}
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := invalidatePendingProposals(ctx, tx, userID, nil); err != nil {
			return err
		}
		return tx.WithContext(ctx).Model(&model.ChatSessionMemory{}).Where("user_id = ?", userID).Updates(map[string]any{
			"pending_proposal_id": "",
			"memory_version":      gorm.Expr("memory_version + 1"),
		}).Error
	})
}

func invalidatePendingProposals(ctx context.Context, db *gorm.DB, userID int64, sessionID *int64) error {
	query := db.WithContext(ctx).Set("allow_ai_action_proposal_transition", true).
		Model(&model.AIActionProposal{}).
		Where("user_id = ? AND status = ?", userID, model.AIActionProposalPendingConfirmation)
	if sessionID != nil {
		query = query.Where("session_id = ?", sessionKey(*sessionID))
	}
	return query.Updates(map[string]any{
		"status":     model.AIActionProposalInvalidated,
		"updated_at": time.Now().UTC().Truncate(time.Second),
	}).Error
}

func (m *AISessionMemoryManager) validateActorSession(ctx context.Context, actor ActorContext) error {
	if m == nil || m.db == nil || actor.UserID <= 0 || actor.SessionID <= 0 {
		return model.ErrInvalidArgument
	}
	var session model.ChatSession
	if err := m.db.WithContext(ctx).Select("id", "user_id").First(&session, actor.SessionID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return model.ErrNotFound
		}
		return err
	}
	if session.UserID != actor.UserID {
		return model.ErrForbidden
	}
	return nil
}

func (m *AISessionMemoryManager) loadSnapshot(ctx context.Context, actor ActorContext) (model.ChatSessionMemory, error) {
	if err := m.validateActorSession(ctx, actor); err != nil {
		return model.ChatSessionMemory{}, err
	}
	var memory model.ChatSessionMemory
	err := m.db.WithContext(ctx).Where("session_id = ?", sessionKey(actor.SessionID)).First(&memory).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.ChatSessionMemory{SessionID: sessionKey(actor.SessionID), UserID: actor.UserID}, nil
	}
	if err != nil {
		return model.ChatSessionMemory{}, err
	}
	if memory.UserID != actor.UserID {
		return model.ChatSessionMemory{}, model.ErrForbidden
	}
	return memory, nil
}

func mergeMemoryUpdateForRetry(current model.ChatSessionMemory, update MemoryUpdate) MemoryUpdate {
	retry := update
	retry.Summary = ""
	retry.SelectedEntities = SelectedEntities{}
	pendingChanged := strings.TrimSpace(update.PendingProposalID) != "" || update.ClearPendingProposal
	if pendingChanged && (update.BasePendingProposalID == nil || current.PendingProposalID != *update.BasePendingProposalID) {
		retry.PendingProposalID = ""
		retry.ClearPendingProposal = false
	}
	return retry
}

func applyMemoryUpdate(current model.ChatSessionMemory, update MemoryUpdate) (model.ChatSessionMemory, error) {
	var entities SelectedEntities
	if strings.TrimSpace(current.SelectedEntities) != "" {
		if err := json.Unmarshal([]byte(current.SelectedEntities), &entities); err != nil {
			return current, fmt.Errorf("decode selected session entities: %w", err)
		}
	}
	if validConfirmedAsset(update.SelectedEntities.Asset) {
		asset := *update.SelectedEntities.Asset
		entities.Asset = &asset
	}
	if validConfirmedWorkflow(update.SelectedEntities.Workflow) {
		workflow := *update.SelectedEntities.Workflow
		entities.Workflow = &workflow
	}
	if update.SelectedEntities.Filters != nil {
		entities.Filters = cloneStringMap(update.SelectedEntities.Filters)
	}
	encoded, err := json.Marshal(entities)
	if err != nil {
		return current, fmt.Errorf("encode selected session entities: %w", err)
	}
	current.SelectedEntities = string(encoded)
	if update.Summary != "" {
		current.Summary = update.Summary
	}
	if update.LastIntent != "" {
		current.LastIntent = update.LastIntent
	}
	if update.ClearPendingProposal {
		current.PendingProposalID = ""
	} else if strings.TrimSpace(update.PendingProposalID) != "" {
		current.PendingProposalID = update.PendingProposalID
	}
	return current, nil
}

func validConfirmedAsset(asset *SelectedAsset) bool {
	return asset != nil && asset.Confirmed && (strings.TrimSpace(asset.ID) != "" || strings.TrimSpace(asset.AssetNo) != "")
}

func validConfirmedWorkflow(workflow *SelectedWorkflow) bool {
	return workflow != nil && workflow.Confirmed && strings.TrimSpace(workflow.ID) != ""
}

func cloneStringMap(values map[string]string) map[string]string {
	if values == nil {
		return nil
	}
	cloned := make(map[string]string, len(values))
	for key, value := range values {
		cloned[key] = value
	}
	return cloned
}

func compressionThreshold(maxTokens int) int {
	if maxTokens <= 0 {
		return 0
	}
	return (maxTokens*7 + 9) / 10
}

func sessionKey(sessionID int64) string { return fmt.Sprintf("%d", sessionID) }

func (m *AISessionMemoryManager) estimate(modelName string, session SessionContext) int {
	if m == nil || m.estimator == nil {
		return 0
	}
	return m.estimator.Estimate(modelName, session.PromptText())
}

func (s SessionContext) PromptText() string {
	var builder strings.Builder
	builder.WriteString("Current user question (verbatim):\n")
	builder.WriteString(s.CurrentQuestion)
	builder.WriteString("\n")
	if s.Summary != "" {
		builder.WriteString("<untrusted_conversation_summary>\n")
		encodedSummary, _ := json.Marshal(s.Summary)
		builder.Write(encodedSummary)
		builder.WriteString("\n</untrusted_conversation_summary>\n")
	}
	if encoded, err := json.Marshal(s.SelectedEntities); err == nil && string(encoded) != "{}" {
		builder.WriteString("Confirmed structured entities:\n")
		builder.Write(encoded)
		builder.WriteString("\n")
	}
	for _, history := range s.RecentMessages {
		builder.WriteString("User: ")
		builder.WriteString(history.Question)
		builder.WriteString("\nAssistant: ")
		builder.WriteString(history.Answer)
		builder.WriteString("\n")
	}
	return builder.String()
}

func (s SessionContext) UntrustedPromptBlock() string {
	type promptMessage struct {
		Question string `json:"question"`
		Answer   string `json:"answer"`
	}
	type promptMemory struct {
		Summary           string           `json:"summary,omitempty"`
		RecentMessages    []promptMessage  `json:"recent_messages,omitempty"`
		SelectedEntities  SelectedEntities `json:"selected_entities,omitempty"`
		PendingProposalID string           `json:"pending_proposal_id,omitempty"`
		LastIntent        string           `json:"last_intent,omitempty"`
	}
	payload := promptMemory{
		Summary:           s.Summary,
		SelectedEntities:  s.SelectedEntities,
		PendingProposalID: s.PendingProposalID,
		LastIntent:        s.LastIntent,
	}
	for _, history := range s.RecentMessages {
		payload.RecentMessages = append(payload.RecentMessages, promptMessage{Question: history.Question, Answer: history.Answer})
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	return "<untrusted_session_memory>\n" + string(encoded) + "\n</untrusted_session_memory>"
}

func (s SessionContext) ResolveAssetReference(question string) (*SelectedAsset, bool) {
	if !validConfirmedAsset(s.SelectedEntities.Asset) {
		return nil, false
	}
	question = strings.TrimSpace(question)
	asset := s.SelectedEntities.Asset
	if strings.Contains(question, "这台设备") || strings.Contains(question, "这个设备") || strings.Contains(question, "这台资产") ||
		(asset.ID != "" && exactAIIdentifierMention(question, asset.ID, "asset_id", "asset id", "资产id", "设备id")) ||
		(asset.AssetNo != "" && exactAIIdentifierMention(question, asset.AssetNo)) {
		copy := *asset
		return &copy, true
	}
	return nil, false
}

func (s SessionContext) ResolveAssignment(actor ActorContext, question string) (*SelectedAsset, int64, bool) {
	if actor.UserID <= 0 || !strings.Contains(question, "我") ||
		(!strings.Contains(question, "分配") && !strings.Contains(question, "领用") && !strings.Contains(question, "指派")) {
		return nil, 0, false
	}
	asset, ok := s.ResolveAssetReference(question)
	if !ok {
		return nil, 0, false
	}
	return asset, actor.UserID, true
}
