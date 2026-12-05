package service

import (
	"encoding/json"
	"fmt"
	"strings"

	"ITAssetPro/internal/model"
)

type compiledAIToolContract struct {
	operation  string
	permission string
	inputs     map[string]string
	outputs    map[string]struct{}
}

type reviewedInputSchema struct {
	Type                 string                     `json:"type"`
	Properties           map[string]json.RawMessage `json:"properties"`
	Required             []string                   `json:"required,omitempty"`
	AdditionalProperties *bool                      `json:"additionalProperties,omitempty"`
}

type reviewedInputProperty struct {
	Type string `json:"type"`
}

var compiledAIToolContracts = map[string]compiledAIToolContract{
	"asset.my.list":                readToolContract("asset.self.read", queryInputTypes(), reviewedToolOutputPaths["asset.my.list"]),
	"asset.my.detail":              readToolContract("asset.self.read", referenceInputTypes(), reviewedToolOutputPaths["asset.my.detail"]),
	"asset.my.assignment_history":  readToolContract("asset.self.read", referenceInputTypes(), reviewedToolOutputPaths["asset.my.assignment_history"]),
	"asset.my.flow_history":        readToolContract("asset.self.read", referenceInputTypes(), reviewedToolOutputPaths["asset.my.flow_history"]),
	"asset.scoped.list":            readToolContract("asset.scope.read", queryInputTypes(), reviewedToolOutputPaths["asset.scoped.list"]),
	"asset.scoped.detail":          readToolContract("asset.scope.read", referenceInputTypes(), reviewedToolOutputPaths["asset.scoped.detail"]),
	"asset.assignable.users":       readToolContract("asset.assign", inputTypes("keyword", "string", "limit", "integer"), reviewedToolOutputPaths["asset.assignable.users"]),
	"asset.assignable.departments": readToolContract("asset.assign", inputTypes(), reviewedToolOutputPaths["asset.assignable.departments"]),
	"asset.assignable.locations":   readToolContract("asset.assign", inputTypes(), reviewedToolOutputPaths["asset.assignable.locations"]),
	"workflow.my.pending":          readToolContract("workflow.self.read", inputTypes("limit", "integer"), reviewedToolOutputPaths["workflow.my.pending"]),
	"workflow.my.detail":           readToolContract("workflow.self.read", inputTypes("id", "string", "workflow_id", "string"), reviewedToolOutputPaths["workflow.my.detail"]),
	"asset.return.request":         writeToolContract("asset.return.self", inputTypes("asset_id", "string", "department_id", "string", "remark", "string"), "asset_id", "asset_no", "workflow_id", "new_status", "forced_recall", "operation_log_id"),
	"asset.assign":                 writeToolContract("asset.assign", inputTypes("asset_id", "string", "target_user_id", "string", "department_id", "string", "location", "string", "ownership", "string", "remark", "string"), "asset_id", "asset_no", "workflow_id", "new_status", "forced_recall", "operation_log_id"),
	"workflow.approve":             writeToolContract("workflow.handle", inputTypes("workflow_id", "string", "comment", "string"), "workflow_id", "display_no", "status", "current_step", "step_id", "operation_log_id"),
	"workflow.reject":              writeToolContract("workflow.handle", inputTypes("workflow_id", "string", "comment", "string"), "workflow_id", "display_no", "status", "current_step", "step_id", "operation_log_id"),
}

func readToolContract(permission string, inputs map[string]string, outputs map[string]struct{}) compiledAIToolContract {
	return compiledAIToolContract{operation: model.AIToolOperationRead, permission: permission, inputs: inputs, outputs: outputs}
}

func writeToolContract(permission string, inputs map[string]string, outputs ...string) compiledAIToolContract {
	return compiledAIToolContract{operation: model.AIToolOperationWrite, permission: permission, inputs: inputs, outputs: reviewedOutputPaths(outputs...)}
}

func queryInputTypes() map[string]string {
	return inputTypes("keyword", "string", "category", "string", "status", "string", "department_id", "string", "location", "string", "limit", "integer")
}

func referenceInputTypes() map[string]string {
	return inputTypes("id", "string", "asset_no", "string", "query", "string")
}

func inputTypes(values ...string) map[string]string {
	result := make(map[string]string, len(values)/2)
	for index := 0; index+1 < len(values); index += 2 {
		result[values[index]] = values[index+1]
	}
	return result
}

