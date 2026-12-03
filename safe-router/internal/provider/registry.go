package provider

import (
	"context"

	"saferouter/internal/config"
	"saferouter/internal/models"
)

type Registry struct {
	byName  map[string]Provider
	ordered []Provider
}

func NewRegistry(cfg *config.Config) *Registry {
	r := &Registry{
		byName: make(map[string]Provider),
	}
	timeout := cfg.TimeoutSeconds

	// Local LLMs (no RPM throttling)
	olCfg := cfg.Providers["ollama"]
	r.byName["ollama"] = NewRateLimitedProvider(
		NewLocalLLMProvider("ollama", olCfg.BaseURL, olCfg.Model, olCfg.Enabled, timeout),
		olCfg.RPMLimit,
	)

	lmCfg := cfg.Providers["lmstudio"]
	r.byName["lmstudio"] = NewRateLimitedProvider(
		NewLocalLLMProvider("lmstudio", lmCfg.BaseURL, lmCfg.Model, lmCfg.Enabled, timeout),
		lmCfg.RPMLimit,
	)

	// Official Free-Tier APIs
	gemCfg := cfg.Providers["gemini"]
	r.byName["gemini"] = NewRateLimitedProvider(
		NewGeminiProvider(gemCfg.APIKey, gemCfg.Model, gemCfg.Enabled, timeout),
		defaultRPM(gemCfg.RPMLimit, 15),
	)

	cohCfg := cfg.Providers["cohere"]
	r.byName["cohere"] = NewRateLimitedProvider(
		NewCohereProvider(cohCfg.APIKey, cohCfg.Model, cohCfg.Enabled, timeout),
		defaultRPM(cohCfg.RPMLimit, 20),
	)

	openAIEndpoints := map[string]struct {
		endpoint string
		model    string
		rpm      int
	}{
		"groq":       {"https://api.groq.com/openai/v1/chat/completions", "llama-3.3-70b-versatile", 30},
		"cerebras":   {"https://api.cerebras.ai/v1/chat/completions", "llama-3.3-70b", 30},
		"mistral":    {"https://api.mistral.ai/v1/chat/completions", "mistral-small-latest", 15},
		"openrouter": {"https://openrouter.ai/api/v1/chat/completions", "deepseek/deepseek-r1:free", 20},
		"github":     {"https://models.inference.ai.azure.com/chat/completions", "gpt-4o-mini", 15},
		"cloudflare": {"", "@cf/meta/llama-3.3-70b-instruct-fp8-fast", 30},
	}

	for name, def := range openAIEndpoints {
		pc := cfg.Providers[name]
		model := pc.Model
		if model == "" {
			model = def.model
		}
		r.byName[name] = NewRateLimitedProvider(
			NewOpenAICompatProvider(name, def.endpoint, pc.APIKey, pc.AccountID, model, pc.Enabled, timeout),
			defaultRPM(pc.RPMLimit, def.rpm),
		)
	}

	seen := make(map[string]bool)
	for _, name := range cfg.Priority {
		if p, ok := r.byName[name]; ok {
			r.ordered = append(r.ordered, p)
			seen[name] = true
		}
	}
	for name, p := range r.byName {
		if !seen[name] {
			r.ordered = append(r.ordered, p)
		}
	}

	return r
}

func defaultRPM(configured, fallback int) int {
	if configured > 0 {
		return configured
	}
	return fallback
}

func (r *Registry) Get(name string) (Provider, bool) {
	p, ok := r.byName[name]
	return p, ok
}

func (r *Registry) OrderedProviders() []Provider {
	return r.ordered
}

func (r *Registry) AvailableProviders(ctx context.Context) []Provider {
	var avail []Provider
	for _, p := range r.ordered {
		if p.IsAvailable(ctx) {
			avail = append(avail, p)
		}
	}
	return avail
}

func (r *Registry) Statuses(ctx context.Context, cfg *config.Config) []models.ProviderStatus {
	var out []models.ProviderStatus
	for _, p := range r.ordered {
		pc := cfg.Providers[p.Name()]
		rpm := pc.RPMLimit
		if rl, ok := p.(*RateLimitedProvider); ok {
			rpm = rl.RPMLimit()
		}
		out = append(out, models.ProviderStatus{
			Name:      p.Name(),
			Tier:      string(p.Tier()),
			Model:     p.Model(),
			Enabled:   pc.Enabled,
			Available: p.IsAvailable(ctx),
			RPMLimit:  rpm,
		})
	}
	return out
}
