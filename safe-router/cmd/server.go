package cmd

import (
	"fmt"
	"net/http"

	"saferouter/internal/config"
	"saferouter/internal/server"

	"github.com/spf13/cobra"
)

var (
	serverHost string
	serverPort int
)

var serverCmd = &cobra.Command{
	Use:   "server",
	Short: "Start the loopback OpenAI-compatible HTTP gateway",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, store, reg, rot, _, err := loadRuntime()
		if err != nil {
			return err
		}
		defer store.Close()

		host := cfg.Server.Host
		if cmd.Flags().Changed("host") {
			host = serverHost
		}
		port := cfg.Server.Port
		if cmd.Flags().Changed("port") {
			port = serverPort
		}

		if err := config.ValidateBindAddress(host, cfg.Server.LocalAPIKey); err != nil {
			return err
		}

		srv := server.NewServer(cfg, reg, rot, store)
		addr := fmt.Sprintf("%s:%d", host, port)
		fmt.Printf("Safe-Router OpenAI-compatible gateway listening on http://%s (Swagger UI: http://%s/swagger)\n", addr, addr)
		return http.ListenAndServe(addr, srv.Handler())
	},
}

func init() {
	serverCmd.Flags().StringVar(&serverHost, "host", "127.0.0.1", "HTTP bind host")
	serverCmd.Flags().IntVar(&serverPort, "port", 8080, "HTTP bind port")
	rootCmd.AddCommand(serverCmd)
}
