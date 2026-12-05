package util

import (
	"fmt"
	"os"
	"sync"

	"ITAssetPro/config"
	"ITAssetPro/internal/model"

	"gopkg.in/yaml.v3"
)

// OpenAIEndpoint 单个 OpenAI 兼容接口配置
type OpenAIEndpoint struct {
	BaseURL string `yaml:"base_url" json:"base_url"`
	APIKey  string `yaml:"api_key" json:"api_key"`
	Model   string `yaml:"model" json:"model"`
}

// AIConfig AI服务配置结构
type AIConfig struct {
	LLM              OpenAIEndpoint `yaml:"llm" json:"llm"`
	Intent           OpenAIEndpoint `yaml:"intent" json:"intent"`
	Vector           OpenAIEndpoint `yaml:"vector" json:"vector"`
	EmbeddingType    string         `yaml:"embedding_type" json:"embedding_type"`
	TimeoutSeconds   int            `yaml:"timeout_seconds" json:"timeout_seconds"`
	EnableVector     bool           `yaml:"enable_vector" json:"enable_vector"`
	MaxContext       int            `yaml:"max_context" json:"max_context"`
	AllowAllData     bool           `yaml:"allow_all_data" json:"allow_all_data"`
	TextToSQLEnabled bool           `yaml:"text_to_sql_enabled" json:"text_to_sql_enabled"`
}

var (
	aiConfig     *AIConfig
	aiConfigOnce sync.Once
	aiConfigPath string
)

const settingAIConfig = "ai.config"

// initAIConfig 初始化AI配置路径
func initAIConfig() {
	aiConfigOnce.Do(func() {
		// 获取配置文件路径
		if configPath := os.Getenv("CONFIG_PATH"); configPath != "" {
			aiConfigPath = configPath
		} else {
			aiConfigPath = "./config/config.yaml"
		}
	})
}

// GetAIConfig 获取AI配置
func GetAIConfig() *AIConfig {
	initAIConfig()

	if aiConfig != nil {
		// 返回副本避免外部修改
		configCopy := *aiConfig
		return &configCopy
	}

	config, fromDB := loadAIConfigFromDB()
	if config == nil {
		config, _ = loadAIConfigFromFile()
	}
	if config == nil {
		config = defaultAIConfig()
	}
	applyAIConfigDefaults(config)
	aiConfig = config
	syncGlobalAIConfig(config)

	if !fromDB {
		_ = saveAIConfigToDB(config)
	}

	configCopy := *config
	return &configCopy
}

// loadAIConfigFromFile 从文件加载AI配置
func loadAIConfigFromFile() (*AIConfig, error) {
	initAIConfig()

	// #nosec G304 -- aiConfigPath is set from CONFIG_PATH env or fixed default "./config/config.yaml".
	data, err := os.ReadFile(aiConfigPath)
	if err != nil {
		return nil, fmt.Errorf("读取配置文件失败: %w", err)
	}

	var config struct {
		AI AIConfig `yaml:"ai"`
	}

	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("解析配置文件失败: %w", err)
	}

	// 设置默认值
	applyAIConfigDefaults(&config.AI)
	return &config.AI, nil
}

// UpdateAIConfig 更新AI配置
func UpdateAIConfig(newConfig AIConfig) error {
	initAIConfig()
	applyAIConfigDefaults(&newConfig)
	if err := saveAIConfigToDB(&newConfig); err != nil {
		return err
	}
	aiConfig = &newConfig
	syncGlobalAIConfig(&newConfig)
	return nil
}

// ResetAIConfig 重置AI配置为默认值
func ResetAIConfig() error {
	defaultConfig := AIConfig{
		LLM: OpenAIEndpoint{
			BaseURL: "https://api.openai.com/v1",
			Model:   "gpt-4o-mini",
		},
		Intent:         OpenAIEndpoint{},
		Vector:         OpenAIEndpoint{},
		TimeoutSeconds: 15,
		EnableVector:   true,
		EmbeddingType:  "local",
		MaxContext:     6,
		AllowAllData:   false,
	}

	return UpdateAIConfig(defaultConfig)
}

func defaultAIConfig() *AIConfig {
	return &AIConfig{
		LLM: OpenAIEndpoint{
			BaseURL: "https://api.openai.com/v1",
			Model:   "gpt-4o-mini",
		},
		Intent:         OpenAIEndpoint{},
		Vector:         OpenAIEndpoint{},
		TimeoutSeconds: 15,
		EnableVector:   true,
		EmbeddingType:  "local",
		MaxContext:     6,
		AllowAllData:   false,
	}
}

func applyAIConfigDefaults(cfg *AIConfig) {
	if cfg == nil {
		return
	}
	if cfg.TimeoutSeconds == 0 {
		cfg.TimeoutSeconds = 15
	}
	if cfg.MaxContext == 0 {
		cfg.MaxContext = 6
	}
	if cfg.EmbeddingType == "" {
		cfg.EmbeddingType = "local"
	}
}

func loadAIConfigFromDB() (*AIConfig, bool) {
	if model.DB == nil {
		return nil, false
	}
	val, err := model.GetSettingValue(settingAIConfig)
	if err != nil || val == "" {
		return nil, false
	}
	var cfg AIConfig
	if err := model.GetJSONSetting(settingAIConfig, &cfg); err != nil {
		return nil, false
	}
	return &cfg, true
}

func saveAIConfigToDB(cfg *AIConfig) error {
	if cfg == nil || model.DB == nil {
		return nil
	}
	if err := model.SetJSONSetting(settingAIConfig, cfg); err != nil {
		return fmt.Errorf("保存AI配置到数据库失败: %w", err)
	}
	return nil
}

func syncGlobalAIConfig(newConfig *AIConfig) {
	if newConfig == nil || config.AppConfig == nil {
		return
	}
	config.AppConfig.AI = config.AIConfig{
		LLM: config.OpenAIEndpoint{
			BaseURL: newConfig.LLM.BaseURL,
			APIKey:  newConfig.LLM.APIKey,
			Model:   newConfig.LLM.Model,
		},
		Intent: config.OpenAIEndpoint{
			BaseURL: newConfig.Intent.BaseURL,
			APIKey:  newConfig.Intent.APIKey,
			Model:   newConfig.Intent.Model,
		},
		Vector: config.OpenAIEndpoint{
			BaseURL: newConfig.Vector.BaseURL,
			APIKey:  newConfig.Vector.APIKey,
			Model:   newConfig.Vector.Model,
		},
		EmbeddingType:    newConfig.EmbeddingType,
		TimeoutSeconds:   newConfig.TimeoutSeconds,
		EnableVector:     newConfig.EnableVector,
		MaxContext:       newConfig.MaxContext,
		AllowAllData:     newConfig.AllowAllData,
		TextToSQLEnabled: newConfig.TextToSQLEnabled,
	}
}
