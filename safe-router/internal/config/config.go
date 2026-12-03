package config

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

type ServerConfig struct {
	Host        string `yaml:"host"`
	Port        int    `yaml:"port"`
	LocalAPIKey string `yaml:"local_api_key"`
}

type ProviderConfig struct {
	Enabled   bool   `yaml:"enabled"`
	BaseURL   string `yaml:"base_url,omitempty"`
	APIKey    string `yaml:"api_key,omitempty"`
	AccountID string `yaml:"account_id,omitempty"`
	Model     string `yaml:"model,omitempty"`
	RPMLimit  int    `yaml:"rpm_limit,omitempty"`
}

type Config struct {
	DefaultSystemPrompt string                    `yaml:"default_system_prompt"`
	MaxContextMessages  int                       `yaml:"max_context_messages"`
	TimeoutSeconds      int                       `yaml:"timeout_seconds"`
	LogLevel            string                    `yaml:"log_level"`
	LogPath             string                    `yaml:"log_path"`
	Server              ServerConfig              `yaml:"server"`
	Priority            []string                  `yaml:"priority"`
	Providers           map[string]ProviderConfig `yaml:"providers"`
}

func DefaultConfig() *Config {
	return &Config{
		DefaultSystemPrompt: "",
		MaxContextMessages:  30,
		TimeoutSeconds:      90,
		LogLevel:            "info",
		LogPath:             "~/.local/share/saferouter/logs/saferouter.log",
		Server: ServerConfig{
			Host: "127.0.0.1",
			Port: 8080,
		},
		Priority: []string{
			"ollama",
			"lmstudio",
			"gemini",
			"groq",
			"cerebras",
			"mistral",
			"openrouter",
			"github",
			"cloudflare",
			"cohere",
		},
		Providers: map[string]ProviderConfig{
			"ollama":     {Enabled: true, BaseURL: "http://127.0.0.1:11434", Model: "llama3.2", RPMLimit: 0},
			"lmstudio":   {Enabled: true, BaseURL: "http://127.0.0.1:1234", Model: "", RPMLimit: 0},
			"gemini":     {Enabled: true, Model: "gemini-2.5-flash", RPMLimit: 15},
			"groq":       {Enabled: true, Model: "llama-3.3-70b-versatile", RPMLimit: 30},
			"cerebras":   {Enabled: true, Model: "llama-3.3-70b", RPMLimit: 30},
			"mistral":    {Enabled: true, Model: "mistral-small-latest", RPMLimit: 15},
			"openrouter": {Enabled: true, Model: "deepseek/deepseek-r1:free", RPMLimit: 20},
			"github":     {Enabled: true, Model: "gpt-4o-mini", RPMLimit: 15},
			"cloudflare": {Enabled: true, Model: "@cf/meta/llama-3.3-70b-instruct-fp8-fast", RPMLimit: 30},
			"cohere":     {Enabled: true, Model: "command-r-plus", RPMLimit: 20},
		},
	}
}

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

func DefaultConfigPath() string {
	return ExpandPath("~/.config/saferouter/config.yaml")
}

func DefaultDBPath() string {
	return ExpandPath("~/.local/share/saferouter/conversations.db")
}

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
		cfg.MaxContextMessages = 30
	}
	if cfg.TimeoutSeconds <= 0 {
		cfg.TimeoutSeconds = 90
	}
	if cfg.Server.Host == "" {
		cfg.Server.Host = "127.0.0.1"
	}
	if cfg.Server.Port <= 0 {
		cfg.Server.Port = 8080
	}
	if cfg.Providers == nil {
		cfg.Providers = DefaultConfig().Providers
	}

	applyKeysConf(cfg)
	applyEnvOverrides(cfg)
	return cfg, nil
}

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

// ValidateBindAddress enforces loopback-only binding unless local_api_key is configured.
func ValidateBindAddress(host, localAPIKey string) error {
	h := strings.TrimSpace(host)
	if h == "" || h == "localhost" {
		return nil
	}
	ip := net.ParseIP(h)
	if ip != nil && ip.IsLoopback() {
		return nil
	}
	if strings.TrimSpace(localAPIKey) == "" {
		return fmt.Errorf("refusing to bind to non-loopback host %q without server.local_api_key configured", host)
	}
	return nil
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
