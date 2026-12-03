package provider

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	fctx "freeapi/internal/context"
	"freeapi/internal/models"
)

var ansiRegexp = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]|\x1b\][^\x07]*\x07`)

// CLISpec defines how a local AI CLI binary is invoked non-interactively.
type CLISpec struct {
	Name              string
	Binary            string
	ArgsPrefix        []string
	PromptFlag        string // optional flag placed before prompt (e.g., "-p")
	ArgsSuffix        []string
	SupportsModelFlag bool
	UseStdin          bool
}

var SupportedCLIs = []CLISpec{
	{
		Name:     "gemini-cli",
		Binary:   "gemini",
		UseStdin: true,
	},
	{
		Name:              "claude-cli",
		Binary:            "claude",
		ArgsPrefix:        []string{"--print", "--strict-mcp-config", "--tools", ""},
		SupportsModelFlag: true,
		UseStdin:          true,
	},
	{
		Name:       "codex-cli",
		Binary:     "codex",
		ArgsPrefix: []string{"exec", "--skip-git-repo-check"},
		ArgsSuffix: []string{"-"},
		UseStdin:   true,
	},
	{
		Name:       "copilot-cli",
		Binary:     "copilot",
		PromptFlag: "-p",
	},
	{
		Name:       "opencode-cli",
		Binary:     "opencode",
		ArgsPrefix: []string{"run"},
	},
}

// CLIProvider wraps a local AI CLI tool via os/exec.
type CLIProvider struct {
	spec           CLISpec
	enabled        bool
	defaultTimeout time.Duration
}

// NewCLIProvider constructs a CLIProvider for the given spec.
func NewCLIProvider(spec CLISpec, enabled bool, timeoutSeconds int) *CLIProvider {
	if timeoutSeconds <= 0 {
		timeoutSeconds = 120
	}
	return &CLIProvider{
		spec:           spec,
		enabled:        enabled,
		defaultTimeout: time.Duration(timeoutSeconds) * time.Second,
	}
}

func (c *CLIProvider) Name() string       { return c.spec.Name }
func (c *CLIProvider) Type() ProviderType { return TypeCLI }
func (c *CLIProvider) Model() string      { return c.spec.Name }

func (c *CLIProvider) BinaryPath() string {
	p, err := exec.LookPath(c.spec.Binary)
	if err != nil {
		return ""
	}
	return p
}

func (c *CLIProvider) IsAvailable() bool {
	if !c.enabled {
		return false
	}
	_, err := exec.LookPath(c.spec.Binary)
	return err == nil
}

func (c *CLIProvider) Chat(ctx context.Context, req models.ChatRequest) (*models.ChatResponse, error) {
	timeout := c.defaultTimeout
	if req.TimeoutSeconds > 0 {
		timeout = time.Duration(req.TimeoutSeconds) * time.Second
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	prompt := req.FormattedPrompt
	if prompt == "" {
		prompt = fctx.FormatForCLI(req.System, req.Messages, req.Message)
	}

	args := append([]string{}, c.spec.ArgsPrefix...)
	usedModel := c.spec.Name
	if c.spec.SupportsModelFlag && strings.TrimSpace(req.Model) != "" && req.Model != c.spec.Name {
		args = append(args, "--model", strings.TrimSpace(req.Model))
		usedModel = strings.TrimSpace(req.Model)
	}

	switch {
	case c.spec.UseStdin:
	case c.spec.PromptFlag != "":
		args = append(args, c.spec.PromptFlag, prompt)
	default:
		args = append(args, prompt)
	}
	args = append(args, c.spec.ArgsSuffix...)

	workDir, dirErr := os.MkdirTemp("", "freeapi-cli-*")
	if dirErr != nil {
		return nil, fmt.Errorf("%s: create work dir: %w", c.spec.Name, dirErr)
	}
	defer os.RemoveAll(workDir)

	cmd := exec.CommandContext(runCtx, c.spec.Binary, args...)
	cmd.Dir = workDir
	if dir := os.Getenv("FREEAPI_AGENT_DIR"); dir != "" && c.spec.Name == "claude-cli" {
		cmd.Dir = dir
		for i := 0; i+1 < len(cmd.Args); i++ {
			if cmd.Args[i] == "--tools" {
				cmd.Args[i+1] = "Read,Edit,Write,Glob,Grep,Bash"
			}
		}
		cmd.Args = append(cmd.Args, "--permission-mode", "acceptEdits", "--allowedTools", "Read,Glob,Grep,Bash(go build:*),Bash(gofmt:*)")
	}
	if c.spec.UseStdin {
		cmd.Stdin = strings.NewReader(prompt)
	}

	var stdoutBuf, stderrBuf bytes.Buffer
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &stderrBuf

	err := cmd.Run()
	cleanOut := strings.TrimSpace(stripANSI(stdoutBuf.String()))
	cleanErr := strings.TrimSpace(stripANSI(stderrBuf.String()))

	if err != nil {
		return nil, fmt.Errorf("%s failed: %w (stderr: %s)", c.spec.Name, err, truncate(cleanErr, 300))
	}
	if cleanOut == "" {
		if containsErrorKeywords(cleanErr) {
			return nil, fmt.Errorf("%s returned empty stdout with error: %s", c.spec.Name, truncate(cleanErr, 300))
		}
		return nil, fmt.Errorf("%s returned empty output", c.spec.Name)
	}

	return &models.ChatResponse{
		Response: cleanOut,
		Content:  cleanOut,
		Provider: c.spec.Name,
		Model:    usedModel,
	}, nil
}

func stripANSI(s string) string {
	return ansiRegexp.ReplaceAllString(s, "")
}

func containsErrorKeywords(s string) bool {
	low := strings.ToLower(s)
	for _, kw := range []string{"rate limit", "quota", "429", "unauthorized", "login", "error"} {
		if strings.Contains(low, kw) {
			return true
		}
	}
	return false
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}
