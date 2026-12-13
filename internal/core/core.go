// Package core holds berth's logic: what happens on the server when an app is
// deployed, changed or removed. It never prints. It returns data and reports
// progress through a Reporter, so the CLI of today and the API of tomorrow can
// share it.
package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"berth/internal/caddy"
	"berth/internal/docker"
	"berth/internal/store"
)

const (
	network     = "berth"
	keepImages  = 3 // versions kept per app for rollback
	minMemoryMB = 16
)

// Reporter receives progress messages meant for a person.
type Reporter func(format string, args ...any)

// Core runs on the server, next to Docker and Caddy.
type Core struct {
	Store     *store.Store
	Docker    *docker.Client
	DataDir   string
	Caddyfile string
}

// Open opens the state on this server. The environment variables exist for
// tests.
func Open() (*Core, error) {
	dir := envOr("BERTH_DATA", "/var/lib/berth")
	if os.Geteuid() > 0 { // -1 on Windows
		return nil, errors.New("this needs root on the server: run it with sudo")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	// Caddy runs as its own user and serves static sites from here, so the
	// directory must be open whatever the umask was.
	if err := os.Chmod(dir, 0o755); err != nil {
		return nil, err
	}
	s, err := store.Open(filepath.Join(dir, "berth.db"))
	if err != nil {
		return nil, err
	}
	return &Core{
		Store:     s,
		Docker:    docker.New(),
		DataDir:   dir,
		Caddyfile: envOr("BERTH_CADDYFILE", "/etc/caddy/Caddyfile"),
	}, nil
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// Close releases the database.
func (c *Core) Close() error { return c.Store.Close() }

var (
	nameRe = regexp.MustCompile(`^[a-z]([a-z0-9-]{0,38}[a-z0-9])?$`)
	hostRe = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	envRe  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	pathRe = regexp.MustCompile(`^(/[A-Za-z0-9._-]+)+$`)
)

// CheckName validates an app name.
func CheckName(name string) error {
	if !nameRe.MatchString(name) {
		return fmt.Errorf("invalid app name %q: use up to 40 lowercase letters, digits and dashes, starting with a letter", name)
	}
	return nil
}

func cleanHost(host string) (string, error) {
	h := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	if len(h) > 253 || !hostRe.MatchString(h) {
		return "", fmt.Errorf("invalid domain %q: use a plain hostname such as blog.example.com", host)
	}
	return h, nil
}

func (c *Core) app(name string) (*store.App, error) {
	a, err := c.Store.App(name)
	if errors.Is(err, store.ErrNotFound) {
		return nil, fmt.Errorf("no app named %q", name)
	}
	return a, err
}

// lockApp makes sure that only one change to an app runs at a time.
func (c *Core) lockApp(name string) (unlock func(), err error) {
	if err := CheckName(name); err != nil {
		return nil, err
	}
	unlock, err = lockFile(filepath.Join(c.DataDir, "locks", "app-"+name), false)
	if errors.Is(err, errLocked) {
		return nil, fmt.Errorf("another change to %s is still running, try again in a moment", name)
	}
	return unlock, err
}

func (c *Core) siteDir(app, version string) string {
	return filepath.Join(c.DataDir, "sites", app, version)
}

// caddyConfig collects the desired Caddy config from the database.
func (c *Core) caddyConfig() (caddy.Config, error) {
	var cfg caddy.Config
	var err error
	if cfg.Global, err = c.Store.Setting("caddy_global"); err != nil {
		return cfg, err
	}
	if cfg.Extra, err = c.Store.Setting("caddy_extra"); err != nil {
		return cfg, err
	}
	apps, err := c.Store.Apps()
	if err != nil {
		return cfg, err
	}
	for _, a := range apps {
		if a.ActiveID == 0 {
			continue
		}
		d, err := c.Store.Deployment(a.ID, a.ActiveID)
		if err != nil {
			return cfg, err
		}
		if d.Kind == store.KindImage && d.HostPort == 0 {
			continue // a worker has no port
		}
		site := caddy.Site{App: a.Name, Port: d.HostPort, SPA: a.SPA, Stopped: a.Stopped, Custom: a.Caddy}
		if d.Kind == store.KindStatic {
			site.Root = c.siteDir(a.Name, d.Image)
		}
		if site.Domains, err = c.Store.Domains(a.ID); err != nil {
			return cfg, err
		}
		cfg.Sites = append(cfg.Sites, site)
	}
	dash, err := c.dashboardDomain()
	if err != nil {
		return cfg, err
	}
	if dash != "" {
		cfg.Sites = append(cfg.Sites, caddy.Site{App: "berth dashboard", Domains: []string{dash}, Port: DashboardPort})
	}
	return cfg, nil
}

// applyCaddy makes Caddy match the database.
func (c *Core) applyCaddy(ctx context.Context) error {
	unlock, err := lockFile(filepath.Join(c.DataDir, "locks", "caddy"), true)
	if err != nil {
		return err
	}
	defer unlock()
	foreign, err := caddy.Foreign(c.Caddyfile)
	if err != nil {
		return err
	}
	if foreign != "" {
		return caddy.ErrForeign
	}
	cfg, err := c.caddyConfig()
	if err != nil {
		return err
	}
	return caddy.Apply(ctx, c.Caddyfile, caddy.Render(cfg))
}
