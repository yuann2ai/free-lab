# Safe-Router: ToS-Compliant Local AI Gateway & CLI Specification

> **Purpose:** This document is a complete architectural blueprint for building **Safe-Router** (`saferouter`), a Terms-of-Service (ToS) compliant Go CLI and local HTTP gateway. Unlike tools that wrap consumer subscription CLIs/OAuth tokens into API servers (which violates provider ToS and risks account bans), this system strictly routes requests across **Local LLMs (Ollama / LM Studio)** and **Official Free-Tier Developer APIs** using legitimate API keys, with built-in rate limiting, loopback-only network isolation, and SQLite conversation persistence.

---

## 1. Compliance & Security Guardrails (Core Design Rules)

To guarantee zero ToS violations across all AI providers, the codebase enforces the following architectural constraints:

1. **Zero Subscription/OAuth Scraping:** Consumer web/CLI sessions (Claude Pro/Max, ChatGPT Plus/Pro, Copilot subscriptions) are **never** wrapped, proxied, or exposed via HTTP endpoints.
2. **Official API Keys & Local Inference Only:** All upstream providers must be either:
   - Self-hosted local inference engines (`Ollama`, `LM Studio`, `vLLM`) with zero external ToS restrictions.
   - Official developer endpoints authenticated strictly via developer-issued API keys (e.g., Google AI Studio, Groq, Cerebras, Mistral, GitHub Models, Cloudflare Workers AI, OpenRouter).
3. **Strict Loopback Binding (`127.0.0.1`):** The HTTP server rejects binding to `0.0.0.0` or public interfaces unless explicitly overridden with an authentication token, preventing accidental exposure or third-party sharing.
4. **Client-Side Rate Limiting & Concurrency Control:** Built-in token-bucket rate limiters and circuit breakers prevent runaway scripts from hammering free-tier APIs.
5. **Privacy-First Logging:** Structured JSONL logs record operational metadata (provider, latency, HTTP status, token counts) only—never raw prompts or model outputs.

---

## 2. Tech Stack & Dependencies

- **Language:** Go (`1.22+`)
- **CLI Framework:** `github.com/spf13/cobra`
- **Configuration:** `gopkg.in/yaml.v3` (`~/.config/saferouter/config.yaml`)
- **Database (History):** `modernc.org/sqlite` (Pure Go SQLite driver, CGO-free, stored at `~/.local/share/saferouter/conversations.db`)
- **Rate Limiting:** `golang.org/x/time/rate` (Per-provider RPM throttling)
- **HTTP Server & Docs:** Go standard `net/http` (`ServeMux`) with embedded OpenAPI 3.0 spec & Swagger UI

---

## 3. Directory Structure

```text
safe-router/
├── main.go                          # Entrypoint invoking cmd.Execute()
├── go.mod
├── Makefile                         # Build, install, test, cross-compile
├── cmd/
│   ├── root.go                      # Root command, interactive REPL, direct prompt shorthand
│   ├── chat.go                      # `saferouter chat` (-c, -p, --raw, --system)
│   ├── scan.go                      # `saferouter scan` (probes local Ollama/LM Studio & checks API keys)
│   ├── setup.go                     # `saferouter setup` (interactive wizard for API keys & priorities)
│   ├── providers.go                 # `saferouter providers list | test`
│   ├── models.go                    # `saferouter models` (lists local Ollama models + configured API models)
│   ├── history.go                   # `saferouter history list | show | delete | clear`
│   ├── export.go                    # `saferouter export <id>` (outputs Markdown)
│   ├── config.go                    # `saferouter config set | list`
│   ├── server.go                    # `saferouter server` (starts loopback OpenAI-compatible HTTP gateway)
│   └── version.go                   # `saferouter version`
└── internal/
    ├── models/
    │   └── types.go                 # Shared structs: Message, ChatRequest, ChatResponse, OpenAI DTOs
    ├── config/
    │   └── config.go                # YAML config loader/saver + ENV variable overrides + security checks
    ├── context/
    │   ├── store.go                 # SQLite persistence layer (conversations & messages tables)
    │   └── manager.go               # Sliding-window context builder
    ├── provider/
    │   ├── provider.go              # Provider interface + RateLimiter wrapper
    │   ├── local_llm.go             # Ollama & LM Studio HTTP client (auto-discovers loaded models)
    │   ├── openai_compat.go         # Unified OpenAI-compatible REST client (Groq, Cerebras, Mistral, etc.)
    │   ├── gemini.go                # Native Google AI Studio (Gemini) REST API client
    │   ├── cohere.go                # Native Cohere REST API client
    │   ├── registry.go              # Initializes & orders local + official API providers
    │   └── rotator.go               # Resilient fallback engine with circuit breaker & 429 handling
    └── server/
        ├── server.go                # HTTP handlers (/healthz, /v1/chat/completions, /v1/models, /swagger)
        ├── auth.go                  # Local Bearer token middleware
        └── openapi.go               # Embedded OpenAPI 3.0 spec & Swagger UI HTML
```

