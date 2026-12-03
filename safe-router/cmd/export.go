package cmd

import (
	"fmt"

	"saferouter/internal/config"
	sctx "saferouter/internal/context"

	"github.com/spf13/cobra"
)

var exportCmd = &cobra.Command{
	Use:   "export <id>",
	Short: "Export a conversation to Markdown",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		store, err := sctx.NewStore(config.DefaultDBPath())
		if err != nil {
			return err
		}
		defer store.Close()
		msgs, err := store.GetRecentMessages(args[0], 1000)
		if err != nil {
			return err
		}
		fmt.Printf("# Conversation %s\n\n", args[0])
		for _, m := range msgs {
			switch m.Role {
			case "user":
				fmt.Printf("**User:** %s\n\n", m.Content)
			case "assistant":
				if m.Provider != "" {
					fmt.Printf("**Assistant (via %s/%s):** %s\n\n", m.Provider, m.Model, m.Content)
				} else {
					fmt.Printf("**Assistant:** %s\n\n", m.Content)
				}
			default:
				fmt.Printf("**%s:** %s\n\n", m.Role, m.Content)
			}
		}
		return nil
	},
}

func init() {
	rootCmd.AddCommand(exportCmd)
}
