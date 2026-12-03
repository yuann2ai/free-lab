package cmd

import (
	"fmt"

	"saferouter/internal/config"
	sctx "saferouter/internal/context"

	"github.com/spf13/cobra"
)

var historyCmd = &cobra.Command{
	Use:   "history",
	Short: "Manage conversation history",
}

var historyListCmd = &cobra.Command{
	Use:   "list",
	Short: "List recent conversations",
	RunE: func(cmd *cobra.Command, args []string) error {
		store, err := sctx.NewStore(config.DefaultDBPath())
		if err != nil {
			return err
		}
		defer store.Close()
		convs, err := store.ListConversations(30)
		if err != nil {
			return err
		}
		for _, c := range convs {
			fmt.Printf("%s\t%s\t%s\n", c.ID, c.UpdatedAt.Format("2006-01-02 15:04"), c.Title)
		}
		return nil
	},
}

var historyShowCmd = &cobra.Command{
	Use:   "show <id>",
	Short: "Show messages in a conversation",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		store, err := sctx.NewStore(config.DefaultDBPath())
		if err != nil {
			return err
		}
		defer store.Close()
		msgs, err := store.GetRecentMessages(args[0], 100)
		if err != nil {
			return err
		}
		for _, m := range msgs {
			meta := ""
			if m.Provider != "" {
				meta = fmt.Sprintf(" (%s/%s)", m.Provider, m.Model)
			}
			fmt.Printf("[%s%s]: %s\n\n", m.Role, meta, m.Content)
		}
		return nil
	},
}

var historyDeleteCmd = &cobra.Command{
	Use:   "delete <id>",
	Short: "Delete a conversation",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		store, err := sctx.NewStore(config.DefaultDBPath())
		if err != nil {
			return err
		}
		defer store.Close()
		return store.DeleteConversation(args[0])
	},
}

var historyClearCmd = &cobra.Command{
	Use:   "clear",
	Short: "Clear all conversation history",
	RunE: func(cmd *cobra.Command, args []string) error {
		store, err := sctx.NewStore(config.DefaultDBPath())
		if err != nil {
			return err
		}
		defer store.Close()
		return store.ClearConversations()
	},
}

func init() {
	historyCmd.AddCommand(historyListCmd, historyShowCmd, historyDeleteCmd, historyClearCmd)
	rootCmd.AddCommand(historyCmd)
}