// ValidateCompiledAIToolContract ensures the reviewed data can only invoke the
// compiled implementation with its known inputs, permission, and output DTO.
func ValidateCompiledAIToolContract(version model.AIToolVersion) error {
	key := strings.TrimSpace(version.ImplementationKey)
	contract, ok := compiledAIToolContracts[key]
	if !ok || !IsCompiledAIToolImplementation(key, version.OperationType) || version.OperationType != contract.operation {
		return fmt.Errorf("implementation_key is not registered for operation_type")
	}
	permissions, err := decodeStringList(version.RequiredPermissions)
	if err != nil || len(permissions) != 1 || permissions[0] != contract.permission {
		return fmt.Errorf("required permission policy is incompatible with compiled implementation")
	}
	if err := validateCompiledInputSchema(version, contract); err != nil {
		return err
	}
	if err := validateCompiledOutputPolicy(version, contract); err != nil {
		return err
	}
	return nil
}

func validateCompiledInputSchema(version model.AIToolVersion, contract compiledAIToolContract) error {
	var schema reviewedInputSchema
	if err := decodeStrictJSON(version.InputSchema, &schema); err != nil {
		return fmt.Errorf("input schema is invalid: %w", err)
	}
	if schema.Type != "object" {
		return fmt.Errorf("input schema type must be object")
	}
	if schema.Properties == nil {
		return fmt.Errorf("input schema properties must be an object")
	}
	if schema.AdditionalProperties == nil || *schema.AdditionalProperties {
		return fmt.Errorf("input schema must explicitly reject additional properties")
	}
	for key, raw := range schema.Properties {
		expectedType, ok := contract.inputs[key]
		if !ok {
			return fmt.Errorf("input schema field %q is not compiled", key)
		}
		var property reviewedInputProperty
		if err := decodeStrictJSON(string(raw), &property); err != nil || property.Type != expectedType {
			return fmt.Errorf("input schema field %q must have compiled type %q", key, expectedType)
		}
	}
	var policy *parameterPolicy
	if err := decodeStrictJSON(version.ParameterPolicy, &policy); err != nil {
		return fmt.Errorf("parameter policy is invalid: %w", err)
	}
	if policy == nil {
		return fmt.Errorf("parameter policy must be an object")
	}
	allowed, err := reviewedFieldSet(policy.Allowed, "parameter policy allowed")
	if err != nil {
		return err
	}
	policyRequired, err := reviewedFieldSet(policy.Required, "parameter policy required")
	if err != nil {
		return err
	}
	schemaRequired, err := reviewedFieldSet(schema.Required, "input schema required")
	if err != nil {
		return err
	}
	for key := range allowed {
		if _, ok := schema.Properties[key]; !ok {
			return fmt.Errorf("parameter %q is absent from input schema", key)
		}
		if _, ok := contract.inputs[key]; !ok {
			return fmt.Errorf("parameter %q is not compiled", key)
		}
	}
	for key := range policyRequired {
		if _, ok := allowed[key]; !ok {
			return fmt.Errorf("required parameter %q is not allowed", key)
		}
		if _, ok := schemaRequired[key]; !ok {
			return fmt.Errorf("parameter policy required field %q is not required by input schema", key)
		}
	}
	for key := range schemaRequired {
		if _, ok := schema.Properties[key]; !ok {
			return fmt.Errorf("input schema required field %q has no property", key)
		}
		if _, ok := allowed[key]; !ok {
			return fmt.Errorf("input schema required field %q is not allowed by parameter policy", key)
		}
		if _, ok := policyRequired[key]; !ok {
			return fmt.Errorf("input schema required field %q is not required by parameter policy", key)
		}
	}
	return nil
}

func reviewedFieldSet(values []string, label string) (map[string]struct{}, error) {
	result := make(map[string]struct{}, len(values))
	for _, raw := range values {
		value := strings.TrimSpace(raw)
		if value == "" {
			return nil, fmt.Errorf("%s contains a blank field", label)
		}
		if _, duplicate := result[value]; duplicate {
			return nil, fmt.Errorf("%s repeats field %q", label, value)
		}
		result[value] = struct{}{}
	}
	return result, nil
}

func validateCompiledOutputPolicy(version model.AIToolVersion, contract compiledAIToolContract) error {
	var policy outputPolicy
	if err := decodeStrictJSON(version.OutputPolicy, &policy); err != nil {
		return fmt.Errorf("output policy is invalid: %w", err)
	}
	if len(policy.Allow) == 0 {
		return fmt.Errorf("output policy requires reviewed fields")
	}
	if policy.MaxItems <= 0 {
		return fmt.Errorf("output policy requires a positive item limit")
	}
	seen := make(map[string]struct{}, len(policy.Allow))
	for _, raw := range policy.Allow {
		path := strings.TrimSpace(raw)
		if _, ok := contract.outputs[path]; !ok {
			return fmt.Errorf("unreviewed output field %q", path)
		}
		if _, ok := seen[path]; ok {
			return fmt.Errorf("duplicate output field %q", path)
		}
		seen[path] = struct{}{}
	}
	return nil
}
