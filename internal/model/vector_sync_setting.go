package model

import (
	"strings"
	"sync"

	"ITAssetPro/config"
)

// VectorSyncSettings stores the scheduled vector sync configuration.
type VectorSyncSettings struct {
	Enabled               bool   `json:"enabled" yaml:"enabled"`
	Mode                  string `json:"mode" yaml:"mode"` // "interval" or "daily"
	IntervalMinutes       int    `json:"interval_minutes" yaml:"interval_minutes"`
	DailyTime             string `json:"daily_time" yaml:"daily_time"` // "HH:MM"
	SyncAssets            bool   `json:"sync_assets" yaml:"sync_assets"`
	SyncFlows             bool   `json:"sync_flows" yaml:"sync_flows"`
	SyncRepairs           bool   `json:"sync_repairs" yaml:"sync_repairs"`
	SyncKnowledge         bool   `json:"sync_knowledge" yaml:"sync_knowledge"`
	SyncLogs              bool   `json:"sync_logs" yaml:"sync_logs"`
	SyncOperationLogs     bool   `json:"sync_operation_logs" yaml:"sync_operation_logs"`
	SyncMessageQueue      bool   `json:"sync_message_queue" yaml:"sync_message_queue"`
	SyncInventory         bool   `json:"sync_inventory" yaml:"sync_inventory"`
	SyncToolDefs          bool   `json:"sync_tool_definitions" yaml:"sync_tool_definitions"`
	SyncAppSettings       bool   `json:"sync_app_settings" yaml:"sync_app_settings"`
	SyncSuppliers         bool   `json:"sync_suppliers" yaml:"sync_suppliers"`
	SyncDepartments       bool   `json:"sync_departments" yaml:"sync_departments"`
	SyncUsers             bool   `json:"sync_users" yaml:"sync_users"`
	SyncAssetCategories   bool   `json:"sync_asset_categories" yaml:"sync_asset_categories"`
	SyncWorkflows         bool   `json:"sync_workflows" yaml:"sync_workflows"`
	SyncWorkflowSteps     bool   `json:"sync_workflow_steps" yaml:"sync_workflow_steps"`
	SyncWorkflowTemplates bool   `json:"sync_workflow_templates" yaml:"sync_workflow_templates"`
	SyncAssetSnapshots    bool   `json:"sync_asset_snapshots" yaml:"sync_asset_snapshots"`
	SyncReceiveEvents     bool   `json:"sync_receive_events" yaml:"sync_receive_events"`
	SyncReceiveBatches    bool   `json:"sync_receive_batches" yaml:"sync_receive_batches"`
	SyncWecomSyncLogs     bool   `json:"sync_wecom_sync_logs" yaml:"sync_wecom_sync_logs"`
	SyncWxUsers           bool   `json:"sync_wx_users" yaml:"sync_wx_users"`
	SyncWxMessages        bool   `json:"sync_wx_messages" yaml:"sync_wx_messages"`
	SyncTodoSettings      bool   `json:"sync_todo_settings" yaml:"sync_todo_settings"`
	SyncSessionTokens     bool   `json:"sync_session_tokens" yaml:"sync_session_tokens"`
	SyncDeptManagers      bool   `json:"sync_department_managers" yaml:"sync_department_managers"`
	SyncDeptITEngineers   bool   `json:"sync_department_it_engineers" yaml:"sync_department_it_engineers"`
	SyncInventoryTasks    bool   `json:"sync_inventory_tasks" yaml:"sync_inventory_tasks"`
	SyncVectorDocuments   bool   `json:"sync_vector_documents" yaml:"sync_vector_documents"`
}

var vectorSyncSettingsMu sync.Mutex

const settingVectorSync = "vector.sync"

// LoadVectorSyncSettings loads vector sync settings from config.yaml.
func LoadVectorSyncSettings() (*VectorSyncSettings, error) {
	vectorSyncSettingsMu.Lock()
	defer vectorSyncSettingsMu.Unlock()

	if DB != nil {
		val, err := GetSettingValue(settingVectorSync)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(val) != "" {
			var s VectorSyncSettings
			if err := GetJSONSetting(settingVectorSync, &s); err == nil {
				s.Normalize()
				return &s, nil
			}
		}
	}

	cfg := config.GetConfig()
	if cfg == nil {
		return defaultVectorSyncSettings(), nil
	}
	vc := cfg.VectorSync
	s := &VectorSyncSettings{
		Enabled:               vc.Enabled,
		Mode:                  vc.Mode,
		IntervalMinutes:       vc.IntervalMinutes,
		DailyTime:             vc.DailyTime,
		SyncAssets:            vc.SyncAssets,
		SyncFlows:             vc.SyncFlows,
		SyncRepairs:           vc.SyncRepairs,
		SyncKnowledge:         vc.SyncKnowledge,
		SyncLogs:              vc.SyncLogs,
		SyncOperationLogs:     vc.SyncOperationLogs,
		SyncMessageQueue:      vc.SyncMessageQueue,
		SyncInventory:         vc.SyncInventory,
		SyncToolDefs:          vc.SyncToolDefs,
		SyncAppSettings:       vc.SyncAppSettings,
		SyncSuppliers:         vc.SyncSuppliers,
		SyncDepartments:       vc.SyncDepartments,
		SyncUsers:             vc.SyncUsers,
		SyncAssetCategories:   vc.SyncAssetCategories,
		SyncWorkflows:         vc.SyncWorkflows,
		SyncWorkflowSteps:     vc.SyncWorkflowSteps,
		SyncWorkflowTemplates: vc.SyncWorkflowTemplates,
		SyncAssetSnapshots:    vc.SyncAssetSnapshots,
		SyncReceiveEvents:     vc.SyncReceiveEvents,
		SyncReceiveBatches:    vc.SyncReceiveBatches,
		SyncWecomSyncLogs:     vc.SyncWecomSyncLogs,
		SyncWxUsers:           vc.SyncWxUsers,
		SyncWxMessages:        vc.SyncWxMessages,
		SyncTodoSettings:      vc.SyncTodoSettings,
		SyncSessionTokens:     vc.SyncSessionTokens,
		SyncDeptManagers:      vc.SyncDeptManagers,
		SyncDeptITEngineers:   vc.SyncDeptITEngineers,
		SyncInventoryTasks:    vc.SyncInventoryTasks,
		SyncVectorDocuments:   vc.SyncVectorDocuments,
	}
	s.Normalize()
	if DB != nil {
		_ = SetJSONSetting(settingVectorSync, s)
	}
	return s, nil
}

