package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

const Version = "0.1.0"

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Print saferouter version",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Printf("saferouter v%s\n", Version)
	},
}

func init() {
	rootCmd.AddCommand(versionCmd)
}
