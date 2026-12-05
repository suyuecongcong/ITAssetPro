package model

import (
	"encoding/json"
	"fmt"
	"sort"

	"gorm.io/gorm"
)

type governedAIToolDefault struct {
	key                  string
	operation            string
	risk                 string
	permission           string
	confirmationRequired bool
	inputs               map[string]string
	allowed              []string
	required             []string
	outputs              []string
}

func governedAIToolDefaults() []governedAIToolDefault {
	return []governedAIToolDefault{
		governedDefault("asset.my.list", AIToolOperationRead, AIToolRiskNormal, "asset.self.read", false, querySeedInputs(), nil, listSeedOutputs()),
		governedDefault("asset.my.detail", AIToolOperationRead, AIToolRiskSensitive, "asset.self.read", false, referenceSeedInputs(), nil, detailSeedOutputs()),
		governedDefault("asset.my.assignment_history", AIToolOperationRead, AIToolRiskSensitive, "asset.self.read", false, referenceSeedInputs(), nil, []string{"asset_no", "event_type", "at"}),
		governedDefault("asset.my.flow_history", AIToolOperationRead, AIToolRiskSensitive, "asset.self.read", false, referenceSeedInputs(), nil, []string{"asset_no", "flow_type", "from", "to", "at"}),
		governedDefault("asset.scoped.list", AIToolOperationRead, AIToolRiskSensitive, "asset.scope.read", false, querySeedInputs(), nil, listSeedOutputs()),
		governedDefault("asset.scoped.detail", AIToolOperationRead, AIToolRiskSensitive, "asset.scope.read", false, referenceSeedInputs(), nil, detailSeedOutputs()),
		governedDefault("asset.assignable.users", AIToolOperationRead, AIToolRiskSensitive, "asset.assign", false, seedInputs("keyword", "string", "limit", "integer"), nil, []string{"id", "username", "real_name", "department_id"}),
		governedDefault("asset.assignable.departments", AIToolOperationRead, AIToolRiskNormal, "asset.assign", false, seedInputs(), nil, []string{"id", "name"}),
		governedDefault("asset.assignable.locations", AIToolOperationRead, AIToolRiskNormal, "asset.assign", false, seedInputs(), nil, []string{"location"}),
		governedDefault("workflow.my.pending", AIToolOperationRead, AIToolRiskSensitive, "workflow.self.read", false, seedInputs("limit", "integer"), nil, []string{"id", "business_type", "current_step", "current_role", "status", "created_at"}),
		governedDefault("workflow.my.detail", AIToolOperationRead, AIToolRiskSensitive, "workflow.self.read", false, seedInputs("id", "string", "workflow_id", "string"), nil, []string{"id", "business_type", "current_step", "current_role", "total_steps", "status", "created_at", "updated_at", "steps.step_no", "steps.role", "steps.action", "steps.handled_at", "steps.created_at"}),
		governedDefault("asset.return.request", AIToolOperationWrite, AIToolRiskHigh, "asset.return.self", true, seedInputs("asset_id", "string", "department_id", "string", "remark", "string"), []string{"asset_id"}, assetWriteSeedOutputs()),
		governedDefault("asset.assign", AIToolOperationWrite, AIToolRiskHigh, "asset.assign", true, seedInputs("asset_id", "string", "target_user_id", "string", "department_id", "string", "location", "string", "ownership", "string", "remark", "string"), []string{"asset_id", "target_user_id", "location"}, assetWriteSeedOutputs()),
		governedDefault("workflow.approve", AIToolOperationWrite, AIToolRiskHigh, "workflow.handle", true, seedInputs("workflow_id", "string", "comment", "string"), []string{"workflow_id"}, workflowWriteSeedOutputs()),
		governedDefault("workflow.reject", AIToolOperationWrite, AIToolRiskHigh, "workflow.handle", true, seedInputs("workflow_id", "string", "comment", "string"), []string{"workflow_id", "comment"}, workflowWriteSeedOutputs()),
	}
}

func governedDefault(key, operation, risk, permission string, confirmation bool, inputs map[string]string, required, outputs []string) governedAIToolDefault {
	allowed := make([]string, 0, len(inputs))
	for key := range inputs {
		allowed = append(allowed, key)
	}
	sort.Strings(allowed)
	return governedAIToolDefault{key: key, operation: operation, risk: risk, permission: permission, confirmationRequired: confirmation, inputs: inputs, allowed: allowed, required: required, outputs: outputs}
}

