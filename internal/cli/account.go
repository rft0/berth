package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"berth/internal/core"
	"berth/internal/proto"
	"berth/internal/store"
)

func accountCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "account", Short: "Manage who can log in"}
	var admin bool
	add := &cobra.Command{
		Use:   "add <username>",
		Short: "Create an account",
		Long: `Create an account for the dashboard and for ` + "`berth login`" + `. Every account can
manage all apps. Only admins can manage accounts and edit the Caddy config.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name, err := core.CleanAccount(args[0])
			if err != nil {
				return err
			}
			password, err := newPassword()
			if err != nil {
				return err
			}
			if err := call(cmd, "account.add", proto.Account{Name: name, Password: password, Admin: admin}, nil); err != nil {
				return err
			}
			done("Added %s", name)
			return nil
		},
	}
	add.Flags().BoolVar(&admin, "admin", false, "may also manage accounts and the Caddy config")

	cmd.AddCommand(add, &cobra.Command{
		Use: "ls", Short: "List accounts", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			var accounts []store.Account
			if err := call(cmd, "account.list", nil, &accounts); err != nil {
				return err
			}
			table("USERNAME\tTYPE\tADDED", func(w io.Writer) {
				for _, a := range accounts {
					kind := "member"
					if a.Admin {
						kind = "admin"
					}
					fmt.Fprintf(w, "%s\t%s\t%s\n", a.Name, kind, ago(a.CreatedAt))
				}
			})
			return nil
		},
	}, &cobra.Command{
		Use: "password <username>", Short: "Set a new password and log the account out", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			password, err := newPassword()
			if err != nil {
				return err
			}
			if err := call(cmd, "account.password", proto.Account{Name: args[0], Password: password}, nil); err != nil {
				return err
			}
			done("Password changed")
			return nil
		},
	}, &cobra.Command{
		Use: "rm <username>", Short: "Delete an account and log it out", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := call(cmd, "account.remove", proto.Account{Name: args[0]}, nil); err != nil {
				return err
			}
			done("Removed %s", args[0])
			return nil
		},
	})
	return cmd
}

// caller runs a method on one server.
type caller func(method string, params, out any) error

// ensureAdmin asks for the first admin account, if there is none yet. It reports
// whether there is one now: without a terminal nobody can answer.
func ensureAdmin(call caller) (bool, error) {
	var accounts []store.Account
	if err := call("account.list", nil, &accounts); err != nil {
		return false, err
	}
	if slices.ContainsFunc(accounts, func(a store.Account) bool { return a.Admin }) {
		return true, nil
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return false, nil
	}
	fmt.Fprintln(os.Stderr, "Create your admin account for the dashboard.")
	var name string
	for name == "" {
		answer, err := ask("Username: ")
		if err != nil {
			return false, err
		}
		if name, err = core.CleanAccount(answer); err != nil {
			step("%v", err)
		}
	}
	password, err := newPassword()
	if err != nil {
		return false, err
	}
	if err := call("account.add", proto.Account{Name: name, Password: password, Admin: true}, nil); err != nil {
		return false, err
	}
	done("Added %s", name)
	return true, nil
}

// ask reads one line from the terminal. It reads byte by byte, so that nothing
// typed ahead gets lost for the next question.
func ask(prompt string) (string, error) {
	fmt.Fprint(os.Stderr, prompt)
	var line []byte
	for b := make([]byte, 1); ; {
		n, err := os.Stdin.Read(b)
		if n == 1 && b[0] == '\n' {
			return strings.TrimSpace(string(line)), nil
		}
		line = append(line, b[:n]...)
		if err != nil {
			return "", errors.Join(errors.New("no answer"), err)
		}
	}
}

// newPassword asks twice on a terminal until the password is good, and takes a
// pipe at its word.
func newPassword() (string, error) {
	terminal := term.IsTerminal(int(os.Stdin.Fd()))
	for {
		first, err := readSecret("Password, at least 12 characters: ")
		if err != nil {
			return "", err
		}
		if err = core.CheckNewPassword(first); err == nil && terminal {
			var second string
			if second, err = readSecret("Once more: "); err != nil {
				return "", err
			}
			if first != second {
				err = errors.New("the two passwords are not the same")
			}
		}
		if err == nil || !terminal {
			return first, err
		}
		step("%v", err)
	}
}
