package cmd

import (
	"context"
	"fmt"
	"os"
	"text/tabwriter"

	"saferouter/internal/config"
	"saferouter/internal/models"
	"saferouter/internal/provider"

	"github.com/spf13/cobra"
)

var scanCmd = &cobra.Command{
	Use:   "scan",
	Short: "Probe local Ollama/LM Studio and validate configured official API keys",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load(cfgFile)
		if err != nil {
			return err
		}
		reg := provider.NewRegistry(cfg)
		printScanTable(reg.Statuses(context.Background(), cfg))
		return nil
	},
}

func init() {
	rootCmd.AddCommand(scanCmd)
}

func printScanTable(statuses []models.ProviderStatus) {
	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "PROVIDER\tTIER\tENABLED\tAVAILABLE\tRPM\tMODEL")
	for _, st := range statuses {
		rpm := "unlimited"
		if st.RPMLimit > 0 {
			rpm = fmt.Sprintf("%d", st.RPMLimit)
		}
		fmt.Fprintf(w, "%s\t%s\t%v\t%v\t%s\t%s\n", st.Name, st.Tier, st.Enabled, st.Available, rpm, st.Model)
	}
	w.Flush()
}
