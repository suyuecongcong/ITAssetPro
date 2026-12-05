package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"ITAssetPro/internal/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ActionConfirmation struct {
	Type       string         `json:"type"`
	ProposalID string         `json:"proposal_id"`
	Action     string         `json:"action"`
	Title      string         `json:"title"`
	Summary    map[string]any `json:"summary"`
	ExpiresAt  time.Time      `json:"expires_at"`
}

type ActionResult struct {
	Type            string         `json:"type"`
	ProposalID      string         `json:"proposal_id"`
	Action          string         `json:"action"`
	ResourceType    string         `json:"resource_type"`
	ResourceID      string         `json:"resource_id"`
	Status          string         `json:"status"`
	ResultReference string         `json:"result_reference"`
	Result          map[string]any `json:"result"`
}

type writeImplementation int

const (
	writeAssetReturn writeImplementation = iota + 1
	writeAssetAssign
	writeWorkflowApprove
	writeWorkflowReject
)

var staticWriteImplementationKeys = map[string]writeImplementation{
	"asset.return.request": writeAssetReturn,
	"asset.assign":         writeAssetAssign,
	"workflow.approve":     writeWorkflowApprove,
	"workflow.reject":      writeWorkflowReject,
}

type AIActionProposalService struct {
	db              *gorm.DB
	assetActions    *AssetActionService
	workflowActions *WorkflowActionService
	policy          *AIPolicyEngine
}

func NewAIActionProposalService(db *gorm.DB, assetActions *AssetActionService, workflowActions *WorkflowActionService, policy *AIPolicyEngine) *AIActionProposalService {
	if assetActions == nil {
		assetActions = NewAssetActionService(db)
	}
	if workflowActions == nil {
		workflowActions = NewWorkflowActionService(db)
	}
	if policy == nil {
		policy = &AIPolicyEngine{}
	}
	return &AIActionProposalService{db: db, assetActions: assetActions, workflowActions: workflowActions, policy: policy}
}

func (s *AIActionProposalService) Prepare(ctx context.Context, actor ActorContext, toolKey string, raw map[string]any) (ActionConfirmation, error) {
	if s == nil {
		return ActionConfirmation{}, NewDependencyBadGatewayAIError(errors.New("AI proposal service is unavailable"))
	}
	started := time.Now()
	audit := newWriteAudit(actor, strings.TrimSpace(toolKey), raw)
	reject := func(err error) (ActionConfirmation, error) {
		err = normalizeProposalError("prepare AI action proposal", err)
		aiErr := asAIError(err)
		audit.PolicyDecision = "denied"
		audit.DenialReason = aiErr.PublicMessage
		audit.ExecutionStatus = "rejected"
		audit.ErrorCode = aiErr.Code
		audit.LatencyMS = time.Since(started).Milliseconds()
		if auditErr := s.persistProposalAudit(ctx, s.db, &audit); auditErr != nil {
			return ActionConfirmation{}, auditErr
		}
		return ActionConfirmation{}, err
	}
	if s.db == nil || s.assetActions == nil || s.workflowActions == nil || s.policy == nil {
		return reject(NewDependencyBadGatewayAIError(errors.New("AI proposal service is unavailable")))
	}
	if err := validateProposalActor(actor); err != nil {
		return reject(err)
	}
	settings, err := LoadAIToolSettings(s.db.WithContext(nonNilContext(ctx)))
	if err != nil {
		return reject(err)
	}
	if !settings.WriteEnabled {
		return reject(NewForbiddenAIError(errors.New("AI write tools are disabled")))
	}
	logical, version, err := loadExecutableWriteTool(s.db.WithContext(nonNilContext(ctx)), toolKey)
	if err != nil {
		return reject(err)
	}
	audit.ToolKey = logical.Name
	audit.ToolVersion = version.Version
	audit.OperationType = version.OperationType
	if authorizeWriteToolErr := authorizeWriteTool(s.db.WithContext(nonNilContext(ctx)), actor, *version); authorizeWriteToolErr != nil {
		return reject(authorizeWriteToolErr)
	}
	normalized, err := s.policy.ValidateParameters(*version, raw)
	if err != nil {
		return reject(err)
	}
	preview, err := s.preview(ctx, actor, version.ImplementationKey, normalized, "")
	if err != nil {
		return reject(err)
	}
	normalizedJSON, err := canonicalJSON(preview.NormalizedParams)
	if err != nil {
		return reject(NewInvalidArgumentAIError(errors.New("normalized parameters are not JSON-compatible")))
	}
	summaryJSON, err := canonicalJSON(preview.Summary)
	if err != nil {
		return reject(NewDependencyBadGatewayAIError(errors.New("confirmation summary cannot be encoded")))
	}
	proposalID, err := randomProposalID()
	if err != nil {
		return reject(NewDependencyBadGatewayAIError(errors.New("proposal identifier generation failed")))
	}
	proposal := model.AIActionProposal{
		ID: proposalID, SessionID: strconv.FormatInt(actor.SessionID, 10), UserID: actor.UserID,
		ToolVersionID: version.ID, Action: version.ImplementationKey,
		ResourceType: preview.ResourceType, ResourceID: preview.ResourceID,
		NormalizedParams: normalizedJSON, Summary: summaryJSON, ResourceVersion: preview.ResourceVersion,
	}
	proposal.ParamsHash = proposalHash(proposal)
	var created *model.AIActionProposal
	err = s.db.WithContext(nonNilContext(ctx)).Transaction(func(tx *gorm.DB) error {
		var createErr error
		created, createErr = model.CreateAIActionProposal(tx, proposal)
		if createErr != nil {
			return createErr
		}
		shownAt := created.CreatedAt
		audit.ProposalID = created.ID
		audit.ResourceType = created.ResourceType
		audit.ResourceID = created.ResourceID
		audit.PolicyDecision = "allowed"
		audit.ConfirmationShownAt = &shownAt
		audit.ExecutionStatus = model.AIActionProposalPendingConfirmation
		audit.LatencyMS = time.Since(started).Milliseconds()
		return tx.Create(&audit).Error
	})
	if err != nil {
		return ActionConfirmation{}, normalizeProposalError("persist AI action proposal", err)
	}
	var summary map[string]any
	if err := json.Unmarshal([]byte(created.Summary), &summary); err != nil {
		return ActionConfirmation{}, NewDependencyBadGatewayAIError(errors.New("stored confirmation summary is invalid"))
	}
	return ActionConfirmation{
		Type: "action_confirmation", ProposalID: created.ID, Action: created.Action,
		Title: preview.Title, Summary: summary, ExpiresAt: created.ExpiresAt,
	}, nil
}

