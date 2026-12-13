package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"

	"berth/internal/store"
)

// DashboardPort is where `berth serve` listens, on loopback only. Caddy brings
// HTTPS and the domain.
const DashboardPort = 7420

const (
	dashboardService = "berth.service"
	dashboardUnit    = "/etc/systemd/system/" + dashboardService
)

// GOMEMLIMIT makes Go return memory early instead of keeping it for later. The
// stop timeout lets a running deployment finish.
const unitText = `[Unit]
Description=berth dashboard
After=network.target docker.service caddy.service

[Service]
ExecStart=/usr/local/bin/berth serve
Environment=HOME=/root GOMEMLIMIT=48MiB
Restart=always
RestartSec=2
TimeoutStopSec=150

[Install]
WantedBy=multi-user.target
`

// dashboardDomain is where the web interface is reachable, "" = off.
func (c *Core) dashboardDomain() (string, error) { return c.Store.Setting("dashboard_domain") }

// EnableDashboard starts the web interface and gives it a domain.
func (c *Core) EnableDashboard(ctx context.Context, host string, report Reporter) error {
	h, err := cleanHost(host)
	if err != nil {
		return err
	}
	if owner, err := c.Store.DomainOwner(h); err == nil {
		return fmt.Errorf("%s already belongs to %s", h, owner)
	}
	old, err := c.dashboardDomain()
	if err != nil {
		return err
	}
	accounts, err := c.Accounts()
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(accounts, func(a *store.Account) bool { return a.Admin }) {
		return errors.New("the dashboard needs an admin first: run `berth account add <username> --admin`")
	}

	report("Starting the dashboard")
	if err := os.WriteFile(dashboardUnit, []byte(unitText), 0o644); err != nil {
		return err
	}
	if err := systemctl(ctx, "daemon-reload"); err != nil {
		return err
	}
	if err := systemctl(ctx, "enable", "--now", dashboardService); err != nil {
		return err
	}
	if err := c.Store.SetSetting("dashboard_domain", h); err != nil {
		return err
	}
	if err := c.applyCaddy(ctx); err != nil {
		return errors.Join(err, c.Store.SetSetting("dashboard_domain", old))
	}
	return nil
}

// DisableDashboard stops the web interface and logs everybody out.
func (c *Core) DisableDashboard(ctx context.Context) error {
	if err := c.Store.SetSetting("dashboard_domain", ""); err != nil {
		return err
	}
	if err := errors.Join(c.applyCaddy(ctx), c.Store.DeleteSessions()); err != nil {
		return err
	}
	if _, err := os.Stat(dashboardUnit); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err := systemctl(ctx, "disable", "--now", dashboardService); err != nil {
		return err
	}
	return errors.Join(os.Remove(dashboardUnit), systemctl(ctx, "daemon-reload"))
}

// RestartDashboard loads a new berth binary into the running service, if the
// dashboard is on.
func (c *Core) RestartDashboard(ctx context.Context) error {
	if _, err := os.Stat(dashboardUnit); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	// The unit may have changed with the new version too.
	if err := os.WriteFile(dashboardUnit, []byte(unitText), 0o644); err != nil {
		return err
	}
	if err := systemctl(ctx, "daemon-reload"); err != nil {
		return err
	}
	// A deployment that still runs in the old process may take a while.
	return systemctl(ctx, "try-restart", "--no-block", dashboardService)
}

func systemctl(ctx context.Context, args ...string) error {
	if out, err := exec.CommandContext(ctx, "systemctl", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("systemctl %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}
