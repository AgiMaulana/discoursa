package insights

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/zalando/go-keyring"
)

const (
	keyringService = "ig-comments-scraper-ai"

	ProviderOllama    = "ollama"
	ProviderGemini    = "gemini"
	ProviderOpenAI    = "openai"
	ProviderAnthropic = "anthropic"
)

// PublicConfig is safe to send to the frontend (never contains plaintext API keys).
type PublicConfig struct {
	Provider            string `json:"provider"`
	Model               string `json:"model"`
	BaseURL             string `json:"base_url"`
	ACPAgentID          string `json:"acp_agent_id,omitempty"`
	ACPCommand          string `json:"acp_command,omitempty"`
	HasKey              bool   `json:"has_key"`
	AnonymizeBeforeSend bool   `json:"anonymize_before_send"`
	MaxSubstantive      int    `json:"max_substantive"`
}

// SaveConfigRequest updates AI provider settings and optionally stores/clears an API key.
type SaveConfigRequest struct {
	Provider            string `json:"provider"`
	Model               string `json:"model"`
	BaseURL             string `json:"base_url"`
	ACPAgentID          string `json:"acp_agent_id"`
	ACPCommand          string `json:"acp_command"`
	APIKey              string `json:"api_key"`
	ClearAPIKey         bool   `json:"clear_api_key"`
	AnonymizeBeforeSend bool   `json:"anonymize_before_send"`
	MaxSubstantive      int    `json:"max_substantive"`
}

type storedConfig struct {
	Provider            string `json:"provider"`
	Model               string `json:"model"`
	BaseURL             string `json:"base_url"`
	ACPAgentID          string `json:"acp_agent_id,omitempty"`
	ACPCommand          string `json:"acp_command,omitempty"`
	AnonymizeBeforeSend bool   `json:"anonymize_before_send"`
	MaxSubstantive      int    `json:"max_substantive"`
}

// ConfigStore manages local AI provider settings and OS-keyring-backed API keys.
type ConfigStore struct {
	baseDir     string
	useKeyring  bool
	secretCache map[string]string // used only when keyring disabled in tests
}

func DefaultConfigDir() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return ".ig-scraper"
	}
	return filepath.Join(dir, "ig-scraper")
}

func NewConfigStore(baseDir string) *ConfigStore {
	if strings.TrimSpace(baseDir) == "" {
		baseDir = DefaultConfigDir()
	}
	return &ConfigStore{
		baseDir:    baseDir,
		useKeyring: true,
	}
}

// NewFileOnlyConfigStore disables OS keyring access (ideal for unit tests and headless environments).
func NewFileOnlyConfigStore(baseDir string) *ConfigStore {
	return &ConfigStore{
		baseDir:    baseDir,
		useKeyring: false,
	}
}

func DefaultModelForProvider(provider string) string {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case ProviderACP:
		return "Installed Agent (ACP)"
	case ProviderGemini:
		return "gemini-2.5-flash"
	case ProviderOpenAI:
		return "gpt-4o-mini"
	case ProviderAnthropic:
		return "claude-3-5-haiku-latest"
	default:
		return "qwen2.5:7b"
	}
}

func DefaultBaseURLForProvider(provider string) string {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case ProviderACP:
		return ""
	case ProviderOllama:
		return "http://localhost:11434"
	case ProviderGemini:
		return "https://generativelanguage.googleapis.com"
	case ProviderOpenAI:
		return "https://api.openai.com/v1"
	case ProviderAnthropic:
		return "https://api.anthropic.com"
	default:
		return "http://localhost:11434"
	}
}

func (c *ConfigStore) configPath() string { return filepath.Join(c.baseDir, "ai_config.json") }
func (c *ConfigStore) secretPath() string { return filepath.Join(c.baseDir, "ai_secrets.json") }

func (c *ConfigStore) getSecret(provider string) string {
	p := strings.ToLower(strings.TrimSpace(provider))
	if p == "" || p == ProviderOllama {
		return ""
	}
	if c.useKeyring {
		if val, err := keyring.Get(keyringService, p); err == nil && val != "" {
			return val
		}
	}
	raw, err := os.ReadFile(c.secretPath())
	if err != nil {
		return ""
	}
	m := map[string]string{}
	if json.Unmarshal(raw, &m) == nil {
		return m[p]
	}
	return ""
}

func (c *ConfigStore) setSecret(provider, key string) error {
	p := strings.ToLower(strings.TrimSpace(provider))
	if p == "" || p == ProviderOllama {
		return nil
	}
	if c.useKeyring {
		if err := keyring.Set(keyringService, p, key); err == nil {
			return nil
		}
	}
	return c.writeSecretFile(p, key)
}