func (s *AIActionProposalService) Confirm(ctx context.Context, actor ActorContext, proposalID string) (ActionResult, error) {
	if s == nil || s.db == nil || s.assetActions == nil || s.workflowActions == nil || s.policy == nil {
		return ActionResult{}, NewDependencyBadGatewayAIError(errors.New("AI proposal service is unavailable"))
	}
	if err := validateProposalActor(actor); err != nil {
		return ActionResult{}, err
	}
	proposalID = strings.TrimSpace(proposalID)
	if proposalID == "" {
		return ActionResult{}, NewInvalidArgumentAIError(errors.New("proposal ID is required"))
	}

	started := time.Now()
	var result ActionResult
	var outcomeErr error
	var afterCommit func()
	executionStarted := false
	executionActor := actor
	txErr := s.db.WithContext(nonNilContext(ctx)).Transaction(func(tx *gorm.DB) error {
		const rejectionSavepoint = "ai_confirmation_rejection"
		var proposal model.AIActionProposal
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", proposalID).First(&proposal).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return NewNotFoundAIError(errors.New("proposal not found"))
			}
			return err
		}
		if err := tx.SavePoint(rejectionSavepoint).Error; err != nil {
			return NewDependencyBadGatewayAIError(errors.New("AI confirmation rejection boundary cannot be created"))
		}
		reject := func(publicErr error, nextStatus string, auditActor ActorContext) error {
			if err := tx.RollbackTo(rejectionSavepoint).Error; err != nil {
				return NewDependencyBadGatewayAIError(errors.New("AI confirmation preflight cannot be rolled back"))
			}
			if nextStatus != "" {
				if err := transitionProposalRow(tx, &proposal, nextStatus, "", "", ""); err != nil {
					return err
				}
			}
			aiErr := asAIError(normalizeProposalError("confirm AI action proposal", publicErr))
			auditStatus := "rejected"
			if nextStatus != "" {
				auditStatus = nextStatus
			}
			audit := newProposalStateAudit(auditActor, proposal, loadProposalAuditVersion(tx, proposal), "denied", auditStatus, aiErr)
			audit.LatencyMS = time.Since(started).Milliseconds()
			if err := tx.Create(&audit).Error; err != nil {
				return err
			}
			outcomeErr = aiErr
			return nil
		}
		if proposal.UserID != actor.UserID || proposal.SessionID != strconv.FormatInt(actor.SessionID, 10) {
			return reject(NewForbiddenAIError(errors.New("proposal actor or session mismatch")), "", actor)
		}
		switch proposal.Status {
		case model.AIActionProposalSucceeded:
			if err := json.Unmarshal([]byte(proposal.ResultSnapshot), &result); err != nil {
				return NewDependencyBadGatewayAIError(errors.New("stored action result is invalid"))
			}
			if err := clearMatchingPendingProposalMarker(tx, actor, proposal.ID); err != nil {
				return err
			}
			return nil
		case model.AIActionProposalExecuting:
			return reject(NewConflictAIError(errors.New("proposal is already executing")), "", actor)
		case model.AIActionProposalExpired, model.AIActionProposalCancelled, model.AIActionProposalInvalidated, model.AIActionProposalFailed:
			return reject(NewGoneAIError(errors.New("proposal is no longer confirmable")), "", actor)
		case model.AIActionProposalPendingConfirmation:
		default:
			return reject(NewGoneAIError(errors.New("proposal has an invalid state")), "", actor)
		}
		if !proposal.ExpiresAt.After(time.Now().UTC()) {
			return reject(NewGoneAIError(errors.New("proposal expired")), model.AIActionProposalExpired, actor)
		}
		if err := lockAIConfirmationAuthorizationSnapshot(tx, actor.UserID); err != nil {
			return err
		}
		settings, err := LoadAIToolSettings(tx)
		if err != nil {
			return err
		}
		if !settings.WriteEnabled {
			return reject(NewForbiddenAIError(errors.New("AI write tools are disabled")), model.AIActionProposalInvalidated, actor)
		}
		_, version, err := loadProposalWriteTool(tx, proposal)
		if err != nil {
			return reject(err, model.AIActionProposalInvalidated, actor)
		}
		if !validProposalHash(proposal) {
			return reject(NewConflictAIError(errors.New("proposal parameters changed")), model.AIActionProposalInvalidated, actor)
		}
		freshActor, err := resolveProposalActor(ctx, tx, actor)
		if err != nil {
			return reject(err, model.AIActionProposalInvalidated, actor)
		}
		executionActor = freshActor
		if authorizeWriteToolErr := authorizeWriteTool(tx, freshActor, *version); authorizeWriteToolErr != nil {
			return reject(authorizeWriteToolErr, model.AIActionProposalInvalidated, freshActor)
		}
		var lockedWorkflow *model.WorkflowInstance
		var lockedAsset *model.ITAsset
		if isAIWorkflowWriteImplementation(proposal.Action) {
			input, decodeInputErr := decodeWorkflowProposalInput(proposal.NormalizedParams, proposal.Action, proposal.ResourceVersion)
			if decodeInputErr != nil {
				return reject(normalizeConfirmationDrift(decodeInputErr), model.AIActionProposalInvalidated, freshActor)
			}
			workflow, decodeInputErr := loadAIWorkflowInScope(tx, input.WorkflowID, true)
			if decodeInputErr != nil {
				return reject(normalizeConfirmationDrift(decodeInputErr), model.AIActionProposalInvalidated, freshActor)
			}
			if innerApprovalStepErr := validateAIWorkflowApprovalStep(workflow, input.Action); innerApprovalStepErr != nil {
				return reject(normalizeConfirmationDrift(innerApprovalStepErr), model.AIActionProposalInvalidated, freshActor)
			}
			lockedWorkflow = &workflow
			assetID := aiWorkflowSummaryAssetID(workflow)
			if assetID > 0 {
				asset, assetLockErr := lockAIConfirmationAsset(tx, assetID)
				if assetLockErr != nil {
					return reject(normalizeConfirmationDrift(assetLockErr), model.AIActionProposalInvalidated, freshActor)
				}
				lockedAsset = &asset
			}
		} else if proposal.ResourceType == "it_asset" {
			assetID, parseProposalIDErr := parseProposalID("resource_id", proposal.ResourceID, true)
			if parseProposalIDErr != nil {
				return reject(normalizeConfirmationDrift(parseProposalIDErr), model.AIActionProposalInvalidated, freshActor)
			}
			asset, parseProposalIDErr := lockAIConfirmationAsset(tx, assetID)
			if parseProposalIDErr != nil {
				return reject(normalizeConfirmationDrift(parseProposalIDErr), model.AIActionProposalInvalidated, freshActor)
			}
			lockedAsset = &asset
		}
		currentPreview, err := s.previewWithWorkflowDB(ctx, tx, freshActor, proposal.Action, proposal.NormalizedParams, proposal.ResourceVersion, lockedWorkflow, lockedAsset)
		if err != nil {
			return reject(normalizeConfirmationDrift(err), model.AIActionProposalInvalidated, freshActor)
		}
		if lockedWorkflow != nil {
			currentSummary, canonicalJSONErr := canonicalJSON(currentPreview.Summary)
			if canonicalJSONErr != nil {
				return reject(NewConflictAIError(errors.New("workflow confirmation facts cannot be revalidated")), model.AIActionProposalInvalidated, freshActor)
			}
			if currentSummary != proposal.Summary {
				return reject(NewConflictAIError(errors.New("workflow confirmation facts changed")), model.AIActionProposalInvalidated, freshActor)
			}
		}
		if transitionProposalRowErr := transitionProposalRow(tx, &proposal, model.AIActionProposalExecuting, "", "", ""); transitionProposalRowErr != nil {
			return transitionProposalRowErr
		}
		executionStarted = true
		result, afterCommit, err = s.executeWithTx(ctx, tx, freshActor, proposal)
		if err != nil {
			return err
		}
		resultSnapshot, err := canonicalJSON(result)
		if err != nil {
			return NewDependencyBadGatewayAIError(errors.New("action result cannot be encoded"))
		}
		if err := transitionProposalRow(tx, &proposal, model.AIActionProposalSucceeded, resultSnapshot, result.ResultReference, ""); err != nil {
			return err
		}
		if err := clearMatchingPendingProposalMarker(tx, freshActor, proposal.ID); err != nil {
			return err
		}
		confirmedAt := proposal.ConfirmedAt
		audit := newProposalStateAudit(freshActor, proposal, version.Version, "allowed", model.AIActionProposalSucceeded, nil)
		audit.ConfirmedAt = confirmedAt
		audit.ResultReference = result.ResultReference
		audit.LatencyMS = time.Since(started).Milliseconds()
		if err := tx.Create(&audit).Error; err != nil {
			return err
		}
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if txErr != nil {
		txErr = normalizeProposalError("confirm AI action proposal", txErr)
		if executionStarted {
			if isConfirmationDrift(txErr) {
				txErr = normalizeConfirmationDrift(txErr)
				if finalizeErr := s.finalizeInvalidated(ctx, executionActor, proposalID, txErr, started); finalizeErr != nil {
					return ActionResult{}, finalizeErr
				}
			} else if finalizeErr := s.finalizeFailed(ctx, executionActor, proposalID, txErr, started); finalizeErr != nil {
				return ActionResult{}, finalizeErr
			}
		}
		return ActionResult{}, txErr
	}
	if outcomeErr != nil {
		return ActionResult{}, outcomeErr
	}
	if afterCommit != nil {
		afterCommit()
	}
	return result, nil
}

