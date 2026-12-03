# Free-API Implementation Specification & Architecture Guide

> **Purpose:** This document serves as a complete architectural blueprint and implementation specification for building **Free-API** (`freeapi`), a unified Go CLI and local HTTP gateway that wraps installed AI CLIs and free-tier LLM APIs with automatic fallback/rotation and persistent conversation context. Designed to be fed directly into AI coding agents (e.g., Antigravity, Cursor, Claude Code) to scaffold and implement the entire project.

---

## 1. Project Overview

**Free-API** solves the fragmentation and rate-limit interruptions of using free LLM tools. Instead of manually switching between different AI CLIs or API keys when hitting rate limits or auth expiration, `freeapi` detects installed CLI tools on the host machine, normalizes their execution under a single interface, and automatically rotates through an ordered fallback chain (CLI providers $\rightarrow$ Free-tier API providers) upon failure.

### Core Capabilities
1. **Zero-Config CLI Wrapping:** Detects locally installed AI CLIs (`gemini`, `claude`, `codex`, `copilot`, `opencode`) and executes them in non-interactive/auto-approve modes without requiring API keys.
2. **Free-Tier API Fallback:** Supports direct HTTP API calls (Gemini, Groq, Cerebras, Mistral, OpenRouter, Cohere, GitHub Models, Cloudflare Workers AI) when CLI tools are unavailable or exhausted.
3. **Resilient Auto-Rotation (`Rotator`):** Automatically catches execution errors, timeouts, or rate-limit responses and seamlessly retries the prompt with the next available provider in the priority chain.
4. **Stateful Conversations (SQLite):** Maintains multi-turn conversation history across different providers using a sliding-window context manager backed by SQLite.
5. **Local HTTP API Gateway:** Exposes an OpenAPI-documented local HTTP server (`127.0.0.1:8080`) with Swagger UI so scripts and external tools can call local AI CLIs via REST.
6. **Interactive REPL & Unix Pipe Support:** Supports `stdin` piping (`git diff | freeapi chat "review"`) as well as an interactive terminal REPL with slash commands (`/new`, `/last`, `/history`, `/status`, `/quit`).

---

## 2. Tech Stack & Dependencies

* **Language:** Go (`1.22+`)
* **CLI Framework:** `github.com/spf13/cobra`
* **Configuration:** `gopkg.in/yaml.v3` (stored at `~/.config/freeapi/config.yaml`)
* **Database (History):** `modernc.org/sqlite` (Pure Go SQLite driver to allow CGO-free cross-compilation, stored at `~/.local/share/freeapi/conversations.db`)
* **Logging:** Standard `log/slog` outputting structured JSONL to `~/.local/share/freeapi/logs/freeapi.log` (metadata only; prompts/responses excluded by default for privacy)
* **HTTP Server & Docs:** Go standard `net/http` (Go 1.22+ `ServeMux` routing) serving `/openapi.json` and embedded Swagger UI at `/swagger`

---

## 3. Directory Structure

```text
Free-API/
├── main.go                          # Entrypoint invoking cmd.Execute()
├── go.mod
├── Makefile                         # Build, install (~/.local/bin/freeapi), test, cross-compile
├── cmd/
│   ├── root.go                      # Root command, REPL entrypoint, direct message shorthand
│   ├── chat.go                      # `freeapi chat` (flags: -c, -p, --raw, --no-stream, --system)
│   ├── scan.go                      # `freeapi scan` (detects installed AI CLIs in $PATH)
│   ├── setup.go                     # `freeapi setup` (interactive CLI wizard for API keys/priorities)
│   ├── providers.go                 # `freeapi providers list | test`
│   ├── models.go                    # `freeapi models`
│   ├── history.go                   # `freeapi history list | show | delete | clear`
│   ├── export.go                    # `freeapi export <id>` (outputs Markdown)
│   ├── config.go                    # `freeapi config set | list`
│   ├── server.go                    # `freeapi server` (starts local HTTP server)
│   └── version.go                   # `freeapi version`
└── internal/
    ├── models/
    │   └── types.go                 # Shared structs: Message, ChatRequest, ChatResponse, ProviderStatus
    ├── config/
    │   └── config.go                # YAML config loader/saver + ENV variable overrides
    ├── context/
    │   ├── store.go                 # SQLite persistence layer (conversations & messages tables)
    │   └── manager.go               # Context window builder (formats history for CLI vs API)
    ├── provider/
    │   ├── provider.go              # Provider interface definition
    │   ├── cli_provider.go          # Subprocess execution wrapper for AI CLIs
    │   ├── openai_compat.go         # Unified OpenAI-compatible HTTP client
    │   ├── gemini.go                # Native Google Gemini REST API client
    │   ├── cohere.go                # Native Cohere REST API client
    │   ├── registry.go              # Initializes & orders all CLI and API providers
    │   └── rotator.go               # Fallback execution engine with error/rate-limit classification
    └── server/
        ├── server.go                # HTTP handlers (/healthz, /freeapi/chat, /openapi.json, /swagger)
        └── openapi.go               # Embedded OpenAPI 3.0 spec & Swagger UI HTML
```