---

## 4. Core Architecture & Implementation Details

### 4.1 Provider Interface & Rate-Limit Wrapper (`internal/provider/provider.go`)

Every local inference engine and official API client implements a unified interface wrapped with a per-provider `rate.Limiter` to guarantee compliance with free-tier RPM limits.

```go
package provider

import (
	"context"
	"saferouter/internal/models"
)

type ProviderTier string

const (
	TierLocal   ProviderTier = "local"    // Self-hosted (Ollama, LM Studio) - 1st priority
	TierFreeAPI ProviderTier = "free_api" // Official free-tier developer APIs - 2nd priority
	TierPaidAPI ProviderTier = "paid_api" // Optional pay-as-you-go fallback - 3rd priority
)

type Provider interface {
	Name() string
	Tier() ProviderTier
	Model() string
	IsAvailable(ctx context.Context) bool // Pings localhost port for local; checks API key for cloud
	Chat(ctx context.Context, req models.ChatRequest) (*models.ChatResponse, error)
}
```

### 4.2 Local LLM Provider (`internal/provider/local_llm.go`)

Prioritizes local hardware before making any external network calls:
- **Ollama (`http://127.0.0.1:11434`):**
  - `IsAvailable`: Sends a fast `GET /api/tags` (timeout `500ms`). If reachable and at least one model is installed, marks provider ready.
  - `Chat`: Calls `POST /v1/chat/completions` (Ollama's native OpenAI-compatible endpoint).
- **LM Studio (`http://127.0.0.1:1234`):**
  - `IsAvailable`: Sends `GET /v1/models` (timeout `500ms`).
  - `Chat`: Calls `POST /v1/chat/completions`.

### 4.3 Official Free-Tier API Providers (`openai_compat.go`, `gemini.go`, `cohere.go`)

Only official developer endpoints using user-supplied API keys are supported:

| Provider ID | Tier | Default Model | Official Endpoint | Auth Env Var | Default RPM Limit |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `ollama` | `local` | `llama3.2` (or auto-detected) | `http://127.0.0.1:11434/v1/chat/completions` | None (Local) | Unlimited |
| `lmstudio` | `local` | Auto-detected | `http://127.0.0.1:1234/v1/chat/completions` | None (Local) | Unlimited |
| `gemini` | `free_api` | `gemini-2.5-flash` | `https://generativelanguage.googleapis.com/v1beta/models/...` | `GEMINI_API_KEY` | 15 RPM |
| `groq` | `free_api` | `llama-3.3-70b-versatile` | `https://api.groq.com/openai/v1/chat/completions` | `GROQ_API_KEY` | 30 RPM |
| `cerebras` | `free_api` | `llama-3.3-70b` | `https://api.cerebras.ai/v1/chat/completions` | `CEREBRAS_API_KEY` | 30 RPM |
| `mistral` | `free_api` | `mistral-small-latest` | `https://api.mistral.ai/v1/chat/completions` | `MISTRAL_API_KEY` | 15 RPM |
| `openrouter` | `free_api` | `deepseek/deepseek-r1:free` | `https://openrouter.ai/api/v1/chat/completions` | `OPENROUTER_API_KEY` | 20 RPM |
| `github` | `free_api` | `gpt-4o-mini` | `https://models.inference.ai.azure.com/chat/completions` | `GITHUB_TOKEN` | 15 RPM |
| `cloudflare` | `free_api` | `@cf/meta/llama-3.3-70b-instruct-fp8-fast` | `https://api.cloudflare.com/client/v4/accounts/{ID}/ai/run/{model}` | `CLOUDFLARE_API_TOKEN` | 30 RPM |
| `cohere` | `free_api` | `command-r-plus` | `https://api.cohere.com/v2/chat` | `COHERE_API_KEY` | 20 RPM |

### 4.4 Resilient Auto-Rotation Engine with Cooldown (`internal/provider/rotator.go`)

When a provider returns `HTTP 429 (Rate Limit Exceeded)` or `HTTP 5xx`, the `Rotator` places that provider into a temporary **cooldown state** (e.g., 60 seconds) so subsequent requests skip it immediately without wasting latency, falling back cleanly down the priority chain (`Local -> Free APIs -> Paid API`).

```go
// Pseudocode for Rotator.Execute
func (r *Rotator) Execute(ctx context.Context, req models.ChatRequest) (*models.ChatResponse, error) {
	if req.Provider != "" {
		p, ok := r.registry.Get(req.Provider)
		if !ok || !p.IsAvailable(ctx) {
			return nil, fmt.Errorf("provider %s not configured or unreachable", req.Provider)
		}
		return r.callWithRateLimit(ctx, p, req)
	}

	var errs []string
	for _, p := range r.registry.OrderedProviders() {
		if r.isCoolingDown(p.Name()) || !p.IsAvailable(ctx) {
			continue
		}

		start := time.Now()
		resp, err := r.callWithRateLimit(ctx, p, req)
		if err == nil && strings.TrimSpace(resp.Content) != "" {
			resp.ElapsedMs = time.Since(start).Milliseconds()
			return resp, nil
		}

		// Trigger 60s cooldown on HTTP 429 or transient network errors
		if isRateLimitOrTransient(err) {
			r.setCooldown(p.Name(), 60*time.Second)
		}
		r.logger.Warn("provider_fallback", "provider", p.Name(), "reason", classifyError(err))
		errs = append(errs, fmt.Sprintf("%s: %v", p.Name(), err))
	}

	return nil, fmt.Errorf("all configured providers failed:\n%s", strings.Join(errs, "\n"))
}
```

### 4.5 SQLite Conversation Persistence (`internal/context/`)

- **Database Path:** `~/.local/share/saferouter/conversations.db`
- **Schema:**
  ```sql
  CREATE TABLE IF NOT EXISTS conversations (
      id TEXT PRIMARY KEY,
      title TEXT,
      created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
      updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
  );

  CREATE TABLE IF NOT EXISTS messages (
      id INTEGER PRIMARY KEY AUTOINCREMENT,
      conversation_id TEXT NOT NULL,
      role TEXT NOT NULL,           -- 'system', 'user', 'assistant'
      content TEXT NOT NULL,
      provider TEXT,
      model TEXT,
      created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
      FOREIGN KEY(conversation_id) REFERENCES conversations(id) ON DELETE CASCADE
  );
  ```
- **Sliding Window (`manager.go`):** Retrieves the most recent `max_context_messages` (default: `20`) and constructs a standard `[]models.Message` array directly compatible with all local and cloud API providers.

### 4.6 Loopback-Isolated OpenAI-Compatible HTTP Gateway (`internal/server/server.go`)

Exposes a standard OpenAI-compatible API so local tools (IDEs, scripts, Obsidian, etc.) can use `Safe-Router` as a drop-in local endpoint:
- **Network Safety:** Hardcoded default bind address `127.0.0.1:8080`. If `--host` is set to a non-loopback address, the server refuses to start unless `server.local_api_key` is configured in `config.yaml`.
- **Endpoints:**
  - `GET /healthz`: Reports reachable local engines and configured API providers.
  - `GET /v1/models`: Returns available models across active providers in OpenAI list format.
  - `POST /v1/chat/completions`: Standard OpenAI chat completions schema (`messages`, `model`, `temperature`, `max_tokens`), routing transparently through the `Rotator`. Also accepts optional `X-Conversation-ID` header for stateful multi-turn sessions.
  - `GET /openapi.json` & `GET /swagger`: Interactive API documentation.

---

## 5. Configuration Schema (`~/.config/saferouter/config.yaml`)

```yaml
default_system_prompt: ""
max_context_messages: 30
timeout_seconds: 90
log_level: "info"
log_path: "~/.local/share/saferouter/logs/saferouter.log"

server:
  host: "127.0.0.1"
  port: 8080
  local_api_key: "" # Optional Bearer token for local client auth

priority:
  - ollama
  - lmstudio
  - gemini
  - groq
  - cerebras
  - mistral
  - openrouter
  - github
  - cloudflare
  - cohere

providers:
  ollama:
    enabled: true
    base_url: "http://127.0.0.1:11434"
    model: "llama3.2"
  lmstudio:
    enabled: true
    base_url: "http://127.0.0.1:1234"
    model: ""
  gemini:
    enabled: true
    api_key: ""
    model: "gemini-2.5-flash"
    rpm_limit: 15
  groq:
    enabled: true
    api_key: ""
    model: "llama-3.3-70b-versatile"
    rpm_limit: 30
  cerebras:
    enabled: true
    api_key: ""
    model: "llama-3.3-70b"
    rpm_limit: 30
  mistral:
    enabled: true
    api_key: ""
    model: "mistral-small-latest"
    rpm_limit: 15
  openrouter:
    enabled: true
    api_key: ""
    model: "deepseek/deepseek-r1:free"
    rpm_limit: 20
  github:
    enabled: true
    api_key: ""
    model: "gpt-4o-mini"
    rpm_limit: 15
  cloudflare:
    enabled: true
    api_key: ""
    account_id: ""
    model: "@cf/meta/llama-3.3-70b-instruct-fp8-fast"
    rpm_limit: 30
  cohere:
    enabled: true
    api_key: ""
    model: "command-r-plus"
    rpm_limit: 20
```

---

## 6. CLI Commands & UX

- `saferouter scan`: Probes `127.0.0.1:11434` (Ollama) and `127.0.0.1:1234` (LM Studio) for running local models, and validates which official API keys are present in `config.yaml` or environment variables.
- `saferouter setup`: Interactive terminal prompt guiding the user to configure local endpoints and paste official free-tier API keys.
- `saferouter "Explain this error"` / `git diff | saferouter chat "Review diff"`: Direct prompt execution and Unix pipe support.
- `saferouter` (no args): Launches interactive REPL with `/new`, `/last`, `/history`, `/status`, `/model`, and `/quit`.
- `saferouter server`: Starts the `127.0.0.1:8080` OpenAI-compatible local gateway.

---

## 7. Implementation Checklist for AI Agents

1. **Module & Config (`go.mod`, `internal/models/types.go`, `internal/config/config.go`):** Implement YAML config loading, environment variable overrides, and loopback security validation.
2. **Persistence (`internal/context/store.go`, `manager.go`):** Set up `modernc.org/sqlite` schema migrations and sliding-window message history.
3. **Providers & Rate Limiting (`internal/provider/`):**
   - Implement `local_llm.go` for Ollama/LM Studio auto-discovery and chat.
   - Implement `openai_compat.go`, `gemini.go`, and `cohere.go` using official REST endpoints only.
   - Wrap all cloud providers in `golang.org/x/time/rate` limiters and wire `rotator.go` with HTTP 429 cooldown tracking.
4. **OpenAI-Compatible Gateway (`internal/server/`):** Implement `/v1/chat/completions`, `/v1/models`, `/healthz`, Bearer auth middleware, and Swagger UI.
5. **CLI Subcommands (`cmd/` & `main.go`):** Wire Cobra commands, `stdin` pipe detection, and interactive REPL.
6. **Build & Verify (`Makefile`):** Verify compilation with `go vet ./...` and unit tests for `Rotator` fallback and cooldown logic.