func (s *AIActionProposalService) Cancel(ctx context.Context, actor ActorContext, proposalID string) error {
	if s == nil || s.db == nil {
		return NewDependencyBadGatewayAIError(errors.New("AI proposal service is unavailable"))
	}
	if err := validateProposalActor(actor); err != nil {
		return err
	}
	proposalID = strings.TrimSpace(proposalID)
	if proposalID == "" {
		return NewInvalidArgumentAIError(errors.New("proposal ID is required"))
	}
	var outcomeErr error
	err := s.db.WithContext(nonNilContext(ctx)).Transaction(func(tx *gorm.DB) error {
		var proposal model.AIActionProposal
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", proposalID).First(&proposal).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return NewNotFoundAIError(errors.New("proposal not found"))
			}
			return err
		}
		historicalVersion, err := loadHistoricalToolVersionNumber(tx, proposal.ToolVersionID)
		if err != nil {
			return err
		}
		if proposal.UserID != actor.UserID || proposal.SessionID != strconv.FormatInt(actor.SessionID, 10) {
			outcomeErr = NewForbiddenAIError(errors.New("proposal actor or session mismatch"))
		} else if proposal.Status == model.AIActionProposalExecuting {
			outcomeErr = NewConflictAIError(errors.New("proposal is already executing"))
		} else if proposal.Status != model.AIActionProposalPendingConfirmation {
			outcomeErr = NewGoneAIError(errors.New("proposal is no longer cancellable"))
		} else if !proposal.ExpiresAt.After(time.Now().UTC()) {
			if err := transitionProposalRow(tx, &proposal, model.AIActionProposalExpired, "", "", ""); err != nil {
				return err
			}
			outcomeErr = NewGoneAIError(errors.New("proposal expired"))
		} else if err := transitionProposalRow(tx, &proposal, model.AIActionProposalCancelled, "", "", ""); err != nil {
			return err
		}
		if outcomeErr == nil {
			if err := clearMatchingPendingProposalMarker(tx, actor, proposal.ID); err != nil {
				return err
			}
		}
		status := "cancelled"
		decision := "allowed"
		var public *AIError
		if outcomeErr != nil {
			status = "rejected"
			decision = "denied"
			public = asAIError(outcomeErr)
		}
		audit := newProposalStateAudit(actor, proposal, historicalVersion, decision, status, public)
		return tx.Create(&audit).Error
	})
	if err != nil {
		return normalizeProposalError("cancel AI action proposal", err)
	}
	return outcomeErr
}

