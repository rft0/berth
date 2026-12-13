package cli

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"berth/internal/core"
	"berth/internal/proto"
	"berth/internal/remote"
)

func setupCmd() *cobra.Command {
	var name string
	cmd := &cobra.Command{
		Use:   "setup [user@host]",
		Short: "Prepare a server: install berth, Docker and Caddy",
		Long: `Prepare a Debian or Ubuntu server and remember it as the current one. You need
SSH access as root, or as a user with passwordless sudo. The first time it asks
for the username and password of your admin account for the dashboard. Running it
again is harmless.

On the server itself, run it as root and without an address.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return setupHere(cmd)
			}
			host := args[0]
			if err := remote.CheckHost(host); err != nil {
				return err
			}
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			if err := cfg.checkNew(name, host); err != nil {
				return err
			}
			t := remote.Target(host)
			if err := installBinary(cmd, t); err != nil {
				return err
			}
			if err := runSetup(cmd, t); err != nil {
				return err
			}
			if err := cfg.add(name, host); err != nil {
				return err
			}
			done("%s is ready. Run `berth deploy` in a project folder", host)
			return nil
		},
	}
	cmd.Flags().StringVar(&name, "name", "default", "short name for this server")
	return cmd
}

// setupHere prepares this machine, which is how install.sh uses it.
func setupHere(cmd *cobra.Command) error {
	if runtime.GOOS != "linux" {
		return errors.New("which server? Run `berth setup user@host`")
	}
	if err := runSetup(cmd, ""); err != nil {
		return err
	}
	done("This server is ready")
	return nil
}

func runSetup(cmd *cobra.Command, t remote.Target) error {
	server := func(method string, params, out any) error {
		return t.Call(cmd.Context(), method, params, nil, remote.Handler{
			Event:  func(s string) { step("%s", s) },
			Output: func(b []byte) { os.Stderr.Write(b) },
		}, out)
	}
	// First, because the rest takes minutes and needs nobody to watch.
	hasAdmin, err := ensureAdmin(server)
	if err != nil {
		return err
	}
	if err := server("setup", nil, nil); err != nil {
		return err
	}
	if !hasAdmin {
		step("There is no admin account yet. `berth dashboard on <domain>` asks for one, or use `berth account add <username> --admin`")
	}
	return nil
}

// addServerCmd connects to a server where berth is already installed.
func addServerCmd() *cobra.Command {
	return &cobra.Command{
		Use: "add <name> <user@host>", Short: "Connect over SSH to a server where berth is already installed", Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			name, host := args[0], args[1]
			if err := remote.CheckHost(host); err != nil {
				return err
			}
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			if err := cfg.checkNew(name, host); err != nil {
				return err
			}
			if err := remote.Target(host).Call(cmd.Context(), "info", nil, nil, remote.Handler{}, nil); err != nil {
				return err
			}
			if err := cfg.add(name, host); err != nil {
				return err
			}
			done("Connected to %s. Run `berth deploy` in a project folder", host)
			return nil
		},
	}
}

func installBinary(cmd *cobra.Command, t remote.Target) error {
	step("Connecting to %s", t)
	arch, err := t.Arch(cmd.Context())
	if err != nil {
		return err
	}
	f, err := openBinary(arch)
	if err != nil {
		return err
	}
	defer f.Close()
	step("Installing berth %s", Version)
	return t.Install(cmd.Context(), f)
}

// openBinary finds the Linux build that the build script puts next to this
// program.
func openBinary(arch string) (*os.File, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return nil, err
	}
	if runtime.GOOS == "linux" && runtime.GOARCH == arch {
		return os.Open(exe)
	}
	path := filepath.Join(filepath.Dir(exe), "berth-linux-"+arch)
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%s is missing: it must be in the same folder as berth, run build.ps1 again", path)
	}
	return f, err
}

func upgradeCmd() *cobra.Command {
	return &cobra.Command{
		Use: "upgrade", Short: "Update berth on the server to the version on this PC", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			s, err := cfg.target(serverFlag)
			if err != nil {
				return err
			}
			t, ssh := s.(remote.Target)
			if !ssh {
				return errors.New("an update needs SSH: run `berth upgrade --server user@host`, or run the install command again on the server")
			}
			if t == "" {
				return errors.New("run this on your PC, not on the server")
			}
			if err := installBinary(cmd, t); err != nil {
				return err
			}
			if err := call(cmd, "dashboard.restart", nil, nil); err != nil {
				return err
			}
			done("Server updated")
			return nil
		},
	}
}

func serverCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "server", Short: "Switch between servers"}
	edit := func(fn func(c *config, name string)) func(*cobra.Command, []string) error {
		return func(_ *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			if _, ok := cfg.Servers[args[0]]; !ok {
				return fmt.Errorf("no server named %q: see `berth server ls`", args[0])
			}
			fn(cfg, args[0])
			return cfg.save()
		}
	}
	cmd.AddCommand(addServerCmd(), &cobra.Command{
		Use: "ls", Short: "List servers", Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			table("NAME\tHOST\tCURRENT", func(w io.Writer) {
				for _, n := range slices.Sorted(maps.Keys(cfg.Servers)) {
					mark := ""
					if n == cfg.Current {
						mark = "yes"
					}
					fmt.Fprintf(w, "%s\t%s\t%s\n", n, cfg.Servers[n], mark)
				}
			})
			return nil
		},
	}, &cobra.Command{
		Use: "use <name>", Short: "Make a server the current one", Args: cobra.ExactArgs(1),
		RunE: edit(func(c *config, name string) { c.Current = name }),
	}, &cobra.Command{
		Use: "rm <name>", Short: "Forget a server. Nothing changes on the server", Args: cobra.ExactArgs(1),
		RunE: edit((*config).remove),
	})
	return cmd
}

func infoCmd() *cobra.Command {
	return &cobra.Command{
		Use: "info", Short: "Show memory and disk of the server", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			var i core.Info
			if err := call(cmd, "info", nil, &i); err != nil {
				return err
			}
			fmt.Printf("Memory   %s free of %s\n", size(i.MemFree), size(i.MemTotal))
			fmt.Printf("Swap     %s\n", size(i.Swap))
			fmt.Printf("Disk     %s free of %s\n", size(i.DiskFree), size(i.DiskTotal))
			fmt.Printf("CPUs     %d (%s)\n", i.CPUs, i.Arch)
			fmt.Printf("Docker   %s\n", i.Docker)
			return nil
		},
	}
}

func caddyCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "caddy", Short: "See and change the web server config"}
	cmd.AddCommand(&cobra.Command{
		Use: "show", Short: "Print the complete Caddyfile", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			var text string
			if err := call(cmd, "caddy.full", nil, &text); err != nil {
				return err
			}
			fmt.Print(text)
			return nil
		},
	})

	var global bool
	var file string
	edit := &cobra.Command{
		Use:   "edit [app]",
		Short: "Edit your own part of the Caddyfile",
		Long: `Open your own part of the Caddyfile in an editor. Caddy checks the result and
nothing changes if it has a mistake.

  berth caddy edit            whole extra sites, for things berth does not run
  berth caddy edit blog       directives inside the site of one app
  berth caddy edit --global   lines for the global options block, such as email`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p := proto.Caddy{Part: core.CaddyExtra}
			if len(args) == 1 {
				if global {
					return errors.New("--global does not go with an app")
				}
				p.Part, p.App = core.CaddyApp, args[0]
			} else if global {
				p.Part = core.CaddyGlobal
			}
			return editCaddy(cmd, p, file)
		},
	}
	edit.Flags().BoolVar(&global, "global", false, "edit the global options")
	edit.Flags().StringVarP(&file, "file", "f", "", "take the text from a file instead of an editor, - for stdin")
	cmd.AddCommand(edit)
	return cmd
}

func cleanText(raw []byte) string {
	return strings.TrimSpace(strings.ReplaceAll(string(raw), "\r\n", "\n"))
}

func editCaddy(cmd *cobra.Command, p proto.Caddy, file string) error {
	if file != "" {
		var raw []byte
		var err error
		if file == "-" {
			raw, err = io.ReadAll(os.Stdin)
		} else {
			raw, err = os.ReadFile(file)
		}
		if err != nil {
			return err
		}
		p.Text = cleanText(raw)
		if err := call(cmd, "caddy.set", p, nil); err != nil {
			return err
		}
		done("Caddy updated")
		return nil
	}

	var old string
	if err := call(cmd, "caddy.get", p, &old); err != nil {
		return err
	}
	tmp, err := os.CreateTemp("", "berth-*.caddyfile")
	if err != nil {
		return err
	}
	_, err = tmp.WriteString(old + "\n")
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	if err := openEditor(tmp.Name()); err != nil {
		return err
	}
	raw, err := os.ReadFile(tmp.Name())
	if err != nil {
		return err
	}
	p.Text = cleanText(raw)
	if p.Text == strings.TrimSpace(old) {
		os.Remove(tmp.Name())
		step("No changes")
		return nil
	}
	if err := call(cmd, "caddy.set", p, nil); err != nil {
		step("Your text is still in %s", tmp.Name())
		return err
	}
	os.Remove(tmp.Name())
	done("Caddy updated")
	return nil
}

func openEditor(path string) error {
	editor := os.Getenv("VISUAL")
	if editor == "" {
		editor = os.Getenv("EDITOR")
	}
	if editor == "" {
		editor = "nano"
		if runtime.GOOS == "windows" {
			editor = "notepad"
		}
	}
	parts := strings.Fields(editor)
	if _, err := exec.LookPath(editor); err == nil {
		parts = []string{editor} // a path with spaces
	}
	c := exec.Command(parts[0], append(parts[1:], path)...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := c.Run(); err != nil {
		return fmt.Errorf("editor %s: %w", editor, err)
	}
	return nil
}
