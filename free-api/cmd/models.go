package cmd

import (
	"fmt"
	"os"
	"text/tabwriter"

	"freeapi/internal/config"
	"freeapi/internal/provider"

	"github.com/spf13/cobra"
)

var modelsCmd = &cobra.Command{
	Use:   "models",
	Short: "List configured models per provider",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load(cfgFile)
		if err != nil {
			return err
		}
		reg := provider.NewRegistry(cfg)
		w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, "PROVIDER\tTYPE\tMODEL\tAVAILABLE")
		for _, p := range reg.AllProviders() {
			fmt.Fprintf(w, "%s\t%s\t%s\t%v\n", p.Name(), p.Type(), p.Model(), p.IsAvailable())
		}
		w.Flush()
		return nil
	},
}

func init() {
	rootCmd.AddCommand(modelsCmd)
}