---

## 4. Core Architecture & Implementation Details

### 4.1 Provider Interface (`internal/provider/provider.go`)

Every CLI wrapper and HTTP API client must implement a unified interface:

```go
package provider

import (
	"context"
	"freeapi/internal/models"
)

type ProviderType string

const (
	TypeCLI ProviderType = "cli"
	TypeAPI ProviderType = "api"
)

type Provider interface {
	Name() string
	Type() ProviderType
	Model() string
	IsAvailable() bool // Checks exec.LookPath for CLI, or non-empty API key for API
	Chat(ctx context.Context, req models.ChatRequest) (*models.ChatResponse, error)
}
```

### 4.2 CLI Provider Implementation (`internal/provider/cli_provider.go`)

CLI providers wrap local binaries using `os/exec.CommandContext`. Because CLI tools do not natively accept structured JSON message arrays (`[]models.Message`), the Context Manager serializes prior conversation turns into a single formatted prompt string before passing it to the CLI.

#### Supported CLI Mappings & Non-Interactive Flags
| Provider Name | Binary | Invocation Command & Flags | Notes |
| :--- | :--- | :--- | :--- |
| `gemini-cli` | `gemini` | `gemini --yolo <prompt>` | Auto-approves tool/execution prompts |
| `claude-cli` | `claude` | `claude --dangerously-skip-permissions --print <prompt>` | `--print` ensures non-interactive stdout |
| `codex-cli` | `codex` | `codex exec --full-auto <prompt>` | Subcommand `exec` with full-auto |
| `copilot-cli` | `copilot` | `copilot -p <prompt> --allow-all-tools` | Programmatic prompt flag `-p` |
| `opencode-cli` | `opencode` | `opencode run <prompt>` | Non-interactive `run` subcommand |

#### Implementation Rules for `cli_provider.go`:
1. **Detection (`IsAvailable`):** Use `exec.LookPath(binaryName)` combined with config flag `enabled: true`.
2. **Execution:**
   * Apply a configurable timeout (default `120s`) via `context.WithTimeout`.
   * Capture `stdout` and `stderr` separately.
   * Strip ANSI escape codes from `stdout` so responses remain clean for piping and JSON API responses.
   * If `cmd.Run()` returns a non-zero exit code, or `stdout` is empty while `stderr` contains error keywords (`rate limit`, `quota`, `429`, `unauthorized`, `login`), return a wrapped error so the `Rotator` triggers a fallback.

### 4.3 API Providers (`openai_compat.go`, `gemini.go`, `cohere.go`)

All API providers use standard `net/http` with JSON payloads and respect environment variables or `config.yaml` keys.

| Provider ID | Default Model | Endpoint / Format | Auth Env Var |
| :--- | :--- | :--- | :--- |
| `gemini` | `gemini-2.5-flash` | Google Generative Language REST API | `GEMINI_API_KEY` |
| `groq` | `llama-3.3-70b-versatile` | `https://api.groq.com/openai/v1/chat/completions` | `GROQ_API_KEY` |
| `cerebras` | `llama-3.3-70b` | `https://api.cerebras.ai/v1/chat/completions` | `CEREBRAS_API_KEY` |
| `mistral` | `mistral-small-latest` | `https://api.mistral.ai/v1/chat/completions` | `MISTRAL_API_KEY` |
| `openrouter` | `deepseek/deepseek-r1:free` | `https://openrouter.ai/api/v1/chat/completions` | `OPENROUTER_API_KEY` |
| `github` | `gpt-4o` | `https://models.inference.ai.azure.com/chat/completions` | `GITHUB_TOKEN` |
| `cloudflare` | `@cf/meta/llama-3.3-70b-instruct-fp8-fast` | `https://api.cloudflare.com/client/v4/accounts/{ID}/ai/run/{model}` | `CLOUDFLARE_API_TOKEN` + `CLOUDFLARE_ACCOUNT_ID` |
| `cohere` | `command-r-plus` | `https://api.cohere.com/v2/chat` | `COHERE_API_KEY` |

