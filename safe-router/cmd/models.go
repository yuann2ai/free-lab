package cmd

import (
	"context"
	"fmt"
	"os"
	"text/tabwriter"

	"saferouter/internal/config"
	"saferouter/internal/provider"

	"github.com/spf13/cobra"
)

var modelsCmd = &cobra.Command{
	Use:   "models",
	Short: "List local Ollama/LM Studio models and configured API models",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load(cfgFile)
		if err != nil {
			return err
		}
		reg := provider.NewRegistry(cfg)
		ctx := context.Background()
		w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, "PROVIDER\tTIER\tMODEL\tAVAILABLE")
		for _, p := range reg.OrderedProviders() {
			avail := p.IsAvailable(ctx)
			model := p.Model()
			if rl, ok := p.(*provider.RateLimitedProvider); ok {
				if local, ok := rl.Inner().(*provider.LocalLLMProvider); ok && avail {
					if discovered, err := local.DiscoverModels(ctx); err == nil && len(discovered) > 0 {
						for _, m := range discovered {
							fmt.Fprintf(w, "%s\t%s\t%s\t%v\n", p.Name(), p.Tier(), m, avail)
						}
						continue
					}
				}
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%v\n", p.Name(), p.Tier(), model, avail)
		}
		w.Flush()
		return nil
	},
}

func init() {
	rootCmd.AddCommand(modelsCmd)
}
