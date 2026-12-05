package config

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeConfigFixture(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func clearConfigEnvironment(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		"SERVER_BASE_URL", "DB_HOST", "DB_PORT", "DB_USERNAME", "DB_PASSWORD", "DB_DATABASE",
		"JWT_SECRET", "WECOM_CORP_ID", "WECOM_AGENT_ID", "WECOM_SECRET", "WECOM_CONTACT_SECRET", "WECOM_TOKEN",
		"WECOM_ENCODING_AES_KEY", "AI_LLM_API_KEY", "AI_INTENT_API_KEY", "AI_VECTOR_API_KEY",
	} {
		t.Setenv(name, "")
	}
}

func TestLoadConfigAppliesSensitiveEnvironmentOverrides(t *testing.T) {
	clearConfigEnvironment(t)
	t.Setenv("JWT_SECRET", "runtime-jwt")
	t.Setenv("WECOM_CORP_ID", "runtime-corp")
	t.Setenv("WECOM_AGENT_ID", "42")
	t.Setenv("WECOM_SECRET", "runtime-secret")
	t.Setenv("WECOM_CONTACT_SECRET", "runtime-contact-secret")
	t.Setenv("WECOM_TOKEN", "runtime-token")
	t.Setenv("WECOM_ENCODING_AES_KEY", "runtime-aes")
	t.Setenv("DB_PASSWORD", "runtime-db-password")
	t.Setenv("AI_LLM_API_KEY", "runtime-llm")
	t.Setenv("AI_INTENT_API_KEY", "runtime-intent")
	t.Setenv("AI_VECTOR_API_KEY", "runtime-vector")
	path := writeConfigFixture(t, "jwt:\n  secret: file-secret\nserver:\n  port: 8888\n")
	if err := LoadConfig(path); err != nil {
		t.Fatal(err)
	}
	cfg := GetConfig()
	if cfg.JWT.Secret != "runtime-jwt" || cfg.WeChat.CorpID != "runtime-corp" ||
		cfg.WeChat.AgentID != 42 || cfg.WeChat.Secret != "runtime-secret" || cfg.WeChat.ContactSecret != "runtime-contact-secret" ||
		cfg.WeChat.Token != "runtime-token" || cfg.WeChat.EncodingAESKey != "runtime-aes" ||
		cfg.Database.Password != "runtime-db-password" ||
		cfg.AI.LLM.APIKey != "runtime-llm" || cfg.AI.Intent.APIKey != "runtime-intent" ||
		cfg.AI.Vector.APIKey != "runtime-vector" {
		t.Fatalf("environment overrides not applied: %#v", cfg)
	}
}

func TestLoadConfigRejectsInvalidIntegerEnvironmentOverride(t *testing.T) {
	clearConfigEnvironment(t)
	t.Setenv("JWT_SECRET", "runtime-jwt")
	t.Setenv("WECOM_AGENT_ID", "not-a-number")
	path := writeConfigFixture(t, "server:\n  port: 8888\n")
	if err := LoadConfig(path); err == nil ||
		!strings.Contains(err.Error(), "WECOM_AGENT_ID") ||
		!strings.Contains(err.Error(), "not-a-number") {
		t.Fatalf("expected WECOM_AGENT_ID error, got %v", err)
	}
}

func TestSaveConfigDoesNotPersistEnvironmentSecrets(t *testing.T) {
	clearConfigEnvironment(t)
	t.Setenv("JWT_SECRET", "runtime-jwt")
	t.Setenv("WECOM_SECRET", "runtime-wecom")
	t.Setenv("WECOM_CONTACT_SECRET", "runtime-contact")
	path := writeConfigFixture(t, "server:\n  port: 8888\n")
	if err := LoadConfig(path); err != nil {
		t.Fatal(err)
	}
	if err := SaveConfig(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte("runtime-jwt")) || bytes.Contains(data, []byte("runtime-wecom")) || bytes.Contains(data, []byte("runtime-contact")) {
		t.Fatalf("runtime secret persisted: %s", data)
	}
}
