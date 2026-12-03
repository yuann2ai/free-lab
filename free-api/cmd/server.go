package cmd

import (
	"fmt"
	"net/http"

	"freeapi/internal/server"

	"github.com/spf13/cobra"
)

var (
	serverHost string
	serverPort int
)

var serverCmd = &cobra.Command{
	Use:   "server",
	Short: "Start the local HTTP API gateway",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, store, reg, rot, _, err := loadRuntime()
		if err != nil {
			return err
		}
		defer store.Close()

		srv := server.NewServer(cfg, reg, rot, store)
		addr := fmt.Sprintf("%s:%d", serverHost, serverPort)
		fmt.Printf("Free-API HTTP Gateway listening on http://%s (Swagger UI: http://%s/swagger)\n", addr, addr)
		return http.ListenAndServe(addr, srv.Handler())
	},
}

func init() {
	serverCmd.Flags().StringVar(&serverHost, "host", "127.0.0.1", "HTTP bind host")
	serverCmd.Flags().IntVar(&serverPort, "port", 8080, "HTTP bind port")
	rootCmd.AddCommand(serverCmd)
}