func (c *ConfigStore) deleteSecret(provider string) error {
	p := strings.ToLower(strings.TrimSpace(provider))
	if p == "" || p == ProviderOllama {
		return nil
	}
	if c.useKeyring {
		_ = keyring.Delete(keyringService, p)
	}
	return c.writeSecretFile(p, "")
}

func (c *ConfigStore) writeSecretFile(provider, key string) error {
	if err := os.MkdirAll(c.baseDir, 0o700); err != nil {
		return err
	}
	m := map[string]string{}
	if raw, err := os.ReadFile(c.secretPath()); err == nil {
		_ = json.Unmarshal(raw, &m)
	}
	if key == "" {
		delete(m, provider)
	} else {
		m[provider] = key
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(c.secretPath(), append(data, '\n'), 0o600)
}

// GetPublicConfig loads the saved configuration without exposing any API key.
func (c *ConfigStore) GetPublicConfig() PublicConfig {
	cfg := storedConfig{
		Provider:            ProviderOllama,
		Model:               DefaultModelForProvider(ProviderOllama),
		BaseURL:             DefaultBaseURLForProvider(ProviderOllama),
		AnonymizeBeforeSend: true,
		MaxSubstantive:      300,
	}
	if raw, err := os.ReadFile(c.configPath()); err == nil {
		_ = json.Unmarshal(raw, &cfg)
	}
	if cfg.Provider == "" {
		cfg.Provider = ProviderOllama
	}
	if cfg.Model == "" {
		cfg.Model = DefaultModelForProvider(cfg.Provider)
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = DefaultBaseURLForProvider(cfg.Provider)
	}

	hasKey := cfg.Provider == ProviderOllama || cfg.Provider == ProviderACP || c.getSecret(cfg.Provider) != ""
	return PublicConfig{
		Provider:            cfg.Provider,
		Model:               cfg.Model,
		BaseURL:             cfg.BaseURL,
		ACPAgentID:          cfg.ACPAgentID,
		ACPCommand:          cfg.ACPCommand,
		HasKey:              hasKey,
		AnonymizeBeforeSend: cfg.AnonymizeBeforeSend,
		MaxSubstantive:      cfg.MaxSubstantive,
	}
}

// ResolveAPIKey returns the stored API key for provider (or env var fallback).
func (c *ConfigStore) ResolveAPIKey(provider, override string) string {
	if strings.TrimSpace(override) != "" {
		return strings.TrimSpace(override)
	}
	if saved := c.getSecret(provider); saved != "" {
		return saved
	}
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case ProviderGemini:
		if v := os.Getenv("GEMINI_API_KEY"); v != "" {
			return v
		}
		return os.Getenv("GOOGLE_API_KEY")
	case ProviderOpenAI:
		return os.Getenv("OPENAI_API_KEY")
	case ProviderAnthropic:
		return os.Getenv("ANTHROPIC_API_KEY")
	default:
		return ""
	}
}

// SaveConfig persists non-secret settings and stores/clears the provider key.
func (c *ConfigStore) SaveConfig(req SaveConfigRequest) (PublicConfig, error) {
	provider := strings.ToLower(strings.TrimSpace(req.Provider))
	switch provider {
	case ProviderACP, ProviderOllama, ProviderGemini, ProviderOpenAI, ProviderAnthropic:
	default:
		return PublicConfig{}, errors.New("unsupported AI provider (expected acp, ollama, gemini, openai, or anthropic)")
	}

	model := strings.TrimSpace(req.Model)
	if model == "" {
		model = DefaultModelForProvider(provider)
	}
	baseURL := strings.TrimRight(strings.TrimSpace(req.BaseURL), "/")
	if baseURL == "" {
		baseURL = DefaultBaseURLForProvider(provider)
	}
	maxSub := req.MaxSubstantive
	if maxSub < 0 {
		maxSub = 0
	}

	if err := os.MkdirAll(c.baseDir, 0o700); err != nil {
		return PublicConfig{}, err
	}
	data, err := json.MarshalIndent(storedConfig{
		Provider:            provider,
		Model:               model,
		BaseURL:             baseURL,
		ACPAgentID:          strings.TrimSpace(req.ACPAgentID),
		ACPCommand:          strings.TrimSpace(req.ACPCommand),
		AnonymizeBeforeSend: req.AnonymizeBeforeSend,
		MaxSubstantive:      maxSub,
	}, "", "  ")
	if err != nil {
		return PublicConfig{}, err
	}
	if err := os.WriteFile(c.configPath(), append(data, '\n'), 0o600); err != nil {
		return PublicConfig{}, err
	}

	if req.ClearAPIKey {
		if err := c.deleteSecret(provider); err != nil {
			return PublicConfig{}, err
		}
	} else if strings.TrimSpace(req.APIKey) != "" {
		if err := c.setSecret(provider, strings.TrimSpace(req.APIKey)); err != nil {
			return PublicConfig{}, err
		}
	}

	return c.GetPublicConfig(), nil
}
