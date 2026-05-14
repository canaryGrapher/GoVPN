// Package main is the GoVPN entrypoint.
// Subcommands: govpn server, govpn client.
package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/yash/govpn/internal/client"
	gologger "github.com/yash/govpn/internal/log"
	"github.com/yash/govpn/internal/server"
)

var (
	logLevel string
)

func main() {
	root := &cobra.Command{
		Use:   "govpn",
		Short: "GoVPN — a from-scratch VPN written in Go",
	}
	root.PersistentFlags().StringVar(&logLevel, "log-level", "info", "log level (debug, info, warn, error)")

	root.AddCommand(serverCmd())
	root.AddCommand(clientCmd())

	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func serverCmd() *cobra.Command {
	cfg := server.Config{}
	cmd := &cobra.Command{
		Use:   "server",
		Short: "Run the GoVPN server",
		RunE: func(cmd *cobra.Command, args []string) error {
			gologger.Init(logLevel)
			return server.Run(cmd.Context(), cfg)
		},
	}
	cmd.Flags().StringVar(&cfg.Listen, "listen", ":51820", "TCP listen address")
	cmd.Flags().StringVar(&cfg.Subnet, "subnet", "10.8.0.0/24", "VPN subnet for client IP allocation")
	cmd.Flags().StringVar(&cfg.TunName, "tun", "tun0", "TUN device name")
	return cmd
}

func clientCmd() *cobra.Command {
	cfg := client.Config{}
	cmd := &cobra.Command{
		Use:   "client",
		Short: "Run the GoVPN client",
		RunE: func(cmd *cobra.Command, args []string) error {
			gologger.Init(logLevel)
			return client.Run(cmd.Context(), cfg)
		},
	}
	cmd.Flags().StringVar(&cfg.Server, "server", "", "server address host:port")
	cmd.Flags().StringVar(&cfg.TunName, "tun", "tun0", "TUN device name")
	_ = cmd.MarkFlagRequired("server")
	return cmd
}
