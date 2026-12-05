package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"ITAssetPro/internal/model"
)

type PolicyDecision struct {
	Allowed bool
	Code    string
	Reason  string
}

type AIPolicyEngine struct{}

type parameterPolicy struct {
	Allowed  []string `json:"allowed"`
	Required []string `json:"required"`
}

var actorOwnedParameterKeys = map[string]struct{}{
	"user_id": {}, "requester_id": {}, "roles": {}, "department_scopes": {}, "location_scopes": {},
	"endpoint": {}, "url": {}, "headers": {}, "authorization": {}, "sql": {}, "method": {}, "responsible_user_id": {},
	"credential": {}, "credentials": {}, "password": {}, "token": {}, "api_key": {}, "secret": {},
}

func (p *AIPolicyEngine) AuthorizeTool(actor ActorContext, tool model.AIToolVersion) PolicyDecision {
	if actor.UserID <= 0 || actor.AuthenticatedAt.IsZero() {
		return PolicyDecision{Code: AIErrorCodeUnauthenticated, Reason: "an active authenticated user is required"}
	}
	permissions, err := decodeStringList(tool.RequiredPermissions)
	if err != nil {
		return PolicyDecision{Code: AIErrorCodeForbidden, Reason: "tool permission policy is invalid"}
	}
	for _, permission := range permissions {
		if !authorizePermission(actor, permission) {
			return PolicyDecision{Code: AIErrorCodeForbidden, Reason: "actor lacks required permission"}
		}
	}
	reason := "gateway authorization granted"
	if containsString(permissions, "workflow.handle") {
		reason = "gateway authorization granted; Domain Service validation remains required"
	}
	return PolicyDecision{Allowed: true, Code: "allowed", Reason: reason}
}

func authorizePermission(actor ActorContext, permission string) bool {
	switch permission {
	case "asset.self.read", "asset.return.self", "workflow.self.read", "workflow.handle":
		return true
	case "asset.scope.read":
		return actorHasRole(actor.EffectiveRoles, model.RoleAdmin) || actorHasRole(actor.EffectiveRoles, model.RoleAssetAdmin) || actorHasRole(actor.EffectiveRoles, model.RoleITEngineer)
	case "asset.assign":
		return hasConfiguredAssignmentRole(actor)
	default:
		return false
	}
}

func hasConfiguredAssignmentRole(actor ActorContext) bool {
	allowed := map[string]struct{}{
		model.RoleAdmin: {}, model.RoleAssetAdmin: {}, model.RoleITEngineer: {}, "scoped_it_engineer": {},
	}
	if value, err := model.GetSettingValue("permission.assign_roles"); err == nil && strings.TrimSpace(value) != "" {
		configured, decodeErr := decodeStringList(value)
		if decodeErr == nil && len(configured) > 0 {
			allowed = make(map[string]struct{}, len(configured))
			for _, role := range configured {
				allowed[role] = struct{}{}
			}
		}
	}
	for _, role := range actor.EffectiveRoles {
		if _, ok := allowed[role]; ok {
			return true
		}
	}
	_, configuredForScopedIT := allowed["scoped_it_engineer"]
	return configuredForScopedIT && actor.ScopedITEngineer
}

func (p *AIPolicyEngine) ValidateParameters(tool model.AIToolVersion, raw map[string]any) (map[string]any, error) {
	var policy parameterPolicy
	if err := decodeStrictJSON(tool.ParameterPolicy, &policy); err != nil {
		return nil, NewInvalidArgumentAIError(fmt.Errorf("decode parameter policy: %w", err))
	}
	allowed := make(map[string]struct{}, len(policy.Allowed))
	for _, key := range policy.Allowed {
		key = strings.TrimSpace(key)
		if key == "" {
			return nil, NewInvalidArgumentAIError(errorsNew("parameter policy contains a blank field"))
		}
		if _, forbidden := actorOwnedParameterKeys[strings.ToLower(key)]; forbidden {
			return nil, NewInvalidArgumentAIError(fmt.Errorf("parameter policy permits actor-owned field %q", key))
		}
		if _, duplicate := allowed[key]; duplicate {
			return nil, NewInvalidArgumentAIError(fmt.Errorf("parameter policy repeats field %q", key))
		}
		allowed[key] = struct{}{}
	}
	for _, key := range policy.Required {
		key = strings.TrimSpace(key)
		if _, exists := allowed[key]; !exists {
			return nil, NewInvalidArgumentAIError(fmt.Errorf("required field %q is not allowed", key))
		}
	}
	result := make(map[string]any, len(raw))
	for key, value := range raw {
		canonicalKey := strings.ToLower(strings.TrimSpace(key))
		if _, forbidden := actorOwnedParameterKeys[canonicalKey]; forbidden {
			return nil, NewInvalidArgumentAIError(fmt.Errorf("actor-owned parameter %q", key))
		}
		if _, exists := allowed[key]; !exists {
			return nil, NewInvalidArgumentAIError(fmt.Errorf("parameter %q is not allowed", key))
		}
		if err := rejectReservedParameterValue(value); err != nil {
			return nil, NewInvalidArgumentAIError(err)
		}
		result[key] = value
	}
	for _, key := range policy.Required {
		if _, exists := result[strings.TrimSpace(key)]; !exists {
			return nil, NewClarificationAIError(fmt.Errorf("required parameter %q is missing", key))
		}
	}
	return result, nil
}

func rejectReservedParameterValue(value any) error {
	switch typed := value.(type) {
	case map[string]any:
		for key, nested := range typed {
			if _, reserved := actorOwnedParameterKeys[strings.ToLower(strings.TrimSpace(key))]; reserved {
				return fmt.Errorf("actor-owned nested parameter %q", key)
			}
			if err := rejectReservedParameterValue(nested); err != nil {
				return err
			}
		}
	case []any:
		for _, nested := range typed {
			if err := rejectReservedParameterValue(nested); err != nil {
				return err
			}
		}
	}
	return nil
}

func decodeStrictJSON(raw string, target any) error {
	decoder := json.NewDecoder(bytes.NewBufferString(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return fmt.Errorf("unexpected trailing JSON")
		}
		return err
	}
	return nil
}

func decodeStringList(raw string) ([]string, error) {
	var values []string
	if err := decodeStrictJSON(raw, &values); err != nil {
		return nil, err
	}
	result := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			return nil, fmt.Errorf("blank list value")
		}
		if _, exists := seen[value]; exists {
			return nil, fmt.Errorf("duplicate list value %q", value)
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result, nil
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func errorsNew(message string) error { return fmt.Errorf("%s", message) }