func clearMatchingPendingProposalMarker(tx *gorm.DB, actor ActorContext, proposalID string) error {
	result := tx.Model(&model.ChatSessionMemory{}).
		Where("user_id = ? AND session_id = ? AND pending_proposal_id = ?", actor.UserID, sessionKey(actor.SessionID), proposalID).
		Updates(map[string]any{
			"pending_proposal_id": "",
			"memory_version":      gorm.Expr("memory_version + 1"),
			"updated_at":          time.Now().UTC(),
		})
	if result.Error != nil {
		return NewDependencyBadGatewayAIError(errors.New("pending proposal memory cannot be updated"))
	}
	return nil
}

func (s *AIActionProposalService) preview(ctx context.Context, actor ActorContext, implementationKey string, params map[string]any, resourceVersion string) (ActionPreview, error) {
	encoded, err := canonicalJSON(params)
	if err != nil {
		return ActionPreview{}, NewInvalidArgumentAIError(errors.New("tool parameters cannot be encoded"))
	}
	return s.previewWithDB(ctx, s.db, actor, implementationKey, encoded, resourceVersion)
}

func (s *AIActionProposalService) previewWithDB(ctx context.Context, db *gorm.DB, actor ActorContext, implementationKey, encodedParams, resourceVersion string) (ActionPreview, error) {
	return s.previewWithWorkflowDB(ctx, db, actor, implementationKey, encodedParams, resourceVersion, nil, nil)
}

func (s *AIActionProposalService) previewWithWorkflowDB(ctx context.Context, db *gorm.DB, actor ActorContext, implementationKey, encodedParams, resourceVersion string, lockedWorkflow *model.WorkflowInstance, lockedAsset *model.ITAsset) (ActionPreview, error) {
	assetActions := *s.assetActions
	assetActions.DB = db
	workflowActions := *s.workflowActions
	workflowActions.DB = db
	switch staticWriteImplementationKeys[implementationKey] {
	case writeAssetReturn:
		input, err := decodeReturnProposalInput(encodedParams, resourceVersion)
		if err != nil {
			return ActionPreview{}, err
		}
		return assetActions.PreviewReturn(ctx, actor, input)
	case writeAssetAssign:
		input, err := decodeAssignProposalInput(encodedParams, resourceVersion)
		if err != nil {
			return ActionPreview{}, err
		}
		return assetActions.PreviewAssign(ctx, actor, input)
	case writeWorkflowApprove, writeWorkflowReject:
		input, err := decodeWorkflowProposalInput(encodedParams, implementationKey, resourceVersion)
		if err != nil {
			return ActionPreview{}, err
		}
		var workflow model.WorkflowInstance
		if lockedWorkflow != nil {
			workflow = *lockedWorkflow
			if strings.TrimSpace(workflow.ID) != strings.TrimSpace(input.WorkflowID) {
				return ActionPreview{}, NewConflictAIError(errors.New("locked workflow does not match proposal"))
			}
			if workflowScopeErr := validateAIWorkflowScope(workflow); workflowScopeErr != nil {
				return ActionPreview{}, workflowScopeErr
			}
		} else {
			workflow, err = loadAIWorkflowInScope(db.WithContext(nonNilContext(ctx)), input.WorkflowID, false)
			if err != nil {
				return ActionPreview{}, err
			}
		}
		if approvalStepErr := validateAIWorkflowApprovalStep(workflow, input.Action); approvalStepErr != nil {
			return ActionPreview{}, approvalStepErr
		}
		preview, err := workflowActions.Preview(ctx, actor, input)
		if err != nil {
			return ActionPreview{}, err
		}
		delete(preview.NormalizedParams, "form_data")
		preview.Summary, err = buildAIWorkflowConfirmationSummary(ctx, db, workflow, input, lockedAsset)
		if err != nil {
			return ActionPreview{}, err
		}
		return preview, nil
	default:
		return ActionPreview{}, NewForbiddenAIError(errors.New("write implementation is not compiled"))
	}
}

