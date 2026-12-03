package cmd

import (
	"context"
	"fmt"
	"strings"

	fctx "freeapi/internal/context"
	"freeapi/internal/models"

	"github.com/spf13/cobra"
)

var (
	chatConvID   string
	chatProvider string
	chatSystem   string
	chatRaw      bool
	chatNoStream bool
)

var chatCmd = &cobra.Command{
	Use:   "chat [prompt]",
	Short: "Send a chat message with automatic fallback",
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
		return runChat(prompt, chatConvID, chatProvider, chatSystem, chatRaw, chatNoStream)
	},
}

func init() {
	chatCmd.Flags().StringVarP(&chatConvID, "conversation", "c", "", "conversation ID to continue")
	chatCmd.Flags().StringVarP(&chatProvider, "provider", "p", "", "explicit provider name")
	chatCmd.Flags().StringVar(&chatSystem, "system", "", "system prompt override")
	chatCmd.Flags().BoolVar(&chatRaw, "raw", false, "print only the response content")
	chatCmd.Flags().BoolVar(&chatNoStream, "no-stream", false, "disable streaming output")
	rootCmd.AddCommand(chatCmd)
}

func runChat(prompt, convID, provName, systemPrompt string, raw, noStream bool) error {
	_ = noStream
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

	mgr := fctx.NewManager(store, cfg.MaxContextMessages)
	msgs, err := mgr.BuildMessages(convID, systemPrompt, prompt)
	if err != nil {
		return err
	}

	req := models.ChatRequest{
		Message:         prompt,
		Messages:        msgs,
		FormattedPrompt: fctx.FormatForCLI(systemPrompt, msgs, prompt),
		ConversationID:  convID,
		Provider:        provName,
		System:          systemPrompt,
		Raw:             raw,
		NoStream:        noStream,
	}

	resp, err := rot.Execute(context.Background(), req)
	if err != nil {
		return err
	}

	_ = store.AddMessage(convID, "user", prompt, "")
	_ = store.AddMessage(convID, "assistant", resp.Content, resp.Provider)

	if raw {
		fmt.Println(resp.Content)
	} else {
		fmt.Printf("[%s | conv:%s | %dms]\n%s\n", resp.Provider, convID, resp.ElapsedMs, resp.Content)
	}
	return nil
}
