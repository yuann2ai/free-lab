package cmd

import (
	"fmt"
	"os"
	"text/tabwriter"

	"freeapi/internal/config"
	"freeapi/internal/models"
	"freeapi/internal/provider"

	"github.com/spf13/cobra"
)

var scanCmd = &cobra.Command{
	Use:   "scan",
	Short: "Detect installed AI CLIs in PATH and configured API providers",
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

func init() {
	rootCmd.AddCommand(scanCmd)
}

func printScanTable(statuses []models.ProviderStatus) {
	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "PROVIDER\tTYPE\tENABLED\tAVAILABLE\tDETAIL")
	for _, st := range statuses {
		detail := st.Model
		if st.Type == "cli" {
			if st.Detail != "" {
				detail = st.Detail
			} else {
				detail = "not found in PATH"
			}
		}
		fmt.Fprintf(w, "%s\t%s\t%v\t%v\t%s\n", st.Name, st.Type, st.Enabled, st.Available, detail)
	}
	w.Flush()
}
