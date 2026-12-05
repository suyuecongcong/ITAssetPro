package config

import (
	"fmt"
	"os"
	"strconv"

	"gopkg.in/yaml.v3"
)

// Config 全局配置结构体
type Config struct {
	Server       ServerConfig      `yaml:"server"`
	Database     DatabaseConfig    `yaml:"database"`
	JWT          JWTConfig         `yaml:"jwt"`
	Snowflake    SnowflakeConfig   `yaml:"snowflake"`
	Upload       UploadConfig      `yaml:"upload"`
	WeChat       WeChatConfig      `yaml:"wechat"`
	AI           AIConfig          `yaml:"ai"`
	VectorSync   VectorSyncConfig  `yaml:"vector_sync"`
	ExternalAPIs ExternalAPIConfig `yaml:"external_apis"`
}

// ServerConfig 服务器配置
type ServerConfig struct {
	Port    int    `yaml:"port"`
	Mode    string `yaml:"mode"`
	BaseURL string `yaml:"base_url"`
}

// DatabaseConfig 数据库配置
type DatabaseConfig struct {
	Type       string `yaml:"type"` // sqlite 或 postgresql
	SQLiteFile string `yaml:"sqlite_file"`
	Host       string `yaml:"host"`
	Port       int    `yaml:"port"`
	Username   string `yaml:"username"`
	Password   string `yaml:"password"`
	Database   string `yaml:"database"`
	// AutoMigrate 为空或 true 时默认自动迁移；显式设置 false 可关闭
	AutoMigrate *bool `yaml:"auto_migrate"`
}

// JWTConfig JWT配置
type JWTConfig struct {
	Secret      string `yaml:"secret"`
	ExpireHours int    `yaml:"expire_hours"`
}

// SnowflakeConfig Snowflake配置
type SnowflakeConfig struct {
	MachineID int64 `yaml:"machine_id"`
}

// UploadConfig 上传配置
type UploadConfig struct {
	Path    string `yaml:"path"`
	MaxSize int64  `yaml:"max_size"`
}

// WeChatConfig 企业微信配置
type WeChatConfig struct {
	CorpID              string `yaml:"corp_id"`
	AgentID             int    `yaml:"agent_id"`
	Secret              string `yaml:"secret"`
	ContactSecret       string `yaml:"contact_secret,omitempty"`
	Token               string `yaml:"token"`
	EncodingAESKey      string `yaml:"encoding_aes_key"`
	SyncDepartmentID    int    `yaml:"sync_department_id"`
	SyncIncludeChildren bool   `yaml:"sync_include_children"`
	SyncIntervalMinutes int    `yaml:"sync_interval_minutes"`
	DefaultRole         string `yaml:"default_role"`
	DefaultStatus       string `yaml:"default_status"`
}

// VectorSyncConfig 向量同步调度配置
type VectorSyncConfig struct {
	Enabled               bool   `yaml:"enabled"`
	Mode                  string `yaml:"mode"` // "interval" or "daily"
	IntervalMinutes       int    `yaml:"interval_minutes"`
	DailyTime             string `yaml:"daily_time"` // "HH:MM"
	SyncAssets            bool   `yaml:"sync_assets"`
	SyncFlows             bool   `yaml:"sync_flows"`
	SyncRepairs           bool   `yaml:"sync_repairs"`
	SyncKnowledge         bool   `yaml:"sync_knowledge"`
	SyncLogs              bool   `yaml:"sync_logs"`
	SyncOperationLogs     bool   `yaml:"sync_operation_logs"`
	SyncMessageQueue      bool   `yaml:"sync_message_queue"`
	SyncInventory         bool   `yaml:"sync_inventory"`
	SyncToolDefs          bool   `yaml:"sync_tool_definitions"`
	SyncAppSettings       bool   `yaml:"sync_app_settings"`
	SyncSuppliers         bool   `yaml:"sync_suppliers"`
	SyncDepartments       bool   `yaml:"sync_departments"`
	SyncUsers             bool   `yaml:"sync_users"`
	SyncAssetCategories   bool   `yaml:"sync_asset_categories"`
	SyncWorkflows         bool   `yaml:"sync_workflows"`
	SyncWorkflowSteps     bool   `yaml:"sync_workflow_steps"`
	SyncWorkflowTemplates bool   `yaml:"sync_workflow_templates"`
	SyncAssetSnapshots    bool   `yaml:"sync_asset_snapshots"`
	SyncReceiveEvents     bool   `yaml:"sync_receive_events"`
	SyncReceiveBatches    bool   `yaml:"sync_receive_batches"`
	SyncWecomSyncLogs     bool   `yaml:"sync_wecom_sync_logs"`
	SyncWxUsers           bool   `yaml:"sync_wx_users"`
	SyncWxMessages        bool   `yaml:"sync_wx_messages"`
	SyncTodoSettings      bool   `yaml:"sync_todo_settings"`
	SyncSessionTokens     bool   `yaml:"sync_session_tokens"`
	SyncDeptManagers      bool   `yaml:"sync_department_managers"`
	SyncDeptITEngineers   bool   `yaml:"sync_department_it_engineers"`
	SyncInventoryTasks    bool   `yaml:"sync_inventory_tasks"`
	SyncVectorDocuments   bool   `yaml:"sync_vector_documents"`
}