### 4.4 Auto-Rotation Engine (`internal/provider/rotator.go`)

The `Rotator` orchestrates provider execution according to priority order (default: `gemini-cli` $\rightarrow$ `claude-cli` $\rightarrow$ `codex-cli` $\rightarrow$ `copilot-cli` $\rightarrow$ `opencode-cli` $\rightarrow$ `gemini` $\rightarrow$ `groq` $\rightarrow$ `cerebras` $\rightarrow$ `mistral` $\rightarrow$ `openrouter` $\rightarrow$ `cohere` $\rightarrow$ `github` $\rightarrow$ `cloudflare`).

```go
// Pseudocode for Rotator.Execute
func (r *Rotator) Execute(ctx context.Context, req models.ChatRequest) (*models.ChatResponse, error) {
	// 1. If req.Provider is explicitly specified (e.g., `-p groq`), run ONLY that provider.
	if req.Provider != "" {
		p, ok := r.registry.Get(req.Provider)
		if !ok || !p.IsAvailable() {
			return nil, fmt.Errorf("provider %s not available", req.Provider)
		}
		return p.Chat(ctx, req)
	}

	// 2. Otherwise, iterate through ordered available providers.
	var errs []string
	for _, p := range r.registry.AvailableProviders() {
		start := time.Now()
		resp, err := p.Chat(ctx, req)
		if err == nil && strings.TrimSpace(resp.Content) != "" {
			resp.ElapsedMs = time.Since(start).Milliseconds()
			return resp, nil
		}
		// Log failure metadata (provider name, duration, error reason) to JSONL logger
		r.logger.Warn("provider_failed", "provider", p.Name(), "error", err)
		errs = append(errs, fmt.Sprintf("%s: %v", p.Name(), err))
	}

	return nil, fmt.Errorf("all providers failed:\n%s", strings.Join(errs, "\n"))
}
```

### 4.5 Context & SQLite Storage (`internal/context/`)

* **Database Path:** `~/.local/share/freeapi/conversations.db`
* **Schema:**
  ```sql
  CREATE TABLE IF NOT EXISTS conversations (
      id TEXT PRIMARY KEY,          -- Short 8-char UUID/hex
      title TEXT,                   -- First 50 chars of initial user prompt
      created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
      updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
  );

  CREATE TABLE IF NOT EXISTS messages (
      id INTEGER PRIMARY KEY AUTOINCREMENT,
      conversation_id TEXT NOT NULL,
      role TEXT NOT NULL,           -- 'system', 'user', 'assistant'
      content TEXT NOT NULL,
      provider TEXT,                -- Which provider generated this message
      created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
      FOREIGN KEY(conversation_id) REFERENCES conversations(id) ON DELETE CASCADE
  );
  ```
* **Sliding Window (`manager.go`):**
  * Loads up to `max_context_messages` (default: `20` or configurable up to `100`).
  * For **API providers**, passes the slice of `[]models.Message` directly.
  * For **CLI providers**, formats the history into a prompt block:
    ```text
    [System]: <default_system_prompt>
    [Conversation History]:
    User: <msg 1>
    Assistant: <msg 2>

    [Current Request]:
    User: <latest prompt>
    ```

### 4.6 Local HTTP Server (`internal/server/server.go`)

Starts on `127.0.0.1:8080` (configurable via `--port` or `--host`).

* **`GET /healthz`**: Returns `200 OK` with `{"status":"ok","available_providers":[...]}`.
* **`POST /freeapi/chat`**:
  * **Request JSON:**
    ```json
    {
      "message": "string (required)",
      "conversation_id": "string (optional)",
      "provider": "string (optional)",
      "model": "string (optional)",
      "system": "string (optional)",
      "timeout": 120
    }
    ```
  * **Response JSON:**
    ```json
    {
      "response": "string",
      "content": "string",
      "provider": "gemini-cli",
      "model": "gemini-cli",
      "conversation_id": "abcd1234",
      "elapsed_ms": 420
    }
    ```
