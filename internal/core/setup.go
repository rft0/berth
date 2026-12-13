package core

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"berth/internal/caddy"
)

const (
	caddyKeyURL  = "https://dl.cloudsmith.io/public/caddy/stable/gpg.key"
	caddyKeyFile = "/usr/share/keyrings/caddy-stable-archive-keyring.asc"
	caddyRepo    = "deb [signed-by=" + caddyKeyFile + "] https://dl.cloudsmith.io/public/caddy/stable/deb/debian any-version main\n"
)

// Setup installs Docker and Caddy on a fresh server. Running it again is
// harmless: it skips what is already there.
func (c *Core) Setup(ctx context.Context, report Reporter, output io.Writer) error {
	if os.Geteuid() != 0 {
		return errors.New("setup has to run as root")
	}
	run := func(name string, args ...string) error {
		cmd := exec.CommandContext(ctx, name, args...)
		cmd.Env = append(os.Environ(), "DEBIAN_FRONTEND=noninteractive", "NEEDRESTART_MODE=a")
		var log bytes.Buffer // shown only when something goes wrong
		cmd.Stdout, cmd.Stderr = &log, &log
		if err := cmd.Run(); err != nil {
			output.Write(log.Bytes())
			return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
		}
		return nil
	}
	_, dockerErr := c.Docker.Version(ctx)
	_, caddyErr := exec.LookPath("caddy")

	if caddyErr != nil {
		for _, port := range []string{":80", ":443"} {
			l, err := net.Listen("tcp", port)
			if err != nil {
				return fmt.Errorf("port %s is taken, probably by another web server such as nginx or apache. Caddy needs it: stop that server first", port[1:])
			}
			l.Close()
		}
	}
	if dockerErr != nil || caddyErr != nil {
		if !isDebian() {
			return errors.New("berth can install Docker and Caddy on Debian and Ubuntu only. Install both yourself, then run setup again")
		}
		report("Updating package lists")
		if err := run("apt-get", "update", "-q"); err != nil {
			return err
		}
	}
	if dockerErr != nil {
		if _, err := exec.LookPath("dockerd"); err != nil {
			report("Installing Docker")
			if err := run("apt-get", "install", "-yq", "--no-install-recommends", "docker.io", "ca-certificates", "iptables", "apparmor"); err != nil {
				return err
			}
		}
		if err := run("systemctl", "enable", "--now", "docker"); err != nil {
			return err
		}
		if err := c.waitDocker(ctx); err != nil {
			return err
		}
	}
	if caddyErr != nil {
		report("Installing Caddy")
		if err := run("apt-get", "install", "-yq", "ca-certificates"); err != nil {
			return err
		}
		if err := download(ctx, caddyKeyURL, caddyKeyFile); err != nil {
			return err
		}
		if err := os.WriteFile("/etc/apt/sources.list.d/caddy-stable.list", []byte(caddyRepo), 0o644); err != nil {
			return err
		}
		if err := run("apt-get", "update", "-q"); err != nil {
			return err
		}
		if err := run("apt-get", "install", "-yq", "caddy"); err != nil {
			return err
		}
	}
	if err := run("systemctl", "enable", "--now", "caddy"); err != nil {
		return err
	}
	if err := c.Docker.EnsureNetwork(ctx, network); err != nil {
		return err
	}
	if err := c.importCaddyfile(ctx, report); err != nil {
		return err
	}
	if err := c.RestartDashboard(ctx); err != nil {
		return err
	}
	if _, _, swap := memory(); swap == 0 {
		report("Tip: this server has no swap. On a small server 1-2 GB of swap prevents crashes when memory runs out")
	}
	if out, err := exec.CommandContext(ctx, "ufw", "status").Output(); err == nil {
		if s := string(out); strings.Contains(s, "Status: active") && !(strings.Contains(s, "80") && strings.Contains(s, "443")) && !strings.Contains(s, "Nginx Full") {
			report("Warning: the firewall seems to block web traffic. On the server, run: ufw allow 80,443/tcp")
		}
	}
	return nil
}

// importCaddyfile takes over a Caddyfile that a person wrote, keeping its
// sites online.
func (c *Core) importCaddyfile(ctx context.Context, report Reporter) error {
	text, err := caddy.Foreign(c.Caddyfile)
	if err != nil {
		return err
	}
	if text == "" {
		return c.applyCaddy(ctx)
	}
	backup := c.Caddyfile + ".before-berth"
	if _, err := os.Stat(backup); err == nil {
		return fmt.Errorf("%s is not managed by berth and the backup %s already exists. Move one of them away, then run setup again", c.Caddyfile, backup)
	}
	old, err := c.Store.Setting("caddy_extra")
	if err != nil {
		return err
	}
	if err := c.Store.SetSetting("caddy_extra", strings.TrimSpace(old+"\n\n"+text)); err != nil {
		return err
	}
	if err := os.Rename(c.Caddyfile, backup); err != nil {
		return err
	}
	if err := c.applyCaddy(ctx); err != nil {
		return errors.Join(fmt.Errorf("could not import the existing Caddyfile, so it is unchanged: %w", err),
			os.Rename(backup, c.Caddyfile), c.Store.SetSetting("caddy_extra", old))
	}
	report("Imported the existing Caddyfile. Edit it with `berth caddy edit`; the original is in %s", backup)
	return nil
}

func (c *Core) waitDocker(ctx context.Context) error {
	var err error
	for range 30 {
		if _, err = c.Docker.Version(ctx); err == nil {
			return nil
		}
		time.Sleep(time.Second)
	}
	return err
}

func isDebian() bool {
	f, err := os.Open("/etc/os-release")
	if err != nil {
		return false
	}
	defer f.Close()
	for sc := bufio.NewScanner(f); sc.Scan(); {
		k, v, _ := strings.Cut(sc.Text(), "=")
		if (k == "ID" || k == "ID_LIKE") && (strings.Contains(v, "debian") || strings.Contains(v, "ubuntu")) {
			return true
		}
	}
	return false
}

func download(ctx context.Context, url, path string) error {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: %s", url, res.Status)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	return os.WriteFile(path, body, 0o644)
}