// SaveVectorSyncSettings saves vector sync settings to config.yaml.
func SaveVectorSyncSettings(settings *VectorSyncSettings) error {
	vectorSyncSettingsMu.Lock()
	defer vectorSyncSettingsMu.Unlock()

	if settings == nil {
		return nil
	}
	settings.Normalize()
	if DB != nil {
		if err := SetJSONSetting(settingVectorSync, settings); err != nil {
			return err
		}
	}

	cfg := config.GetConfig()
	if cfg == nil {
		return nil
	}
	cfg.VectorSync = config.VectorSyncConfig{
		Enabled:               settings.Enabled,
		Mode:                  settings.Mode,
		IntervalMinutes:       settings.IntervalMinutes,
		DailyTime:             settings.DailyTime,
		SyncAssets:            settings.SyncAssets,
		SyncFlows:             settings.SyncFlows,
		SyncRepairs:           settings.SyncRepairs,
		SyncKnowledge:         settings.SyncKnowledge,
		SyncLogs:              settings.SyncLogs,
		SyncOperationLogs:     settings.SyncOperationLogs,
		SyncMessageQueue:      settings.SyncMessageQueue,
		SyncInventory:         settings.SyncInventory,
		SyncToolDefs:          settings.SyncToolDefs,
		SyncAppSettings:       settings.SyncAppSettings,
		SyncSuppliers:         settings.SyncSuppliers,
		SyncDepartments:       settings.SyncDepartments,
		SyncUsers:             settings.SyncUsers,
		SyncAssetCategories:   settings.SyncAssetCategories,
		SyncWorkflows:         settings.SyncWorkflows,
		SyncWorkflowSteps:     settings.SyncWorkflowSteps,
		SyncWorkflowTemplates: settings.SyncWorkflowTemplates,
		SyncAssetSnapshots:    settings.SyncAssetSnapshots,
		SyncReceiveEvents:     settings.SyncReceiveEvents,
		SyncReceiveBatches:    settings.SyncReceiveBatches,
		SyncWecomSyncLogs:     settings.SyncWecomSyncLogs,
		SyncWxUsers:           settings.SyncWxUsers,
		SyncWxMessages:        settings.SyncWxMessages,
		SyncTodoSettings:      settings.SyncTodoSettings,
		SyncSessionTokens:     settings.SyncSessionTokens,
		SyncDeptManagers:      settings.SyncDeptManagers,
		SyncDeptITEngineers:   settings.SyncDeptITEngineers,
		SyncInventoryTasks:    settings.SyncInventoryTasks,
		SyncVectorDocuments:   settings.SyncVectorDocuments,
	}
	return nil
}

func defaultVectorSyncSettings() *VectorSyncSettings {
	return &VectorSyncSettings{
		Enabled:               false,
		Mode:                  "interval",
		IntervalMinutes:       30,
		DailyTime:             "02:00",
		SyncAssets:            true,
		SyncFlows:             true,
		SyncRepairs:           true,
		SyncKnowledge:         true,
		SyncLogs:              true,
		SyncOperationLogs:     true,
		SyncMessageQueue:      true,
		SyncInventory:         true,
		SyncToolDefs:          true,
		SyncAppSettings:       true,
		SyncSuppliers:         true,
		SyncDepartments:       true,
		SyncUsers:             true,
		SyncAssetCategories:   true,
		SyncWorkflows:         true,
		SyncWorkflowSteps:     true,
		SyncWorkflowTemplates: true,
		SyncAssetSnapshots:    true,
		SyncReceiveEvents:     true,
		SyncReceiveBatches:    true,
		SyncWecomSyncLogs:     true,
		SyncWxUsers:           true,
		SyncWxMessages:        true,
		SyncTodoSettings:      true,
		SyncSessionTokens:     true,
		SyncDeptManagers:      true,
		SyncDeptITEngineers:   true,
		SyncInventoryTasks:    true,
		SyncVectorDocuments:   true,
	}
}

// Normalize fills in defaults for empty fields.
func (s *VectorSyncSettings) Normalize() {
	if s.Mode == "" {
		s.Mode = "interval"
	}
	if s.IntervalMinutes <= 0 {
		s.IntervalMinutes = 30
	}
	if s.DailyTime == "" {
		s.DailyTime = "02:00"
	}
}