* **`GET /openapi.json`**: Serves the OpenAPI 3.0 JSON specification.
* **`GET /swagger`**: Serves a lightweight HTML page loading Swagger UI from CDN pointed at `/openapi.json`.

---

## 5. Configuration Schema (`~/.config/freeapi/config.yaml`)

```yaml
default_system_prompt: ""
max_context_messages: 50
timeout_seconds: 120
log_level: "info" # debug, info, warn, error
log_path: "~/.local/share/freeapi/logs/freeapi.log"

priority:
  - gemini-cli
  - claude-cli
  - codex-cli
  - copilot-cli
  - opencode-cli
  - gemini
  - groq
  - cerebras
  - mistral
  - openrouter
  - cohere
  - github
  - cloudflare

providers:
  gemini-cli:
    enabled: true
  claude-cli:
    enabled: true
  codex-cli:
    enabled: true
  copilot-cli:
    enabled: true
  opencode-cli:
    enabled: true
  gemini:
    enabled: true
    api_key: ""
    model: "gemini-2.5-flash"
  groq:
    enabled: true
    api_key: ""
    model: "llama-3.3-70b-versatile"
  cerebras:
    enabled: true
    api_key: ""
    model: "llama-3.3-70b"
  mistral:
    enabled: true
    api_key: ""
    model: "mistral-small-latest"
  openrouter:
    enabled: true
    api_key: ""
    model: "deepseek/deepseek-r1:free"
  cohere:
    enabled: true
    api_key: ""
    model: "command-r-plus"
  github:
    enabled: true
    api_key: ""
    model: "gpt-4o"
  cloudflare:
    enabled: true
    api_key: ""
    account_id: ""
    model: "@cf/meta/llama-3.3-70b-instruct-fp8-fast"
```

---

## 6. CLI UX & Subcommand Specifications

1. **Shorthand & Stdin Piping (`cmd/root.go` & `cmd/chat.go`):**
   * `freeapi "Hello"` $\rightarrow$ Equivalent to `freeapi chat "Hello"`.
   * If `os.Stdin` is a pipe (`(stat.Mode() & os.ModeCharDevice) == 0`), read all bytes from `stdin` and prepend them to the prompt argument (`"<stdin_content>\n\n<prompt_arg>"`).
   * If no arguments and no `stdin` pipe are provided, launch the **Interactive REPL**.
2. **Interactive REPL (`cmd/root.go`):**
   * Loop reading lines with prompt `you> `.
   * Handle slash commands:
     * `/new`: Create a new `conversation_id`.
     * `/last`: Switch to the most recent `conversation_id` in SQLite.
     * `/history`: Print recent conversations.
     * `/status`: Run `scan` logic and print active CLI/API providers.
     * `/quit` or `/exit`: Exit REPL.
3. **Diagnostic & Management Commands:**
   * `freeapi scan`: Prints a formatted table showing each supported AI CLI, whether its binary exists in `$PATH`, its binary path, and enabled status.
   * `freeapi providers test`: Sends a lightweight `"ping"` prompt to each available provider and reports latency (`ms`) and `PASS/FAIL`.
   * `freeapi export <id>`: Queries SQLite for `<id>` and outputs formatted Markdown (`# Conversation <id>\n\n**User:** ...\n\n**Assistant (via provider):** ...`) to `stdout`.

---

## 7. Implementation Checklist for AI Agents

When generating this codebase, follow this build order to ensure clean compilation at every step:
1. **Initialize Module & Types:** Create `go.mod`, `internal/models/types.go`, and `internal/config/config.go` (including `~` home directory expansion and YAML read/write helpers).
2. **Storage & Context:** Implement `internal/context/store.go` (SQLite table migrations & CRUD) and `internal/context/manager.go`.
3. **Providers & Rotator:** Implement `provider.go`, `cli_provider.go` (with ANSI stripping and `exec.CommandContext`), `openai_compat.go`, `gemini.go`, `cohere.go`, `registry.go`, and `rotator.go`.
4. **HTTP Gateway:** Implement `internal/server/server.go` and `openapi.go`.
5. **Cobra CLI Commands:** Wire all subcommands in `cmd/` (`root`, `chat`, `scan`, `setup`, `providers`, `models`, `history`, `export`, `config`, `server`, `version`) and `main.go`.
6. **Makefile & Verification:** Create `Makefile` with `build`, `install`, `test`, and `vet` targets, then run `go mod tidy && go test ./...`.