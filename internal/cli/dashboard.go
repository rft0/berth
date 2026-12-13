package cli

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"berth/internal/core"
	"berth/internal/proto"
	"berth/internal/web"
)

// serveCmd is what systemd runs on the server.
func serveCmd() *cobra.Command {
	var addr string
	cmd := &cobra.Command{
		Use: "serve", Hidden: true, Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			c, err := core.Open()
			if err != nil {
				return err
			}
			defer c.Close()
			return web.Serve(ctx, c, addr)
		},
	}
	cmd.Flags().StringVar(&addr, "addr", fmt.Sprintf("127.0.0.1:%d", core.DashboardPort), "address to listen on")
	return cmd
}

func dashboardCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "dashboard", Short: "Turn the web dashboard on or off"}
	cmd.AddCommand(&cobra.Command{
		Use: "on <domain>", Short: "Start the dashboard on a domain", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			server := func(method string, params, out any) error { return call(cmd, method, params, out) }
			if _, err := ensureAdmin(server); err != nil {
				return err
			}
			if err := call(cmd, "dashboard.enable", proto.Dashboard{Host: args[0]}, nil); err != nil {
				return err
			}
			done("The dashboard is on. The DNS record of %s must point to the server", args[0])
			fmt.Println("https://" + args[0])
			return nil
		},
	}, &cobra.Command{
		Use: "off", Short: "Stop the dashboard", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := call(cmd, "dashboard.disable", nil, nil); err != nil {
				return err
			}
			done("The dashboard is off")
			return nil
		},
	})
	return cmd
}
