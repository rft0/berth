package cli

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"berth/internal/agent"
	"berth/internal/core"
	"berth/internal/proto"
	"berth/internal/store"
)

func listCmd() *cobra.Command {
	return &cobra.Command{
		Use: "ls", Aliases: []string{"list", "apps"}, Short: "List apps", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			var apps []core.AppView
			if err := call(cmd, "list", nil, &apps); err != nil {
				return err
			}
			if len(apps) == 0 {
				step("No apps yet. Run `berth deploy` in a project folder")
				return nil
			}
			table("APP\tSTATE\tMEMORY\tDEPLOYED\tDOMAINS", func(w io.Writer) {
				for _, a := range apps {
					mem := fmt.Sprintf("%s / %s", size(a.MemoryUsed), size(int64(a.MemoryMB)<<20))
					if a.Kind == store.KindStatic {
						mem = "static"
					} else if a.State != "running" {
						mem = "-"
					}
					fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", a.Name, a.State, mem, ago(a.DeployedAt), orDash(strings.Join(a.Domains, ", ")))
				}
			})
			return nil
		},
	}
}

func logsCmd() *cobra.Command {
	p := proto.Logs{}
	cmd := &cobra.Command{
		Use: "logs <app>", Short: "Show the output of an app", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p.App = args[0]
			return call(cmd, "logs", p, nil)
		},
	}
	cmd.Flags().IntVarP(&p.Tail, "lines", "n", 100, "number of lines")
	cmd.Flags().BoolVarP(&p.Follow, "follow", "f", false, "keep printing new lines")
	cmd.Flags().Int64Var(&p.ID, "deployment", 0, "show what a failed deployment printed")
	return cmd
}

func tailCmd() *cobra.Command {
	return &cobra.Command{
		Use: "tail <app>", Short: "Follow the output of an app live", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return call(cmd, "logs", proto.Logs{App: args[0], Tail: 10, Follow: true}, nil)
		},
	}
}

func deploymentsCmd() *cobra.Command {
	p := proto.Deployments{}
	cmd := &cobra.Command{
		Use: "deployments <app>", Short: "Show the deployment history", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			p.App = args[0]
			var deps []store.Deployment
			if err := call(cmd, "deployments", p, &deps); err != nil {
				return err
			}
			table("ID\tSTATUS\tWHEN\tBY\tVERSION\tERROR", func(w io.Writer) {
				for _, d := range deps {
					version := d.Image[strings.LastIndex(d.Image, ":")+1:]
					fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%s\t%s\n", d.ID, d.Status, ago(d.CreatedAt), orDash(d.Trigger), orDash(version), strings.ReplaceAll(d.Error, "\n", " "))
				}
			})
			return nil
		},
	}
	cmd.Flags().IntVarP(&p.Limit, "limit", "n", 10, "number of deployments")
	return cmd
}

func rollbackCmd() *cobra.Command {
	return &cobra.Command{
		Use: "rollback <app> [deployment]", Short: "Go back to an earlier version", Args: cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			p := proto.Rollback{App: args[0]}
			if len(args) == 2 {
				id, err := strconv.ParseInt(args[1], 10, 64)
				if err != nil || id < 1 {
					return fmt.Errorf("invalid deployment %q: see `berth deployments %s`", args[1], args[0])
				}
				p.ID = id
			}
			var res core.DeployResult
			if err := call(cmd, "rollback", p, &res); err != nil {
				return err
			}
			printLive(res)
			return nil
		},
	}
}

func restart(use, short, verb string) *cobra.Command {
	return &cobra.Command{
		Use: use + " <app>", Short: short, Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := call(cmd, "restart", proto.Action{App: args[0], Trigger: use}, nil); err != nil {
				return err
			}
			done("%s %s", args[0], verb)
			return nil
		},
	}
}

func restartCmd() *cobra.Command {
	return restart("restart", "Restart an app without downtime", "restarted")
}

func startCmd() *cobra.Command { return restart("start", "Start a stopped app", "started") }

func stopCmd() *cobra.Command {
	return &cobra.Command{
		Use: "stop <app>", Short: "Take an app offline and free its memory", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := call(cmd, "stop", proto.App{App: args[0]}, nil); err != nil {
				return err
			}
			done("%s stopped", args[0])
			return nil
		},
	}
}

func removeCmd() *cobra.Command {
	var yes, volumes bool
	cmd := &cobra.Command{
		Use: "rm <app>", Short: "Delete an app", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !yes {
				what := "its settings, secrets and versions"
				if volumes {
					what = "its settings, secrets, versions AND all data in its volumes"
				}
				if err := confirm(fmt.Sprintf("Delete %s with %s?", args[0], what)); err != nil {
					return err
				}
			}
			if err := call(cmd, "remove", proto.Remove{App: args[0], Volumes: volumes}, nil); err != nil {
				return err
			}
			done("%s deleted", args[0])
			return nil
		},
	}
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "do not ask")
	cmd.Flags().BoolVar(&volumes, "volumes", false, "also delete the data in its volumes")
	return cmd
}

func setCmd() *cobra.Command {
	var flags settingFlags
	cmd := &cobra.Command{
		Use: "set <app>", Short: "Change memory, CPU, port or health check",
		Example: "  berth set blog --memory 128m --health /health",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, changed, err := flags.settings(cmd)
			if err != nil {
				return err
			}
			if !changed {
				return errors.New("nothing to change: pass at least one option, see `berth set --help`")
			}
			if err := call(cmd, "update", agent.Update{App: args[0], Settings: s}, nil); err != nil {
				return err
			}
			done("%s updated", args[0])
			return nil
		},
	}
	flags.register(cmd)
	return cmd
}

func domainCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "domain", Short: "Manage the domains of an app"}
	cmd.AddCommand(&cobra.Command{
		Use: "add <app> <domain>", Short: "Connect a domain", Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := call(cmd, "domain.add", proto.Domain{App: args[0], Host: args[1]}, nil); err != nil {
				return err
			}
			done("%s now serves %s. Its DNS record must point to the server", args[0], args[1])
			return nil
		},
	}, &cobra.Command{
		Use: "rm <app> <domain>", Short: "Disconnect a domain", Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := call(cmd, "domain.remove", proto.Domain{App: args[0], Host: args[1]}, nil); err != nil {
				return err
			}
			done("%s no longer serves %s", args[0], args[1])
			return nil
		},
	})
	return cmd
}

func envCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "env", Short: "Manage environment variables"}
	cmd.AddCommand(envListCmd("List variables"), envSetCmd(), envImportCmd(), envRemoveCmd("Remove a variable"))
	return cmd
}

func secretCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "secret", Short: "Manage secrets: variables whose value is never shown"}
	var noRestart bool
	put := &cobra.Command{
		Use: "put <app> <KEY>", Short: "Set a secret. Asks for the value, or reads it from a pipe", Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			value, err := readSecret("Value for " + args[1] + ": ")
			if err != nil {
				return err
			}
			if value == "" {
				return errors.New("the value is empty")
			}
			return setEnv(cmd, args[0], []store.EnvVar{{Key: args[1], Value: value, Secret: true}}, noRestart)
		},
	}
	noRestartFlag(put, &noRestart)
	cmd.AddCommand(put, envListCmd("List secrets and variables"), envRemoveCmd("Remove a secret"))
	return cmd
}

func noRestartFlag(cmd *cobra.Command, p *bool) {
	cmd.Flags().BoolVar(p, "no-restart", false, "only save; the app picks it up on its next start")
}

func setEnv(cmd *cobra.Command, app string, vars []store.EnvVar, noRestart bool) error {
	if err := call(cmd, "env.set", agent.SetEnv{App: app, Vars: vars, Restart: !noRestart}, nil); err != nil {
		return err
	}
	keys := make([]string, len(vars))
	for i, v := range vars {
		keys[i] = v.Key
	}
	done("%s set for %s", strings.Join(keys, ", "), app)
	return nil
}

func envSetCmd() *cobra.Command {
	var noRestart bool
	cmd := &cobra.Command{
		Use: "set <app> KEY=value...", Short: "Set variables", Args: cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			var vars []store.EnvVar
			for _, a := range args[1:] {
				k, v, ok := strings.Cut(a, "=")
				if !ok {
					return fmt.Errorf("invalid %q: use KEY=value", a)
				}
				vars = append(vars, store.EnvVar{Key: k, Value: v})
			}
			return setEnv(cmd, args[0], vars, noRestart)
		},
	}
	noRestartFlag(cmd, &noRestart)
	return cmd
}

func envListCmd(short string) *cobra.Command {
	return &cobra.Command{
		Use: "ls <app>", Short: short, Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var vars []store.EnvVar
			if err := call(cmd, "env.list", proto.App{App: args[0]}, &vars); err != nil {
				return err
			}
			table("KEY\tVALUE", func(w io.Writer) {
				for _, v := range vars {
					if v.Secret {
						v.Value = "(secret)"
					}
					fmt.Fprintf(w, "%s\t%s\n", v.Key, strings.ReplaceAll(v.Value, "\n", `\n`))
				}
			})
			return nil
		},
	}
}

func envRemoveCmd(short string) *cobra.Command {
	var noRestart bool
	cmd := &cobra.Command{
		Use: "rm <app> <KEY>", Short: short, Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := call(cmd, "env.unset", proto.EnvUnset{App: args[0], Key: args[1], Restart: !noRestart}, nil); err != nil {
				return err
			}
			done("%s removed from %s", args[1], args[0])
			return nil
		},
	}
	noRestartFlag(cmd, &noRestart)
	return cmd
}

func volumeCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "volume", Short: "Manage folders that survive deployments"}
	cmd.AddCommand(&cobra.Command{
		Use: "add <app> <path>", Short: "Keep a folder inside the container, such as /data", Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := call(cmd, "volume.add", proto.Volume{App: args[0], Path: args[1]}, nil); err != nil {
				return err
			}
			done("%s now keeps %s", args[0], args[1])
			return nil
		},
	}, &cobra.Command{
		Use: "ls <app>", Short: "List volumes", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var vols []store.Volume
			if err := call(cmd, "volume.list", proto.App{App: args[0]}, &vols); err != nil {
				return err
			}
			table("PATH\tDOCKER VOLUME", func(w io.Writer) {
				for _, v := range vols {
					fmt.Fprintf(w, "%s\t%s\n", v.Path, v.Name)
				}
			})
			return nil
		},
	}, &cobra.Command{
		Use: "rm <app> <path>", Short: "Detach a volume, its data stays on the server", Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := call(cmd, "volume.remove", proto.Volume{App: args[0], Path: args[1]}, nil); err != nil {
				return err
			}
			done("%s no longer keeps %s", args[0], args[1])
			return nil
		},
	})
	return cmd
}
