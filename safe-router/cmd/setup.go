package cmd

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"saferouter/internal/config"

	"github.com/spf13/cobra"
)

var setupCmd = &cobra.Command{
	Use:   "setup",
	Short: "Interactive setup wizard for local LLM endpoints and official API keys",
	RunE: func(cmd *cobra.Command, args []string) error {
		path := cfgFile
		if path == "" {
			path = config.DefaultConfigPath()
		}
		cfg, err := config.Load(path)
		if err != nil {
			return err
		}

		reader := bufio.NewReader(os.Stdin)
		fmt.Println("Safe-Router Setup Wizard (press Enter to keep existing value)")

		for _, name := range []string{"ollama", "lmstudio"} {
			pc := cfg.Providers[name]
			fmt.Printf("%s base_url (%s): ", name, pc.BaseURL)
			val, _ := reader.ReadString('\n')
			val = strings.TrimSpace(val)
			if val != "" {
				pc.BaseURL = val
				cfg.Providers[name] = pc
			}
		}

		apiProviders := []string{"gemini", "groq", "cerebras", "mistral", "openrouter", "github", "cloudflare", "cohere"}
		for _, name := range apiProviders {
			pc := cfg.Providers[name]
			masked := "(unset)"
			if pc.APIKey != "" {
				masked = "(configured)"
			}
			fmt.Printf("%s API key %s: ", name, masked)
			val, _ := reader.ReadString('\n')
			val = strings.TrimSpace(val)
			if val != "" {
				pc.APIKey = val
				pc.Enabled = true
				cfg.Providers[name] = pc
			}
			if name == "cloudflare" && pc.APIKey != "" {
				fmt.Printf("cloudflare account_id (%s): ", pc.AccountID)
				acc, _ := reader.ReadString('\n')
				acc = strings.TrimSpace(acc)
				if acc != "" {
					pc.AccountID = acc
					cfg.Providers[name] = pc
				}
			}
		}

		if err := config.Save(path, cfg); err != nil {
			return err
		}
		fmt.Printf("Saved configuration to %s\n", path)
		return nil
	},
}

func init() {
	rootCmd.AddCommand(setupCmd)
}