func (s *AIActionProposalService) executeWithTx(ctx context.Context, tx *gorm.DB, actor ActorContext, proposal model.AIActionProposal) (ActionResult, func(), error) {
	result := ActionResult{
		Type: "action_result", ProposalID: proposal.ID, Action: proposal.Action,
		ResourceType: proposal.ResourceType, ResourceID: proposal.ResourceID,
		Status: model.AIActionProposalSucceeded,
	}
	switch staticWriteImplementationKeys[proposal.Action] {
	case writeAssetReturn:
		input, err := decodeReturnProposalInput(proposal.NormalizedParams, proposal.ResourceVersion)
		if err != nil {
			return ActionResult{}, nil, err
		}
		domain, callback, err := s.assetActions.RequestReturnWithTx(ctx, tx, actor, input)
		if err != nil {
			return ActionResult{}, nil, err
		}
		result.ResultReference = domain.AssetNo
		result.Result = assetActionResultMap(domain)
		return result, callback, nil
	case writeAssetAssign:
		input, err := decodeAssignProposalInput(proposal.NormalizedParams, proposal.ResourceVersion)
		if err != nil {
			return ActionResult{}, nil, err
		}
		domain, callback, err := s.assetActions.AssignWithTx(ctx, tx, actor, input)
		if err != nil {
			return ActionResult{}, nil, err
		}
		result.ResultReference = domain.AssetNo
		result.Result = assetActionResultMap(domain)
		return result, callback, nil
	case writeWorkflowApprove, writeWorkflowReject:
		input, err := decodeWorkflowProposalInput(proposal.NormalizedParams, proposal.Action, proposal.ResourceVersion)
		if err != nil {
			return ActionResult{}, nil, err
		}
		domain, callback, err := s.workflowActions.HandleWithTx(ctx, tx, actor, input)
		if err != nil {
			return ActionResult{}, nil, err
		}
		result.Result = workflowActionResultMap(domain)
		return result, callback, nil
	default:
		return ActionResult{}, nil, NewForbiddenAIError(errors.New("write implementation is not compiled"))
	}
}

func (s *AIActionProposalService) finalizeFailed(ctx context.Context, actor ActorContext, proposalID string, cause error, started time.Time) error {
	aiErr := asAIError(normalizeProposalError("execute AI action proposal", cause))
	return s.db.WithContext(nonNilContext(ctx)).Transaction(func(tx *gorm.DB) error {
		var proposal model.AIActionProposal
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", proposalID).First(&proposal).Error; err != nil {
			return normalizeProposalError("load failed AI action proposal", err)
		}
		if proposal.Status != model.AIActionProposalPendingConfirmation {
			return NewConflictAIError(errors.New("failed proposal state changed"))
		}
		historicalVersion, err := loadHistoricalToolVersionNumber(tx, proposal.ToolVersionID)
		if err != nil {
			return err
		}
		if err := transitionProposalRow(tx, &proposal, model.AIActionProposalExecuting, "", "", ""); err != nil {
			return err
		}
		if err := transitionProposalRow(tx, &proposal, model.AIActionProposalFailed, "", "", aiErr.Code); err != nil {
			return err
		}
		audit := newProposalStateAudit(actor, proposal, historicalVersion, "allowed", model.AIActionProposalFailed, aiErr)
		audit.ConfirmedAt = proposal.ConfirmedAt
		audit.LatencyMS = time.Since(started).Milliseconds()
		if err := tx.Create(&audit).Error; err != nil {
			return normalizeProposalError("audit failed AI action proposal", err)
		}
		return nil
	})
}

func (s *AIActionProposalService) finalizeInvalidated(ctx context.Context, actor ActorContext, proposalID string, cause error, started time.Time) error {
	aiErr := asAIError(normalizeConfirmationDrift(cause))
	return s.db.WithContext(nonNilContext(ctx)).Transaction(func(tx *gorm.DB) error {
		var proposal model.AIActionProposal
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", proposalID).First(&proposal).Error; err != nil {
			return normalizeProposalError("load invalidated AI action proposal", err)
		}
		if proposal.Status != model.AIActionProposalPendingConfirmation {
			return NewConflictAIError(errors.New("invalidated proposal state changed"))
		}
		historicalVersion, err := loadHistoricalToolVersionNumber(tx, proposal.ToolVersionID)
		if err != nil {
			return err
		}
		if err := transitionProposalRow(tx, &proposal, model.AIActionProposalInvalidated, "", "", ""); err != nil {
			return err
		}
		audit := newProposalStateAudit(actor, proposal, historicalVersion, "denied", model.AIActionProposalInvalidated, aiErr)
		audit.LatencyMS = time.Since(started).Milliseconds()
		if err := tx.Create(&audit).Error; err != nil {
			return normalizeProposalError("audit invalidated AI action proposal", err)
		}
		return nil
	})
}

func loadHistoricalToolVersionNumber(tx *gorm.DB, toolVersionID int64) (int, error) {
	var version model.AIToolVersion
	if err := tx.Select("version").First(&version, toolVersionID).Error; err != nil {
		return 0, NewDependencyBadGatewayAIError(errors.New("AI tool governance is unavailable"))
	}
	return version.Version, nil
}

func loadProposalAuditVersion(tx *gorm.DB, proposal model.AIActionProposal) int {
	var creationAudit model.AIToolAuditLog
	if err := tx.Select("tool_version").Where("proposal_id = ? AND confirmation_shown_at IS NOT NULL", proposal.ID).Order("id ASC").First(&creationAudit).Error; err == nil && creationAudit.ToolVersion > 0 {
		return creationAudit.ToolVersion
	}
	version, err := loadHistoricalToolVersionNumber(tx, proposal.ToolVersionID)
	if err != nil {
		return 0
	}
	return version
}

