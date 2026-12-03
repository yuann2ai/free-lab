package cmd

import (
	"context"
	"fmt"
	"strings"

	sctx "saferouter/internal/context"
	"saferouter/internal/models"

	"github.com/spf13/cobra"
)

var (
	chatConvID   string
	chatProvider string
	chatModel    string
	chatSystem   string
	chatRaw      bool
)

var chatCmd = &cobra.Command{
	Use:   "chat [prompt]",
	Short: "Send a chat message through Safe-Router",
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
		if prompt == "" {
			return fmt.Errorf("prompt is required (pass as argument or via stdin)")
		}
		return runChat(prompt, chatConvID, chatProvider, chatModel, chatSystem, chatRaw)
	},
}

func init() {
	chatCmd.Flags().StringVarP(&chatConvID, "conversation", "c", "", "conversation ID to continue")
	chatCmd.Flags().StringVarP(&chatProvider, "provider", "p", "", "explicit provider name")
	chatCmd.Flags().StringVarP(&chatModel, "model", "m", "", "model override")
	chatCmd.Flags().StringVar(&chatSystem, "system", "", "system prompt override")
	chatCmd.Flags().BoolVar(&chatRaw, "raw", false, "print only the response content")
	rootCmd.AddCommand(chatCmd)
}

func runChat(prompt, convID, provName, modelName, systemPrompt string, raw bool) error {
	cfg, store, _, rot, _, err := loadRuntime()
	if err != nil {
		return err
	}
	defer store.Close()

	if systemPrompt == "" {
		systemPrompt = cfg.DefaultSystemPrompt
	}

	convID, err = store.EnsureConversation(convID, prompt)
	if err != nil {
		return err
	}

	mgr := sctx.NewManager(store, cfg.MaxContextMessages)
	msgs, err := mgr.BuildMessages(convID, systemPrompt, prompt)
	if err != nil {
		return err
	}

	req := models.ChatRequest{
		Message:        prompt,
		Messages:       msgs,
		ConversationID: convID,
		Provider:       provName,
		Model:          modelName,
		System:         systemPrompt,
	}

	resp, err := rot.Execute(context.Background(), req)
	if err != nil {
		return err
	}

	_ = store.AddMessage(convID, "user", prompt, "", "")
	_ = store.AddMessage(convID, "assistant", resp.Content, resp.Provider, resp.Model)

	if raw {
		fmt.Println(resp.Content)
	} else {
		fmt.Printf("[%s/%s | conv:%s | %dms]\n%s\n", resp.Provider, resp.Model, convID, resp.ElapsedMs, resp.Content)
	}
	return nil
}
