package cmd

import (
	"fmt"
	"strconv"

	"saferouter/internal/config"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "View or update Safe-Router configuration",
}

var configListCmd = &cobra.Command{
	Use:   "list",
	Short: "Print active configuration as YAML",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load(cfgFile)
		if err != nil {
			return err
		}
		out, err := yaml.Marshal(cfg)
		if err != nil {
			return err
		}
		fmt.Print(string(out))
		return nil
	},
}

var configSetCmd = &cobra.Command{
	Use:   "set <key> <value>",
	Short: "Set a top-level configuration key",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		path := cfgFile
		if path == "" {
			path = config.DefaultConfigPath()
		}
		cfg, err := config.Load(path)
		if err != nil {
			return err
		}
		key, val := args[0], args[1]
		switch key {
		case "default_system_prompt":
			cfg.DefaultSystemPrompt = val
		case "max_context_messages":
			n, err := strconv.Atoi(val)
			if err != nil {
				return err
			}
			cfg.MaxContextMessages = n
		case "timeout_seconds":
			n, err := strconv.Atoi(val)
			if err != nil {
				return err
			}
			cfg.TimeoutSeconds = n
		case "log_level":
			cfg.LogLevel = val
		case "log_path":
			cfg.LogPath = val
		case "server.local_api_key":
			cfg.Server.LocalAPIKey = val
		default:
			return fmt.Errorf("unknown config key: %s", key)
		}
		if err := config.Save(path, cfg); err != nil {
			return err
		}
		fmt.Printf("Updated %s in %s\n", key, path)
		return nil
	},
}

func init() {
	configCmd.AddCommand(configListCmd, configSetCmd)
	rootCmd.AddCommand(configCmd)
}