func loadExecutableWriteTool(db *gorm.DB, toolKey string) (*model.ToolDefinition, *model.AIToolVersion, error) {
	toolKey = strings.TrimSpace(toolKey)
	if toolKey == "" {
		return nil, nil, NewNotFoundAIError(errors.New("tool key is required"))
	}
	var logical model.ToolDefinition
	if err := db.Where("name = ?", toolKey).First(&logical).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, NewNotFoundAIError(errors.New("AI write tool is not registered"))
		}
		return nil, nil, NewDependencyBadGatewayAIError(errors.New("AI tool governance is unavailable"))
	}
	if !logical.Enabled || !logical.AIEnabled || logical.ActiveVersionID == nil {
		return nil, nil, NewForbiddenAIError(errors.New("AI write tool is not enabled"))
	}
	var version model.AIToolVersion
	if err := db.Where("id = ? AND tool_definition_id = ? AND review_status = ?", *logical.ActiveVersionID, logical.ID, model.AIToolReviewApproved).First(&version).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, NewForbiddenAIError(errors.New("active AI write tool version is not approved"))
		}
		return nil, nil, NewDependencyBadGatewayAIError(errors.New("AI tool governance is unavailable"))
	}
	if version.OperationType != model.AIToolOperationWrite || !version.ConfirmationRequired {
		return nil, nil, NewForbiddenAIError(errors.New("tool version is not a confirmable write"))
	}
	if _, ok := staticWriteImplementationKeys[version.ImplementationKey]; !ok {
		return nil, nil, NewForbiddenAIError(errors.New("approved write implementation is not compiled"))
	}
	if err := ValidateCompiledAIToolContract(version); err != nil {
		return nil, nil, NewForbiddenAIError(errors.New("approved write tool contract is incompatible with the compiled implementation"))
	}
	return &logical, &version, nil
}

func loadProposalWriteTool(tx *gorm.DB, proposal model.AIActionProposal) (*model.ToolDefinition, *model.AIToolVersion, error) {
	var version model.AIToolVersion
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&version, proposal.ToolVersionID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, NewConflictAIError(errors.New("proposal tool version no longer exists"))
		}
		return nil, nil, NewDependencyBadGatewayAIError(errors.New("AI tool governance is unavailable"))
	}
	var logical model.ToolDefinition
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&logical, version.ToolDefinitionID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, NewConflictAIError(errors.New("proposal tool no longer exists"))
		}
		return nil, nil, NewDependencyBadGatewayAIError(errors.New("AI tool governance is unavailable"))
	}
	if !logical.Enabled || !logical.AIEnabled || logical.ActiveVersionID == nil || *logical.ActiveVersionID != version.ID ||
		version.ReviewStatus != model.AIToolReviewApproved || version.OperationType != model.AIToolOperationWrite ||
		!version.ConfirmationRequired || version.ImplementationKey != proposal.Action {
		return nil, nil, NewConflictAIError(errors.New("proposal tool approval changed"))
	}
	if _, ok := staticWriteImplementationKeys[version.ImplementationKey]; !ok {
		return nil, nil, NewConflictAIError(errors.New("proposal write implementation is unavailable"))
	}
	if err := ValidateCompiledAIToolContract(version); err != nil {
		return nil, nil, NewConflictAIError(errors.New("proposal write tool contract is incompatible with the compiled implementation"))
	}
	return &logical, &version, nil
}

func authorizeWriteTool(db *gorm.DB, actor ActorContext, version model.AIToolVersion) error {
	if err := validateProposalActor(actor); err != nil {
		return err
	}
	permissions, err := decodeStringList(version.RequiredPermissions)
	if err != nil {
		return NewForbiddenAIError(errors.New("tool permission policy is invalid"))
	}
	for _, permission := range permissions {
		if permission == "asset.assign" {
			allowed, err := actorCanAssignAsset(db, actor)
			if err != nil {
				return err
			}
			if !allowed {
				return NewForbiddenAIError(errors.New("actor lacks required permission"))
			}
			continue
		}
		if !authorizePermission(actor, permission) {
			return NewForbiddenAIError(errors.New("actor lacks required permission"))
		}
	}
	return nil
}

func resolveProposalActor(ctx context.Context, tx *gorm.DB, request ActorContext) (ActorContext, error) {
	var user model.User
	if err := tx.First(&user, request.UserID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ActorContext{}, NewUnauthenticatedAIError(errors.New("user not found"))
		}
		return ActorContext{}, NewDependencyBadGatewayAIError(errors.New("actor resolution is unavailable"))
	}
	if !user.IsActive() {
		return ActorContext{}, NewUnauthenticatedAIError(errors.New("user inactive"))
	}
	state, err := model.ResolveAIActorState(nonNilContext(ctx), tx, &user)
	if err != nil {
		return ActorContext{}, NewDependencyBadGatewayAIError(errors.New("actor resolution is unavailable"))
	}
	actor := ActorContext{
		UserID: request.UserID, SessionID: request.SessionID, EffectiveRoles: state.Roles,
		DepartmentScopes: state.DepartmentScopes, LocationScopes: state.LocationScopes,
		ScopedITEngineer: state.ScopedITEngineer, RequestID: request.RequestID,
		AuthenticatedAt: time.Now().UTC(), ClientIP: request.ClientIP, UserAgent: request.UserAgent,
	}
	if actorHasRole(actor.EffectiveRoles, model.RoleAdmin) {
		actor.GlobalDepartmentScope = true
		actor.GlobalLocationScope = true
	}
	return actor, nil
}

func validateProposalActor(actor ActorContext) error {
	if actor.UserID <= 0 || actor.SessionID <= 0 || actor.AuthenticatedAt.IsZero() {
		return NewUnauthenticatedAIError(errors.New("active authenticated actor and chat session are required"))
	}
	return nil
}

