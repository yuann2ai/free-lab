package cmd

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"saferouter/internal/config"
	sctx "saferouter/internal/context"
	"saferouter/internal/models"
	"saferouter/internal/provider"

	"github.com/spf13/cobra"
)

var cfgFile string

var rootCmd = &cobra.Command{
	Use:   "saferouter [prompt]",
	Short: "ToS-compliant local AI gateway and CLI for local LLMs & official free-tier APIs",
	Args:  cobra.ArbitraryArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		stdinText := readStdinIfPiped()
		prompt := strings.TrimSpace(strings.Join(args, " "))
		if stdinText != "" {
			if prompt != "" {
				prompt = stdinText + "\n\n" + prompt
			} else {
				prompt = stdinText
			}
		}
		if prompt != "" {
			return runChat(prompt, "", "", "", "", false)
		}
		return runREPL()
	},
}

func Execute() error {
	return rootCmd.Execute()
}

func init() {
	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default ~/.config/saferouter/config.yaml)")
}

func loadRuntime() (*config.Config, *sctx.Store, *provider.Registry, *provider.Rotator, *slog.Logger, error) {
	cfg, err := config.Load(cfgFile)
	if err != nil {
		return nil, nil, nil, nil, nil, err
	}
	logger := initLogger(cfg)
	store, err := sctx.NewStore(config.DefaultDBPath())
	if err != nil {
		return nil, nil, nil, nil, nil, err
	}
	reg := provider.NewRegistry(cfg)
	rot := provider.NewRotator(reg, logger)
	return cfg, store, reg, rot, logger, nil
}

func initLogger(cfg *config.Config) *slog.Logger {
	logPath := config.ExpandPath(cfg.LogPath)
	if logPath == "" {
		return slog.New(slog.NewJSONHandler(io.Discard, nil))
	}
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return slog.New(slog.NewJSONHandler(io.Discard, nil))
	}
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return slog.New(slog.NewJSONHandler(io.Discard, nil))
	}
	level := slog.LevelInfo
	switch strings.ToLower(cfg.LogLevel) {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	}
	return slog.New(slog.NewJSONHandler(f, &slog.HandlerOptions{Level: level}))
}

func readStdinIfPiped() string {
	stat, err := os.Stdin.Stat()
	if err != nil {
		return ""
	}
	if (stat.Mode() & os.ModeCharDevice) == 0 {
		data, err := io.ReadAll(os.Stdin)
		if err == nil {
			return strings.TrimSpace(string(data))
		}
	}
	return ""
}

func runREPL() error {
	cfg, store, reg, rot, _, err := loadRuntime()
	if err != nil {
		return err
	}
	defer store.Close()

	mgr := sctx.NewManager(store, cfg.MaxContextMessages)
	convID := ""
	activeModel := ""
	scanner := bufio.NewScanner(os.Stdin)

	fmt.Println("Safe-Router Interactive REPL (type /help or /quit to exit)")
	for {
		fmt.Print("you> ")
		if !scanner.Scan() {
			break
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		switch {
		case line == "/quit" || line == "/exit":
			return nil
		case line == "/new":
			id, err := store.CreateConversation("REPL Session")
			if err != nil {
				fmt.Printf("error: %v\n", err)
				continue
			}
			convID = id
			fmt.Printf("Started new conversation: %s\n", convID)
		case line == "/last":
			id, err := store.LatestConversationID()
			if err != nil {
				fmt.Println("No previous conversation found.")
				continue
			}
			convID = id
			fmt.Printf("Switched to conversation: %s\n", convID)
		case line == "/history":
			convs, err := store.ListConversations(10)
			if err != nil {
				fmt.Printf("error: %v\n", err)
				continue
			}
			for _, c := range convs {
				fmt.Printf("- %s  %s\n", c.ID, c.Title)
			}
		case line == "/status":
			printScanTable(reg.Statuses(context.Background(), cfg))
		case strings.HasPrefix(line, "/model"):
			parts := strings.Fields(line)
			if len(parts) > 1 {
				activeModel = parts[1]
				fmt.Printf("Model override set to: %s\n", activeModel)
			} else {
				fmt.Printf("Current model override: %q\n", activeModel)
			}
		case line == "/help":
			fmt.Println("Commands: /new, /last, /history, /status, /model [name], /quit")
		default:
			if convID == "" {
				id, err := store.CreateConversation(line)
				if err != nil {
					fmt.Printf("error: %v\n", err)
					continue
				}
				convID = id
			}
			msgs, err := mgr.BuildMessages(convID, cfg.DefaultSystemPrompt, line)
			if err != nil {
				fmt.Printf("error: %v\n", err)
				continue
			}
			req := models.ChatRequest{
				Message:        line,
				Messages:       msgs,
				ConversationID: convID,
				Model:          activeModel,
				System:         cfg.DefaultSystemPrompt,
			}
			resp, err := rot.Execute(context.Background(), req)
			if err != nil {
				fmt.Printf("error: %v\n", err)
				continue
			}
			_ = store.AddMessage(convID, "user", line, "", "")
			_ = store.AddMessage(convID, "assistant", resp.Content, resp.Provider, resp.Model)
			fmt.Printf("\n[%s/%s | %dms]\n%s\n\n", resp.Provider, resp.Model, resp.ElapsedMs, resp.Content)
		}
	}
	return scanner.Err()
}
