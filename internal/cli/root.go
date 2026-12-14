// Package cli is the command line. It only parses, asks and prints: all work
// happens in core, on the server.
package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"berth/internal/agent"
	"berth/internal/remote"
)

// Version is set by the build script.
var Version = "dev"

var serverFlag string

// newRoot builds the command line.
func newRoot() *cobra.Command {
	root := &cobra.Command{
		Use:           "berth",
		Short:         "Deploy apps to your own small server",
		Version:       Version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.PersistentFlags().StringVar(&serverFlag, "server", "", "server name, user@host or address of a dashboard (default: the current server)")
	root.AddGroup(
		&cobra.Group{ID: "apps", Title: "Apps:"},
		&cobra.Group{ID: "config", Title: "App configuration:"},
		&cobra.Group{ID: "server", Title: "Server:"},
	)
	for group, cmds := range map[string][]*cobra.Command{
		"apps":   {deployCmd(), listCmd(), logsCmd(), tailCmd(), deploymentsCmd(), rollbackCmd(), restartCmd(), stopCmd(), startCmd(), removeCmd()},
		"config": {setCmd(), domainCmd(), envCmd(), secretCmd(), volumeCmd()},
		"server": {loginCmd(), logoutCmd(), setupCmd(), upgradeCmd(), serverCmd(), infoCmd(), caddyCmd(), dashboardCmd(), accountCmd()},
	} {
		for _, c := range cmds {
			c.GroupID = group
			root.AddCommand(c)
		}
	}
	root.AddCommand(agentCmd(), serveCmd())
	explain(root)
	return root
}

// Main runs the command line and returns the exit code.
func Main() int {
	err := newRoot().Execute()
	if err == nil {
		return 0
	}
	var failed *remote.Error
	if errors.As(err, &failed) && len(failed.Log) > 0 {
		fmt.Fprintf(os.Stderr, "\nLast output of the app:\n%s\n\n", indent(failed.Log))
	}
	fmt.Fprintln(os.Stderr, "Error:", err)
	if hint := appsHint(err); hint != "" {
		fmt.Fprintln(os.Stderr, hint)
	}
	return 1
}

// agentCmd is what the PC starts on the server.
func agentCmd() *cobra.Command {
	return &cobra.Command{
		Use: "agent", Hidden: true, Args: cobra.NoArgs,
		Run: func(*cobra.Command, []string) {
			// A dropped connection must not cut a deployment in half.
			signal.Ignore(syscall.SIGHUP, syscall.SIGPIPE)
			agent.Serve(context.Background(), os.Stdin, os.Stdout)
		},
	}
}

func onServer() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	_, err := os.Stat("/var/lib/berth/berth.db")
	return err == nil
}

// isLocal reports whether commands act on this machine.
func isLocal() (bool, error) {
	cfg, err := loadConfig()
	if err != nil {
		return false, err
	}
	t, err := cfg.target(serverFlag)
	return t == remote.Target(""), err
}

// call runs a method on the selected server.
func call(cmd *cobra.Command, method string, params, out any) error {
	return callPayload(cmd, method, params, nil, out)
}

func callPayload(cmd *cobra.Command, method string, params any, payload func(io.Writer) error, out any) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	t, err := cfg.target(serverFlag)
	if err != nil {
		return err
	}
	return t.Call(cmd.Context(), method, params, payload, remote.Handler{
		Event:  func(s string) { step("%s", s) },
		Output: func(b []byte) { os.Stdout.Write(b) },
	}, out)
}

// step prints progress. It goes to stderr to keep stdout clean for pipes.
func step(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "→ "+format+"\n", args...)
}

func done(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "✓ "+format+"\n", args...)
}

func indent(b []byte) string {
	lines := strings.Split(strings.TrimRight(string(b), "\r\n"), "\n")
	return "  " + strings.Join(lines, "\n  ")
}

func table(header string, rows func(w io.Writer)) {
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	fmt.Fprintln(w, header)
	rows(w)
	w.Flush()
}

func ago(unix int64) string {
	if unix == 0 {
		return "-"
	}
	d := time.Since(time.Unix(unix, 0))
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	}
	return fmt.Sprintf("%dd ago", int(d.Hours()/24))
}

func size(n int64) string {
	switch {
	case n >= 10<<30:
		return fmt.Sprintf("%d GB", n>>30)
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	}
	return fmt.Sprintf("%d MB", n>>20)
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// confirm asks before something that cannot be undone.
func confirm(question string) error {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return errors.New("this needs a confirmation: pass --yes")
	}
	fmt.Fprint(os.Stderr, question+" [y/N] ")
	var answer string
	fmt.Scanln(&answer)
	if a := strings.ToLower(answer); a != "y" && a != "yes" {
		return errors.New("cancelled")
	}
	return nil
}

// readSecret asks for a value without showing it, or reads it from a pipe.
func readSecret(prompt string) (string, error) {
	if fd := int(os.Stdin.Fd()); term.IsTerminal(fd) {
		fmt.Fprint(os.Stderr, prompt)
		b, err := term.ReadPassword(fd)
		fmt.Fprintln(os.Stderr)
		return string(b), err
	}
	b, err := io.ReadAll(os.Stdin)
	b = bytes.TrimSuffix(b, []byte("\n"))
	return string(bytes.TrimSuffix(b, []byte("\r"))), err
}

func trigger() string {
	if os.Getenv("GITHUB_ACTIONS") == "true" {
		return "github"
	}
	return "cli"
}
