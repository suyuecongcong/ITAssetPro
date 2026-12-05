package service

import (
	"fmt"
	"strings"
)

type outputPolicy struct {
	Allow    []string `json:"allow"`
	MaxItems int      `json:"max_items"`
}

var reviewedToolOutputPaths = map[string]map[string]struct{}{
	"asset.my.list": reviewedOutputPaths(
		"asset_no", "name", "category", "brand", "model", "status",
	),
	"asset.my.detail": reviewedOutputPaths(
		"asset_no", "name", "category", "brand", "model", "serial_number", "cpu", "memory", "disk", "gpu", "os", "warranty_expiry", "status",
	),
	"asset.my.assignment_history": reviewedOutputPaths("asset_no", "event_type", "at"),
	"asset.my.flow_history":       reviewedOutputPaths("asset_no", "flow_type", "from", "to", "at"),
	"asset.scoped.list": reviewedOutputPaths(
		"asset_no", "name", "category", "brand", "model", "status",
	),
	"asset.scoped.detail": reviewedOutputPaths(
		"asset_no", "name", "category", "brand", "model", "serial_number", "cpu", "memory", "disk", "gpu", "os", "warranty_expiry", "status",
	),
	"asset.assignable.users":       reviewedOutputPaths("id", "username", "real_name", "department_id"),
	"asset.assignable.departments": reviewedOutputPaths("id", "name"),
	"asset.assignable.locations":   reviewedOutputPaths("location"),
	"workflow.my.pending": reviewedOutputPaths(
		"id", "business_type", "current_step", "current_role", "status", "created_at",
	),
	"workflow.my.detail": reviewedOutputPaths(
		"id", "business_type", "current_step", "current_role", "total_steps", "status", "created_at", "updated_at",
		"steps.step_no", "steps.role", "steps.action", "steps.handled_at", "steps.created_at",
	),
}

type outputProjection map[string]outputProjection

func reviewedOutputPaths(paths ...string) map[string]struct{} {
	result := make(map[string]struct{}, len(paths))
	for _, path := range paths {
		result[path] = struct{}{}
	}
	return result
}

func FilterToolOutput(implementationKey, policyJSON string, payload any) (any, error) {
	reviewed, known := reviewedToolOutputPaths[strings.TrimSpace(implementationKey)]
	if !known {
		return nil, NewInvalidArgumentAIError(fmt.Errorf("output DTO is not reviewed"))
	}
	var policy outputPolicy
	if err := decodeStrictJSON(policyJSON, &policy); err != nil {
		return nil, NewInvalidArgumentAIError(fmt.Errorf("decode output policy: %w", err))
	}
	if len(policy.Allow) == 0 {
		return nil, NewInvalidArgumentAIError(fmt.Errorf("output policy requires reviewed fields"))
	}
	projection := make(outputProjection)
	seen := make(map[string]struct{}, len(policy.Allow))
	for _, rawPath := range policy.Allow {
		path := strings.TrimSpace(rawPath)
		if _, ok := reviewed[path]; !ok {
			return nil, NewInvalidArgumentAIError(fmt.Errorf("unreviewed output field %q", path))
		}
		if _, duplicate := seen[path]; duplicate {
			return nil, NewInvalidArgumentAIError(fmt.Errorf("duplicate output field %q", path))
		}
		seen[path] = struct{}{}
		addOutputProjectionPath(projection, strings.Split(path, "."))
	}
	return projectToolOutput(projection, policy.MaxItems, payload)
}

func addOutputProjectionPath(projection outputProjection, path []string) {
	if len(path) == 0 {
		return
	}
	child, exists := projection[path[0]]
	if !exists {
		child = make(outputProjection)
		projection[path[0]] = child
	}
	addOutputProjectionPath(child, path[1:])
}

func projectToolOutput(projection outputProjection, maxItems int, payload any) (any, error) {
	switch value := payload.(type) {
	case map[string]any:
		return projectOutputObject(projection, maxItems, value)
	case []map[string]any:
		return projectOutputMapList(projection, maxItems, value)
	case []any:
		return projectOutputList(projection, maxItems, value)
	default:
		return nil, NewInvalidArgumentAIError(fmt.Errorf("output payload must be an object or list"))
	}
}

func projectOutputMapList(projection outputProjection, maxItems int, values []map[string]any) ([]map[string]any, error) {
	if maxItems <= 0 {
		return nil, NewInvalidArgumentAIError(fmt.Errorf("list output requires a positive item limit"))
	}
	limit := min(len(values), maxItems)
	filtered := make([]map[string]any, 0, limit)
	for _, item := range values[:limit] {
		projected, err := projectOutputObject(projection, maxItems, item)
		if err != nil {
			return nil, err
		}
		filtered = append(filtered, projected)
	}
	return filtered, nil
}

func projectOutputList(projection outputProjection, maxItems int, values []any) ([]any, error) {
	if maxItems <= 0 {
		return nil, NewInvalidArgumentAIError(fmt.Errorf("list output requires a positive item limit"))
	}
	limit := min(len(values), maxItems)
	filtered := make([]any, 0, limit)
	for _, item := range values[:limit] {
		object, ok := item.(map[string]any)
		if !ok {
			return nil, NewInvalidArgumentAIError(fmt.Errorf("output item must be an object"))
		}
		projected, err := projectOutputObject(projection, maxItems, object)
		if err != nil {
			return nil, err
		}
		filtered = append(filtered, projected)
	}
	return filtered, nil
}

func projectOutputObject(projection outputProjection, maxItems int, value map[string]any) (map[string]any, error) {
	filtered := make(map[string]any, len(projection))
	for key, nestedProjection := range projection {
		item, exists := value[key]
		if !exists {
			continue
		}
		if len(nestedProjection) == 0 {
			if !isReviewedOutputScalar(item) {
				return nil, NewInvalidArgumentAIError(fmt.Errorf("output field %q must be a reviewed scalar or scalar list", key))
			}
			filtered[key] = item
			continue
		}
		nested, err := projectNestedOutput(nestedProjection, maxItems, item)
		if err != nil {
			return nil, err
		}
		filtered[key] = nested
	}
	return filtered, nil
}

func projectNestedOutput(projection outputProjection, maxItems int, value any) (any, error) {
	switch typed := value.(type) {
	case map[string]any:
		return projectOutputObject(projection, maxItems, typed)
	case []map[string]any:
		items := make([]any, len(typed))
		for index := range typed {
			items[index] = typed[index]
		}
		return projectOutputList(projection, maxItems, items)
	case []any:
		return projectOutputList(projection, maxItems, typed)
	default:
		return nil, NewInvalidArgumentAIError(fmt.Errorf("nested output must be an object or object list"))
	}
}

func isReviewedOutputScalar(value any) bool {
	switch typed := value.(type) {
	case nil, string, bool, float64, float32, int, int64, int32, uint, uint64, uint32:
		return true
	case []string, []bool, []float64, []int, []int64:
		return true
	case []any:
		for _, item := range typed {
			if !isReviewedOutputScalar(item) {
				return false
			}
		}
		return true
	default:
		return false
	}
}