// OpenAIEndpoint 单个 OpenAI 兼容接口配置
type OpenAIEndpoint struct {
	BaseURL string `yaml:"base_url" json:"base_url"`
	APIKey  string `yaml:"api_key" json:"api_key"`
	Model   string `yaml:"model" json:"model"`
}

// ExternalAPIConfig 外部 API 集成配置
type ExternalAPIConfig struct {
	Enabled       bool   `yaml:"enabled" json:"enabled"`
	DeviceURL     string `yaml:"device_url" json:"device_url"`
	TimeoutSec    int    `yaml:"timeout_sec" json:"timeout_sec"`
	ScriptType    string `yaml:"script_type" json:"script_type"`       // python / powershell / bash
	ScriptContent string `yaml:"script_content" json:"script_content"` // 脚本内容
}

// AIConfig OpenAI-Compatible 配置（三个独立接口 + 共享参数）
type AIConfig struct {
	LLM              OpenAIEndpoint `yaml:"llm" json:"llm"`
	Intent           OpenAIEndpoint `yaml:"intent" json:"intent"`
	Vector           OpenAIEndpoint `yaml:"vector" json:"vector"`
	EmbeddingType    string         `yaml:"embedding_type" json:"embedding_type"`
	TimeoutSeconds   int            `yaml:"timeout_seconds" json:"timeout_seconds"`
	EnableVector     bool           `yaml:"enable_vector" json:"enable_vector"`
	MaxContext       int            `yaml:"max_context" json:"max_context"`
	MaxPromptChars   int            `yaml:"max_prompt_chars" json:"max_prompt_chars"`
	MaxPromptTokens  int            `yaml:"max_prompt_tokens" json:"max_prompt_tokens"`
	AllowAllData     bool           `yaml:"allow_all_data" json:"allow_all_data"`
	TextToSQLEnabled bool           `yaml:"text_to_sql_enabled" json:"text_to_sql_enabled"`
}

// AppConfig 全局配置实例
var (
	AppConfig  *Config
	configPath string
)

// LoadConfig 加载配置文件
func LoadConfig(path string) error {
	// #nosec G304 -- path is operator-supplied config file path, not user input.
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	config := &Config{}
	if err := yaml.Unmarshal(data, config); err != nil {
		return err
	}

	if err := applyEnvironmentOverrides(config); err != nil {
		return err
	}

	AppConfig = config
	configPath = path

	// 基本校验
	if config.JWT.Secret == "" {
		return fmt.Errorf("jwt.secret 不能为空，请在 config.yaml 中设置或通过 JWT_SECRET 环境变量指定")
	}
	if config.Server.Port <= 0 || config.Server.Port > 65535 {
		return fmt.Errorf("server.port 无效: %d", config.Server.Port)
	}

	return nil
}