func seedInputs(values ...string) map[string]string {
	result := make(map[string]string, len(values)/2)
	for index := 0; index+1 < len(values); index += 2 {
		result[values[index]] = values[index+1]
	}
	return result
}

func querySeedInputs() map[string]string {
	return seedInputs("keyword", "string", "category", "string", "status", "string", "department_id", "string", "location", "string", "limit", "integer")
}

func referenceSeedInputs() map[string]string {
	return seedInputs("id", "string", "asset_no", "string", "query", "string")
}

func listSeedOutputs() []string {
	return []string{"asset_no", "name", "category", "brand", "model", "status"}
}

func detailSeedOutputs() []string {
	return []string{"asset_no", "name", "category", "brand", "model", "serial_number", "cpu", "memory", "disk", "gpu", "os", "warranty_expiry", "status"}
}

func assetWriteSeedOutputs() []string {
	return []string{"asset_id", "asset_no", "workflow_id", "new_status", "forced_recall", "operation_log_id"}
}

func workflowWriteSeedOutputs() []string {
	return []string{"workflow_id", "display_no", "status", "current_step", "step_id", "operation_log_id"}
}

func governedInputSchemaJSON(inputs map[string]string, required []string) string {
	properties := make(map[string]map[string]string, len(inputs))
	for key, kind := range inputs {
		properties[key] = map[string]string{"type": kind}
	}
	return governedJSON(map[string]any{"type": "object", "properties": properties, "required": required, "additionalProperties": false})
}

func governedJSON(value any) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}

// EnsureGovernedAIToolDefaults creates the reviewed-first AI catalog without activating it.
func EnsureGovernedAIToolDefaults(db *gorm.DB) error {
	if db == nil {
		return fmt.Errorf("ensure governed AI tool defaults: database is nil")
	}
	return db.Transaction(func(tx *gorm.DB) error {
		for _, item := range governedAIToolDefaults() {
			var tool ToolDefinition
			err := tx.Where("name = ?", item.key).First(&tool).Error
			if err != nil && err != gorm.ErrRecordNotFound {
				return fmt.Errorf("load governed tool %q: %w", item.key, err)
			}
			if err == gorm.ErrRecordNotFound {
				tool = ToolDefinition{
					Name:        item.key,
					Title:       item.key,
					Description: "Governed AI capability pending review",
					Endpoint:    "",
					Method:      "",
					Enabled:     false,
					AIEnabled:   false,
				}
				if err := tx.Create(&tool).Error; err != nil {
					return fmt.Errorf("create governed tool %q: %w", item.key, err)
				}
				if err := tx.Model(&ToolDefinition{}).Where("id = ?", tool.ID).Updates(map[string]any{"enabled": false, "ai_enabled": false}).Error; err != nil {
					return fmt.Errorf("secure governed tool defaults %q: %w", item.key, err)
				}
			}

			var count int64
			if err := tx.Model(&AIToolVersion{}).Where("tool_definition_id = ?", tool.ID).Count(&count).Error; err != nil {
				return fmt.Errorf("count versions for %q: %w", item.key, err)
			}
			if count != 0 {
				continue
			}
			version := AIToolVersion{
				ToolDefinitionID:     tool.ID,
				Version:              1,
				ImplementationKey:    item.key,
				OperationType:        item.operation,
				RiskLevel:            item.risk,
				RequiredPermissions:  fmt.Sprintf(`["%s"]`, item.permission),
				InputSchema:          governedInputSchemaJSON(item.inputs, item.required),
				ParameterPolicy:      governedJSON(map[string]any{"allowed": item.allowed, "required": item.required}),
				OutputPolicy:         governedJSON(map[string]any{"allow": item.outputs, "max_items": 100}),
				ConfirmationRequired: item.confirmationRequired,
				ReviewStatus:         AIToolReviewPendingReview,
				CreatedBy:            0,
			}
			if err := tx.Create(&version).Error; err != nil {
				return fmt.Errorf("create governed tool version %q: %w", item.key, err)
			}
		}
		return nil
	})
}
