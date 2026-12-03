package cmd

import (
	"context"
	"fmt"
	"time"

	"freeapi/internal/config"
	"freeapi/internal/models"
	"freeapi/internal/provider"

	"github.com/spf13/cobra"
)

var providersCmd = &cobra.Command{
	Use:   "providers",
	Short: "List or test configured providers",
}

var providersListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all providers and availability",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load(cfgFile)
		if err != nil {
			return err
		}
		reg := provider.NewRegistry(cfg)
		printScanTable(reg.Statuses(cfg))
		return nil
	},
}

var providersTestCmd = &cobra.Command{
	Use:   "test",
	Short: "Send a lightweight ping prompt to each available provider",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load(cfgFile)
		if err != nil {
			return err
		}
		reg := provider.NewRegistry(cfg)
		avail := reg.AvailableProviders()
		if len(avail) == 0 {
			fmt.Println("No available providers found.")
			return nil
		}
		for _, p := range avail {
			start := time.Now()
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			_, err := p.Chat(ctx, models.ChatRequest{
				Message:         "Reply with just the word pong.",
				FormattedPrompt: "Reply with just the word pong.",
			})
			cancel()
			ms := time.Since(start).Milliseconds()
			if err != nil {
				fmt.Printf("%-14s FAIL (%dms): %v\n", p.Name(), ms, err)
			} else {
				fmt.Printf("%-14s PASS (%dms)\n", p.Name(), ms)
			}
		}
		return nil
	},
}

func init() {
	providersCmd.AddCommand(providersListCmd, providersTestCmd)
	rootCmd.AddCommand(providersCmd)
}