// SaveConfig 保存配置到文件
func SaveConfig() error {
	if AppConfig == nil || configPath == "" {
		return fmt.Errorf("配置未加载")
	}
	data, err := yaml.Marshal(configForPersistence(AppConfig))
	if err != nil {
		return fmt.Errorf("序列化配置失败: %w", err)
	}
	return os.WriteFile(configPath, data, 0o644)
}

// GetConfigPath 获取配置文件路径
func GetConfigPath() string {
	return configPath
}

// GetConfig 获取配置
func GetConfig() *Config {
	return AppConfig
}

func applyEnvironmentOverrides(config *Config) error {
	if value := os.Getenv("SERVER_BASE_URL"); value != "" {
		config.Server.BaseURL = value
	}
	if value := os.Getenv("DB_HOST"); value != "" {
		config.Database.Host = value
	}
	port, err := environmentInt("DB_PORT", config.Database.Port)
	if err != nil {
		return err
	}
	config.Database.Port = port
	if value := os.Getenv("DB_USERNAME"); value != "" {
		config.Database.Username = value
	}
	if value := os.Getenv("DB_PASSWORD"); value != "" {
		config.Database.Password = value
	}
	if value := os.Getenv("DB_DATABASE"); value != "" {
		config.Database.Database = value
	}
	if value := os.Getenv("JWT_SECRET"); value != "" {
		config.JWT.Secret = value
	}
	if value := os.Getenv("WECOM_CORP_ID"); value != "" {
		config.WeChat.CorpID = value
	}
	agentID, err := environmentInt("WECOM_AGENT_ID", config.WeChat.AgentID)
	if err != nil {
		return err
	}
	config.WeChat.AgentID = agentID
	if value := os.Getenv("WECOM_SECRET"); value != "" {
		config.WeChat.Secret = value
	}
	if value := os.Getenv("WECOM_CONTACT_SECRET"); value != "" {
		config.WeChat.ContactSecret = value
	}
	if value := os.Getenv("WECOM_TOKEN"); value != "" {
		config.WeChat.Token = value
	}
	if value := os.Getenv("WECOM_ENCODING_AES_KEY"); value != "" {
		config.WeChat.EncodingAESKey = value
	}
	if value := os.Getenv("AI_LLM_API_KEY"); value != "" {
		config.AI.LLM.APIKey = value
	}
	if value := os.Getenv("AI_INTENT_API_KEY"); value != "" {
		config.AI.Intent.APIKey = value
	}
	if value := os.Getenv("AI_VECTOR_API_KEY"); value != "" {
		config.AI.Vector.APIKey = value
	}

	return nil
}

func environmentInt(name string, current int) (int, error) {
	value := os.Getenv(name)
	if value == "" {
		return current, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return current, fmt.Errorf("invalid %s value %q: %w", name, value, err)
	}
	return parsed, nil
}

func configForPersistence(config *Config) *Config {
	persisted := *config

	if os.Getenv("DB_PASSWORD") != "" {
		persisted.Database.Password = ""
	}
	if os.Getenv("JWT_SECRET") != "" {
		persisted.JWT.Secret = ""
	}
	if os.Getenv("WECOM_CORP_ID") != "" {
		persisted.WeChat.CorpID = ""
	}
	if os.Getenv("WECOM_AGENT_ID") != "" {
		persisted.WeChat.AgentID = 0
	}
	if os.Getenv("WECOM_SECRET") != "" {
		persisted.WeChat.Secret = ""
	}
	if os.Getenv("WECOM_CONTACT_SECRET") != "" {
		persisted.WeChat.ContactSecret = ""
	}
	if os.Getenv("WECOM_TOKEN") != "" {
		persisted.WeChat.Token = ""
	}
	if os.Getenv("WECOM_ENCODING_AES_KEY") != "" {
		persisted.WeChat.EncodingAESKey = ""
	}
	if os.Getenv("AI_LLM_API_KEY") != "" {
		persisted.AI.LLM.APIKey = ""
	}
	if os.Getenv("AI_INTENT_API_KEY") != "" {
		persisted.AI.Intent.APIKey = ""
	}
	if os.Getenv("AI_VECTOR_API_KEY") != "" {
		persisted.AI.Vector.APIKey = ""
	}

	return &persisted
}