func transitionProposalRow(tx *gorm.DB, proposal *model.AIActionProposal, nextStatus, resultSnapshot, resultReference, errorCode string) error {
	if tx == nil || proposal == nil {
		return NewDependencyBadGatewayAIError(errors.New("proposal transition database is unavailable"))
	}
	now := time.Now().UTC().Truncate(time.Second)
	updates := map[string]any{"status": nextStatus, "updated_at": now}
	if nextStatus == model.AIActionProposalExecuting {
		updates["confirmed_at"] = now
	}
	if nextStatus == model.AIActionProposalSucceeded || nextStatus == model.AIActionProposalFailed {
		updates["executed_at"] = now
		updates["result_snapshot"] = resultSnapshot
		updates["result_reference"] = resultReference
		updates["error_code"] = errorCode
	}
	result := tx.Set("allow_ai_action_proposal_transition", true).Model(&model.AIActionProposal{}).
		Where("id = ? AND status = ?", proposal.ID, proposal.Status).Updates(updates)
	if result.Error != nil {
		return normalizeProposalError("transition AI action proposal", result.Error)
	}
	if result.RowsAffected != 1 {
		return NewConflictAIError(errors.New("proposal transition conflict"))
	}
	proposal.Status = nextStatus
	proposal.UpdatedAt = now
	if confirmed, ok := updates["confirmed_at"].(time.Time); ok {
		proposal.ConfirmedAt = &confirmed
	}
	if executed, ok := updates["executed_at"].(time.Time); ok {
		proposal.ExecutedAt = &executed
	}
	if nextStatus == model.AIActionProposalSucceeded || nextStatus == model.AIActionProposalFailed {
		proposal.ResultSnapshot = resultSnapshot
		proposal.ResultReference = resultReference
		proposal.ErrorCode = errorCode
	}
	return nil
}

func canonicalJSON(value any) (string, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	var normalized any
	if unmarshalErr := json.Unmarshal(encoded, &normalized); unmarshalErr != nil {
		return "", unmarshalErr
	}
	encoded, err = json.Marshal(normalized)
	return string(encoded), err
}

func proposalHash(proposal model.AIActionProposal) string {
	payload := struct {
		NormalizedParams string `json:"normalized_params"`
		Summary          string `json:"summary"`
		UserID           string `json:"user_id"`
		SessionID        string `json:"session_id"`
		ToolVersionID    string `json:"tool_version_id"`
		ResourceVersion  string `json:"resource_version"`
	}{
		NormalizedParams: proposal.NormalizedParams,
		Summary:          proposal.Summary,
		UserID:           strconv.FormatInt(proposal.UserID, 10), SessionID: proposal.SessionID,
		ToolVersionID: strconv.FormatInt(proposal.ToolVersionID, 10), ResourceVersion: proposal.ResourceVersion,
	}
	encoded, _ := json.Marshal(payload)
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:])
}

func validProposalHash(proposal model.AIActionProposal) bool {
	expected := proposalHash(proposal)
	return subtle.ConstantTimeCompare([]byte(expected), []byte(proposal.ParamsHash)) == 1
}

func randomProposalID() (string, error) {
	bytes := make([]byte, 24)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(bytes), nil
}

type returnProposalParameters struct {
	AssetID      string `json:"asset_id"`
	DepartmentID string `json:"department_id"`
	Remark       string `json:"remark"`
}

func decodeReturnProposalInput(encoded, resourceVersion string) (RequestAssetReturnInput, error) {
	var params returnProposalParameters
	if err := decodeStoredProposalParameters(encoded, &params); err != nil {
		return RequestAssetReturnInput{}, err
	}
	assetID, err := parseProposalID("asset_id", params.AssetID, true)
	if err != nil {
		return RequestAssetReturnInput{}, err
	}
	departmentID, err := parseProposalID("department_id", params.DepartmentID, false)
	if err != nil {
		return RequestAssetReturnInput{}, err
	}
	input := RequestAssetReturnInput{AssetID: assetID, Remark: params.Remark, ResourceVersion: resourceVersion}
	if departmentID > 0 {
		input.DepartmentID = &departmentID
	}
	return input, nil
}

type assignProposalParameters struct {
	AssetID      string `json:"asset_id"`
	TargetUserID string `json:"target_user_id"`
	DepartmentID string `json:"department_id"`
	Location     string `json:"location"`
	Ownership    string `json:"ownership"`
	Remark       string `json:"remark"`
}

func decodeAssignProposalInput(encoded, resourceVersion string) (AssignAssetInput, error) {
	var params assignProposalParameters
	if err := decodeStoredProposalParameters(encoded, &params); err != nil {
		return AssignAssetInput{}, err
	}
	assetID, err := parseProposalID("asset_id", params.AssetID, true)
	if err != nil {
		return AssignAssetInput{}, err
	}
	targetUserID, err := parseProposalID("target_user_id", params.TargetUserID, true)
	if err != nil {
		return AssignAssetInput{}, err
	}
	departmentID, err := parseProposalID("department_id", params.DepartmentID, false)
	if err != nil {
		return AssignAssetInput{}, err
	}
	input := AssignAssetInput{
		AssetID: assetID, TargetUserID: targetUserID, Location: params.Location,
		Ownership: params.Ownership, Remark: params.Remark, ResourceVersion: resourceVersion,
	}
	if departmentID > 0 {
		input.DepartmentID = &departmentID
	}
	return input, nil
}

type workflowProposalParameters struct {
	WorkflowID string `json:"workflow_id"`
	Comment    string `json:"comment"`
}

func decodeWorkflowProposalInput(encoded, implementationKey, resourceVersion string) (WorkflowActionInput, error) {
	var params workflowProposalParameters
	if err := decodeStoredProposalParameters(encoded, &params); err != nil {
		return WorkflowActionInput{}, err
	}
	action := model.StepActionApprove
	if implementationKey == "workflow.reject" {
		action = model.StepActionReject
	}
	if strings.TrimSpace(params.WorkflowID) == "" {
		return WorkflowActionInput{}, NewInvalidArgumentAIError(errors.New("workflow_id is required"))
	}
	return WorkflowActionInput{
		WorkflowID: params.WorkflowID, Action: action, Comment: params.Comment,
		ResourceVersion: resourceVersion,
	}, nil
}

