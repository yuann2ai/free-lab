package config

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// ProviderConfig holds settings for a single CLI or API provider.
type ProviderConfig struct {
	Enabled   bool   `yaml:"enabled"`
	APIKey    string `yaml:"api_key,omitempty"`
	AccountID string `yaml:"account_id,omitempty"`
	Model     string `yaml:"model,omitempty"`
}

// Config represents the ~/.config/freeapi/config.yaml structure.
type Config struct {
	DefaultSystemPrompt string                    `yaml:"default_system_prompt"`
	MaxContextMessages  int                       `yaml:"max_context_messages"`
	TimeoutSeconds      int                       `yaml:"timeout_seconds"`
	LogLevel            string                    `yaml:"log_level"`
	LogPath             string                    `yaml:"log_path"`
	Priority            []string                  `yaml:"priority"`
	Providers           map[string]ProviderConfig `yaml:"providers"`
}

// DefaultConfig returns a Config populated with sensible defaults.
func DefaultConfig() *Config {
	return &Config{
		DefaultSystemPrompt: "",
		MaxContextMessages:  50,
		TimeoutSeconds:      120,
		LogLevel:            "info",
		LogPath:             "~/.local/share/freeapi/logs/freeapi.log",
		Priority: []string{
			"gemini-cli",
			"claude-cli",
			"codex-cli",
			"copilot-cli",
			"opencode-cli",
			"gemini",
			"groq",
			"cerebras",
			"mistral",
			"openrouter",
			"cohere",
			"github",
			"cloudflare",
		},
		Providers: map[string]ProviderConfig{
			"gemini-cli":   {Enabled: true},
			"claude-cli":   {Enabled: true},
			"codex-cli":    {Enabled: true},
			"copilot-cli":  {Enabled: true},
			"opencode-cli": {Enabled: true},
			"gemini":       {Enabled: true, Model: "gemini-2.5-flash"},
			"groq":         {Enabled: true, Model: "llama-3.3-70b-versatile"},
			"cerebras":     {Enabled: true, Model: "llama-3.3-70b"},
			"mistral":      {Enabled: true, Model: "mistral-small-latest"},
			"openrouter":   {Enabled: true, Model: "deepseek/deepseek-r1:free"},
			"cohere":       {Enabled: true, Model: "command-r-plus"},
			"github":       {Enabled: true, Model: "gpt-4o"},
			"cloudflare":   {Enabled: true, Model: "@cf/meta/llama-3.3-70b-instruct-fp8-fast"},
		},
	}
}

// ExpandPath expands leading ~/ to the current user's home directory.
func ExpandPath(p string) string {
	if p == "" {
		return ""
	}
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return p
		}
		if p == "~" {
			return home
		}
		return filepath.Join(home, p[2:])
	}
	return p
}

// DefaultConfigPath returns ~/.config/freeapi/config.yaml.
func DefaultConfigPath() string {
	return ExpandPath("~/.config/freeapi/config.yaml")
}

// DefaultDBPath returns ~/.local/share/freeapi/conversations.db.
func DefaultDBPath() string {
	return ExpandPath("~/.local/share/freeapi/conversations.db")
}

// Load reads config from path (or DefaultConfigPath if empty), applies defaults and ENV overrides.
func Load(path string) (*Config, error) {
	if path == "" {
		path = DefaultConfigPath()
	}
	cfg := DefaultConfig()

	data, err := os.ReadFile(path)
	if err == nil {
		if err := yaml.Unmarshal(data, cfg); err != nil {
			return nil, err
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}

	if cfg.MaxContextMessages <= 0 {
		cfg.MaxContextMessages = 50
	}
	if cfg.TimeoutSeconds <= 0 {
		cfg.TimeoutSeconds = 120
	}
	if cfg.Providers == nil {
		cfg.Providers = DefaultConfig().Providers
	}

	applyKeysConf(cfg)
	applyEnvOverrides(cfg)
	return cfg, nil
}

// Save writes cfg to path in YAML format, creating parent directories if needed.
func Save(path string, cfg *Config) error {
	if path == "" {
		path = DefaultConfigPath()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

func applyKeysConf(cfg *Config) {
	candidates := []string{
		os.Getenv("FREE_LAB_KEYS_CONF"),
		"keys.conf",
		filepath.Join("..", "keys.conf"),
		ExpandPath("~/.config/free-lab/keys.conf"),
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(exeDir, "keys.conf"),
			filepath.Join(exeDir, "..", "keys.conf"),
		)
	}

	kv := make(map[string]string)
	for _, p := range candidates {
		if strings.TrimSpace(p) == "" {
			continue
		}
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			k, v, ok := strings.Cut(line, "=")
			if !ok {
				continue
			}
			k = strings.TrimSpace(k)
			v = strings.Trim(strings.TrimSpace(v), `"'`)
			if k != "" && v != "" {
				kv[k] = v
			}
		}
		f.Close()
		break
	}
	applyKeyMap(cfg, kv)
}

func applyKeyMap(cfg *Config, kv map[string]string) {
	keyMap := map[string]string{
		"gemini":     "GEMINI_API_KEY",
		"groq":       "GROQ_API_KEY",
		"cerebras":   "CEREBRAS_API_KEY",
		"mistral":    "MISTRAL_API_KEY",
		"openrouter": "OPENROUTER_API_KEY",
		"github":     "GITHUB_TOKEN",
		"cohere":     "COHERE_API_KEY",
		"cloudflare": "CLOUDFLARE_API_TOKEN",
	}
	for name, keyName := range keyMap {
		if val := strings.TrimSpace(kv[keyName]); val != "" {
			pc := cfg.Providers[name]
			pc.APIKey = val
			cfg.Providers[name] = pc
		}
	}
	if accID := strings.TrimSpace(kv["CLOUDFLARE_ACCOUNT_ID"]); accID != "" {
		pc := cfg.Providers["cloudflare"]
		pc.AccountID = accID
		cfg.Providers["cloudflare"] = pc
	}
}

func applyEnvOverrides(cfg *Config) {
	envMap := map[string]string{
		"gemini":     "GEMINI_API_KEY",
		"groq":       "GROQ_API_KEY",
		"cerebras":   "CEREBRAS_API_KEY",
		"mistral":    "MISTRAL_API_KEY",
		"openrouter": "OPENROUTER_API_KEY",
		"github":     "GITHUB_TOKEN",
		"cohere":     "COHERE_API_KEY",
		"cloudflare": "CLOUDFLARE_API_TOKEN",
	}
	for name, envKey := range envMap {
		if val := strings.TrimSpace(os.Getenv(envKey)); val != "" {
			pc := cfg.Providers[name]
			pc.APIKey = val
			cfg.Providers[name] = pc
		}
	}
	if accID := strings.TrimSpace(os.Getenv("CLOUDFLARE_ACCOUNT_ID")); accID != "" {
		pc := cfg.Providers["cloudflare"]
		pc.AccountID = accID
		cfg.Providers["cloudflare"] = pc
	}
}
