package provider

import (
	"freeapi/internal/config"
	"freeapi/internal/models"
)

// Registry initializes and orders all CLI and API providers according to config.
type Registry struct {
	byName  map[string]Provider
	ordered []Provider
}

// NewRegistry builds all configured providers and orders them by cfg.Priority.
func NewRegistry(cfg *config.Config) *Registry {
	r := &Registry{
		byName: make(map[string]Provider),
	}

	timeout := cfg.TimeoutSeconds

	// Register CLI providers
	for _, spec := range SupportedCLIs {
		pc, ok := cfg.Providers[spec.Name]
		enabled := true
		if ok {
			enabled = pc.Enabled
		}
		r.byName[spec.Name] = NewCLIProvider(spec, enabled, timeout)
	}

	// Register API providers
	gemCfg := cfg.Providers["gemini"]
	r.byName["gemini"] = NewGeminiProvider(gemCfg.APIKey, gemCfg.Model, gemCfg.Enabled, timeout)

	cohereCfg := cfg.Providers["cohere"]
	r.byName["cohere"] = NewCohereProvider(cohereCfg.APIKey, cohereCfg.Model, cohereCfg.Enabled, timeout)

	openAIEndpoints := map[string]struct {
		endpoint string
		model    string
	}{
		"groq":       {endpoint: "https://api.groq.com/openai/v1/chat/completions", model: "llama-3.3-70b-versatile"},
		"cerebras":   {endpoint: "https://api.cerebras.ai/v1/chat/completions", model: "llama-3.3-70b"},
		"mistral":    {endpoint: "https://api.mistral.ai/v1/chat/completions", model: "mistral-small-latest"},
		"openrouter": {endpoint: "https://openrouter.ai/api/v1/chat/completions", model: "deepseek/deepseek-r1:free"},
		"github":     {endpoint: "https://models.inference.ai.azure.com/chat/completions", model: "gpt-4o"},
		"cloudflare": {endpoint: "", model: "@cf/meta/llama-3.3-70b-instruct-fp8-fast"},
	}

	for name, def := range openAIEndpoints {
		pc := cfg.Providers[name]
		model := pc.Model
		if model == "" {
			model = def.model
		}
		r.byName[name] = NewOpenAICompatProvider(name, def.endpoint, pc.APIKey, pc.AccountID, model, pc.Enabled, timeout)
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

func (r *Registry) Get(name string) (Provider, bool) {
	p, ok := r.byName[name]
	return p, ok
}

func (r *Registry) AllProviders() []Provider {
	return r.ordered
}

func (r *Registry) AvailableProviders() []Provider {
	var avail []Provider
	for _, p := range r.ordered {
		if p.IsAvailable() {
			avail = append(avail, p)
		}
	}
	return avail
}

func (r *Registry) Statuses(cfg *config.Config) []models.ProviderStatus {
	var statuses []models.ProviderStatus
	for _, p := range r.ordered {
		pc := cfg.Providers[p.Name()]
		st := models.ProviderStatus{
			Name:      p.Name(),
			Type:      string(p.Type()),
			Model:     p.Model(),
			Enabled:   pc.Enabled,
			Available: p.IsAvailable(),
		}
		if cliP, ok := p.(*CLIProvider); ok {
			st.Detail = cliP.BinaryPath()
		}
		statuses = append(statuses, st)
	}
	return statuses
}