func decodeStoredProposalParameters(encoded string, target any) error {
	if !json.Valid([]byte(encoded)) {
		return NewConflictAIError(errors.New("stored proposal parameters are invalid"))
	}
	if err := decodeGatewayParameters(mustDecodeProposalMap(encoded), target); err != nil {
		return err
	}
	return nil
}

func mustDecodeProposalMap(encoded string) map[string]any {
	var values map[string]any
	_ = json.Unmarshal([]byte(encoded), &values)
	return values
}

func parseProposalID(name, value string, required bool) (int64, error) {
	value = strings.TrimSpace(value)
	if value == "" && !required {
		return 0, nil
	}
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id <= 0 {
		return 0, NewInvalidArgumentAIError(fmt.Errorf("%s must be a positive string ID", name))
	}
	return id, nil
}

func assetActionResultMap(result AssetActionResult) map[string]any {
	return map[string]any{
		"asset_id": strconv.FormatInt(result.AssetID, 10), "asset_no": result.AssetNo,
		"workflow_id": result.WorkflowID, "new_status": result.NewStatus,
		"forced_recall": result.ForcedRecall, "operation_log_id": strconv.FormatInt(result.OperationLogID, 10),
	}
}

func workflowActionResultMap(result WorkflowActionResult) map[string]any {
	return map[string]any{
		"workflow_id": result.WorkflowID, "display_no": result.DisplayNo, "status": result.Status,
		"current_step": result.CurrentStep, "step_id": strconv.FormatInt(result.StepID, 10),
		"operation_log_id": strconv.FormatInt(result.OperationLogID, 10),
	}
}

func newWriteAudit(actor ActorContext, toolKey string, raw map[string]any) model.AIToolAuditLog {
	roles, _ := json.Marshal(actor.EffectiveRoles)
	departments, _ := json.Marshal(actor.DepartmentScopes)
	locations, _ := json.Marshal(actor.LocationScopes)
	keys := make([]string, 0, len(raw))
	for key := range raw {
		keys = append(keys, strings.TrimSpace(key))
	}
	sortStrings(keys)
	sanitized, _ := json.Marshal(map[string]any{"parameter_keys": keys, "parameter_count": len(keys)})
	return model.AIToolAuditLog{
		TraceID: actor.RequestID, RequestID: actor.RequestID, SessionID: strconv.FormatInt(actor.SessionID, 10),
		UserID: actor.UserID, EffectiveRoles: string(roles), DepartmentScopes: string(departments),
		LocationScopes: string(locations), ToolKey: toolKey, OperationType: model.AIToolOperationWrite,
		SanitizedParams: string(sanitized), ClientIP: actor.ClientIP, UserAgent: actor.UserAgent,
	}
}

func newProposalStateAudit(actor ActorContext, proposal model.AIActionProposal, version int, decision, status string, public *AIError) model.AIToolAuditLog {
	audit := newWriteAudit(actor, proposal.Action, mustDecodeProposalMap(proposal.NormalizedParams))
	audit.ProposalID = proposal.ID
	audit.ToolVersion = version
	audit.ResourceType = proposal.ResourceType
	audit.ResourceID = proposal.ResourceID
	audit.PolicyDecision = decision
	audit.ExecutionStatus = status
	if public != nil {
		audit.DenialReason = public.PublicMessage
		audit.ErrorCode = public.Code
	}
	return audit
}

func (s *AIActionProposalService) persistProposalAudit(ctx context.Context, db *gorm.DB, audit *model.AIToolAuditLog) error {
	if s == nil || db == nil || audit == nil {
		return NewDependencyBadGatewayAIError(errors.New("AI audit database is unavailable"))
	}
	if err := db.WithContext(nonNilContext(ctx)).Create(audit).Error; err != nil {
		return NewDependencyBadGatewayAIError(errors.New("AI audit persistence failed"))
	}
	return nil
}

func normalizeProposalError(operation string, err error) error {
	if err == nil {
		return nil
	}
	var aiErr *AIError
	if errors.As(err, &aiErr) {
		return aiErr
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return NewNotFoundAIError(errors.New("proposal resource not found"))
	}
	type sqlStateCarrier interface{ SQLState() string }
	var stateErr sqlStateCarrier
	if errors.As(err, &stateErr) {
		switch strings.ToUpper(strings.TrimSpace(stateErr.SQLState())) {
		case "40001", "40P01":
			return NewConflictAIError(errors.New("proposal transaction conflicted concurrently"))
		}
	}
	lower := strings.ToLower(err.Error())
	if strings.Contains(lower, "database is locked") || strings.Contains(lower, "database table is locked") ||
		strings.Contains(lower, "transition conflict") || strings.Contains(lower, "sqlstate 40001") ||
		strings.Contains(lower, "sqlstate 40p01") || strings.Contains(lower, "could not serialize access") ||
		strings.Contains(lower, "deadlock detected") {
		return NewConflictAIError(errors.New("proposal changed concurrently"))
	}
	return NewDependencyBadGatewayAIError(fmt.Errorf("%s failed", operation))
}

func isConfirmationDrift(err error) bool {
	aiErr := asAIError(err)
	switch aiErr.Code {
	case AIErrorCodeInvalidArgument, AIErrorCodeUnauthenticated, AIErrorCodeForbidden,
		AIErrorCodeNotFound, AIErrorCodeConflict, AIErrorCodeGone:
		return true
	default:
		return false
	}
}

func normalizeConfirmationDrift(err error) error {
	if !isConfirmationDrift(err) {
		return normalizeProposalError("confirm AI action proposal", err)
	}
	return NewConflictAIError(errors.New("proposal resources or authorization changed during confirmation"))
}

func asAIError(err error) *AIError {
	var aiErr *AIError
	if errors.As(err, &aiErr) {
		return aiErr
	}
	return NewDependencyBadGatewayAIError(errors.New("AI proposal operation failed"))
}

func sortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}
