package cli

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"berth/internal/remote"
)

func loginCmd() *cobra.Command {
	var name string
	cmd := &cobra.Command{
		Use:   "login [dashboard]",
		Short: "Log in to a server with your berth account",
		Long: `Log in to the dashboard of a server with your username and password. After that
all commands, deployments too, go through the dashboard and need no SSH.

This PC keeps a login for 90 days, never the password. Without an address, this
logs in to the current server again.`,
		Example: `  berth login berth.example.com`,
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			address := ""
			if len(args) == 1 {
				address = args[0]
			} else if address, err = cfg.dashboard(serverFlag); err != nil {
				return err
			}
			url, err := remote.CleanURL(address)
			if err != nil {
				return err
			}
			if name == "" {
				name = cfg.nameOf(url)
			}
			if err := cfg.checkNew(name, url); err != nil {
				return err
			}
			d := &remote.Dashboard{URL: url}
			if err := d.Check(cmd.Context()); err != nil {
				return err
			}
			username, err := ask("Username: ")
			if err != nil {
				return err
			}
			password, err := readSecret("Password: ")
			if err != nil {
				return err
			}
			if username, err = d.Login(cmd.Context(), username, password); err != nil {
				return err
			}
			old := cfg.Logins[url]
			cfg.Logins[url] = d.Token
			if err := cfg.add(name, url); err != nil {
				return err
			}
			if old != "" {
				// Best effort: it may have run out long ago.
				(&remote.Dashboard{URL: url, Token: old}).Logout(cmd.Context())
			}
			done("Logged in to %s as %s", url, username)
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "short name for this server (default: its domain)")
	return cmd
}

func logoutCmd() *cobra.Command {
	return &cobra.Command{
		Use: "logout", Short: "Log out of a server on this PC", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			url, err := cfg.dashboard(serverFlag)
			if err != nil {
				return err
			}
			token := cfg.Logins[url]
			if token == "" {
				return fmt.Errorf("you are not logged in to %s", url)
			}
			delete(cfg.Logins, url)
			if err := cfg.save(); err != nil {
				return err
			}
			if err := (&remote.Dashboard{URL: url, Token: token}).Logout(cmd.Context()); err != nil {
				fmt.Fprintln(os.Stderr, "The login is gone from this PC, but the server did not hear about it.")
				return err
			}
			done("Logged out of %s", url)
			return nil
		},
	}
}

// dashboard is the address of the server that flag names, or of the current one.
func (c *config) dashboard(flag string) (string, error) {
	name := flag
	if name == "" {
		name = c.Current
	}
	host, ok := c.Servers[name]
	if !ok {
		host = flag
	}
	if host == "" {
		return "", errors.New("which dashboard? Run `berth login <its domain>`")
	}
	if !remote.IsURL(host) {
		return "", fmt.Errorf("%s is connected over SSH: run `berth login <domain of its dashboard>`", name)
	}
	return host, nil
}
