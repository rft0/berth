package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"berth/internal/caddy"
	"berth/internal/docker"
	"berth/internal/store"
)

// Settings is a change to an app. Nil fields stay as they are.
type Settings struct {
	Port     *int     `json:"port,omitempty"`
	Worker   *bool    `json:"worker,omitempty"`
	MemoryMB *int     `json:"memory_mb,omitempty"`
	CPUs     *float64 `json:"cpus,omitempty"`
	Health   *string  `json:"health,omitempty"`
	SPA      *bool    `json:"spa,omitempty"`
}

func (s Settings) check() error {
	if s.Port != nil && (*s.Port < 0 || *s.Port > 65535) {
		return fmt.Errorf("invalid port %d", *s.Port)
	}
	if s.MemoryMB != nil && *s.MemoryMB < minMemoryMB {
		return fmt.Errorf("the memory limit must be at least %d MB", minMemoryMB)
	}
	if s.CPUs != nil && (*s.CPUs < 0 || *s.CPUs > float64(runtime.NumCPU())) {
		return fmt.Errorf("invalid CPU limit %g: the server has %d CPUs", *s.CPUs, runtime.NumCPU())
	}
	if s.Health != nil && *s.Health != "" && (!strings.HasPrefix(*s.Health, "/") || strings.ContainsAny(*s.Health, " \t\r\n")) {
		return fmt.Errorf("invalid health path %q: it must start with /", *s.Health)
	}
	return nil
}

func (s Settings) apply(a *store.App) {
	if s.Port != nil {
		a.Port = *s.Port
	}
	if s.Worker != nil {
		a.Worker = *s.Worker
	}
	if s.MemoryMB != nil {
		a.MemoryMB = *s.MemoryMB
	}
	if s.CPUs != nil {
		a.CPUs = *s.CPUs
	}
	if s.Health != nil {
		a.Health = *s.Health
	}
	if s.SPA != nil {
		a.SPA = *s.SPA
	}
}

// change runs fn while holding the lock of an app.
func (c *Core) change(name string, fn func(*store.App) error) error {
	unlock, err := c.lockApp(name)
	if err != nil {
		return err
	}
	defer unlock()
	app, err := c.app(name)
	if err != nil {
		return err
	}
	return fn(app)
}

// Update changes settings and puts them into effect.
func (c *Core) Update(ctx context.Context, name string, s Settings, report Reporter) error {
	if err := s.check(); err != nil {
		return err
	}
	return c.change(name, func(app *store.App) error {
		s.apply(app)
		if err := c.Store.SaveApp(app); err != nil {
			return err
		}
		return c.refresh(ctx, app, "settings change", report)
	})
}

// refresh restarts a running app so that it picks up saved settings.
func (c *Core) refresh(ctx context.Context, app *store.App, trigger string, report Reporter) error {
	if app.ActiveID == 0 || app.Stopped {
		report("Saved. It takes effect when the app starts")
		return nil
	}
	if err := c.redeploy(ctx, app, app.ActiveID, trigger, report); err != nil {
		return fmt.Errorf("saved, but the app did not start with the change, so the old version is still running: %w", err)
	}
	return nil
}

// redeploy puts the version of an earlier deployment online with the current
// settings.
func (c *Core) redeploy(ctx context.Context, app *store.App, id int64, trigger string, report Reporter) error {
	if err := c.reconcile(ctx, app); err != nil {
		return err
	}
	from, err := c.Store.Deployment(app.ID, id)
	if err != nil {
		return err
	}
	// Files on disk do not depend on settings, only the Caddyfile does.
	if from.Kind == store.KindStatic && id == app.ActiveID {
		app.Stopped = false
		if err := c.Store.SaveApp(app); err != nil {
			return err
		}
		return c.applyCaddy(ctx)
	}
	d := &store.Deployment{AppID: app.ID, Kind: from.Kind, Image: from.Image, Trigger: trigger}
	if err := c.Store.CreateDeployment(d); err != nil {
		return err
	}
	return c.release(ctx, app, d, report)
}

// Restart replaces the running container with a fresh one, without downtime.
// It also starts a stopped app.
func (c *Core) Restart(ctx context.Context, name, trigger string, report Reporter) error {
	return c.change(name, func(app *store.App) error {
		if app.ActiveID == 0 {
			return fmt.Errorf("%s has never been deployed", name)
		}
		return c.redeploy(ctx, app, app.ActiveID, trigger, report)
	})
}

// Stop takes an app offline and frees its memory.
func (c *Core) Stop(ctx context.Context, name string) error {
	return c.change(name, func(app *store.App) error {
		if app.ActiveID == 0 {
			return fmt.Errorf("%s has never been deployed", name)
		}
		d, err := c.Store.Deployment(app.ID, app.ActiveID)
		if err != nil {
			return err
		}
		app.Stopped = true
		if err := c.Store.SaveApp(app); err != nil {
			return err
		}
		if err := c.applyCaddy(ctx); err != nil {
			app.Stopped = false
			return errors.Join(err, c.Store.SaveApp(app))
		}
		if d.ContainerID == "" {
			return nil
		}
		err = c.Docker.StopContainer(ctx, d.ContainerID, stopGrace)
		if docker.IsNotFound(err) {
			return nil
		}
		return err
	})
}

// Rollback puts an earlier version online. id 0 means the one before the
// current version.
func (c *Core) Rollback(ctx context.Context, name string, id int64, report Reporter) (*DeployResult, error) {
	var res *DeployResult
	err := c.change(name, func(app *store.App) error {
		deps, err := c.Store.Deployments(app.ID, 0)
		if err != nil {
			return err
		}
		var current string
		for _, d := range deps {
			if d.ID == app.ActiveID {
				current = d.Image
			}
		}
		i := slices.IndexFunc(deps, func(d *store.Deployment) bool {
			if id != 0 {
				return d.ID == id
			}
			// Skip restarts: they ran the same version.
			return d.Status == store.StatusRetired && d.Image != current && d.ID < app.ActiveID
		})
		switch {
		case i < 0 && id == 0:
			return errors.New("there is no earlier version to go back to")
		case i < 0:
			return fmt.Errorf("%s has no deployment %d", name, id)
		case deps[i].Status != store.StatusRetired:
			return fmt.Errorf("deployment %d is %s, so it cannot be rolled back to", id, deps[i].Status)
		}
		report("Rolling back to deployment %d", deps[i].ID)
		if err := c.redeploy(ctx, app, deps[i].ID, fmt.Sprintf("rollback to %d", deps[i].ID), report); err != nil {
			return err
		}
		res = &DeployResult{App: name, Deployment: app.ActiveID}
		res.Domains, err = c.Store.Domains(app.ID)
		return err
	})
	return res, err
}

// Remove deletes an app. Its volumes stay unless volumes is true.
func (c *Core) Remove(ctx context.Context, name string, volumes bool, report Reporter) error {
	return c.change(name, func(app *store.App) error {
		deps, err := c.Store.Deployments(app.ID, 0)
		if err != nil {
			return err
		}
		vols, err := c.Store.Volumes(app.ID)
		if err != nil {
			return err
		}
		containers, err := c.Docker.Containers(ctx, name)
		if err != nil {
			return err
		}
		if err := c.Store.DeleteApp(app.ID); err != nil {
			return err
		}
		errs := []error{c.applyCaddy(ctx)}
		for _, ct := range containers {
			errs = append(errs, c.Docker.StopContainer(ctx, ct.ID, stopGrace), c.Docker.RemoveContainer(ctx, ct.ID))
		}
		for _, d := range deps {
			if d.Status != store.StatusPruned {
				errs = append(errs, c.removeVersion(ctx, app, d))
			}
		}
		errs = append(errs, os.RemoveAll(filepath.Join(c.DataDir, "sites", name)))
		for _, v := range vols {
			if volumes {
				errs = append(errs, c.Docker.RemoveVolume(ctx, v.Name))
			} else {
				report("Kept the data of %s in the Docker volume %s", v.Path, v.Name)
			}
		}
		return errors.Join(errs...)
	})
}

// AppView is one line of the app list.
type AppView struct {
	Name       string   `json:"name"`
	State      string   `json:"state"`
	Kind       string   `json:"kind"`
	Domains    []string `json:"domains"`
	MemoryUsed int64    `json:"memory_used"`
	MemoryMB   int      `json:"memory_mb"`
	CPUs       float64  `json:"cpus"`
	Port       int      `json:"port"`
	Worker     bool     `json:"worker"`
	Health     string   `json:"health"`
	SPA        bool     `json:"spa"`
	Deployment int64    `json:"deployment"`
	DeployedAt int64    `json:"deployed_at"`
}

// List describes all apps.
func (c *Core) List(ctx context.Context) ([]AppView, error) {
	apps, err := c.Store.Apps()
	if err != nil {
		return nil, err
	}
	containers, err := c.Docker.Containers(ctx, "")
	if err != nil {
		return nil, err
	}
	byDeployment := map[string]docker.Container{}
	for _, ct := range containers {
		byDeployment[ct.Labels[docker.LabelDeployment]] = ct
	}
	out := []AppView{}
	for _, a := range apps {
		v := AppView{Name: a.Name, State: "not deployed", MemoryMB: a.MemoryMB, CPUs: a.CPUs, Port: a.Port,
			Worker: a.Worker, Health: a.Health, SPA: a.SPA, Deployment: a.ActiveID}
		if v.Domains, err = c.Store.Domains(a.ID); err != nil {
			return nil, err
		}
		if a.ActiveID != 0 {
			d, err := c.Store.Deployment(a.ID, a.ActiveID)
			if err != nil {
				return nil, err
			}
			v.Kind, v.DeployedAt = d.Kind, d.FinishedAt
			ct, found := byDeployment[strconv.FormatInt(a.ActiveID, 10)]
			switch {
			case a.Stopped:
				v.State = "stopped"
			case d.Kind == store.KindStatic:
				v.State = "running"
			case !found:
				v.State = "missing"
			default:
				v.State = ct.State
				if ct.State == "running" {
					// Only informative: the container may have just exited.
					v.MemoryUsed, _, _ = c.Docker.Usage(ctx, ct.ID)
				}
			}
		}
		out = append(out, v)
	}
	return out, nil
}

// Deployments lists the latest deployments of an app.
func (c *Core) Deployments(name string, limit int) ([]*store.Deployment, error) {
	app, err := c.app(name)
	if err != nil {
		return nil, err
	}
	deps, err := c.Store.Deployments(app.ID, limit)
	for _, d := range deps {
		d.Log = ""
	}
	return deps, err
}

// Event is a deployment in the list of all apps.
type Event struct {
	App string `json:"app"`
	*store.Deployment
}

// Activity lists the latest deployments of all apps.
func (c *Core) Activity(limit int) ([]Event, error) {
	apps, err := c.Store.Apps()
	if err != nil {
		return nil, err
	}
	names := map[int64]string{}
	for _, a := range apps {
		names[a.ID] = a.Name
	}
	deps, err := c.Store.Deployments(0, limit)
	out := make([]Event, 0, len(deps))
	for _, d := range deps {
		d.Log = ""
		out = append(out, Event{names[d.AppID], d})
	}
	return out, err
}

// Logs copies the output of an app to w. With a deployment id it copies what
// that deployment printed before it failed.
func (c *Core) Logs(ctx context.Context, name string, id int64, tail int, follow bool, w io.Writer) error {
	app, err := c.app(name)
	if err != nil {
		return err
	}
	if id == 0 {
		id = app.ActiveID
	}
	if id == 0 {
		return fmt.Errorf("%s has never been deployed", name)
	}
	d, err := c.Store.Deployment(app.ID, id)
	if errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("%s has no deployment %d", name, id)
	}
	if err != nil {
		return err
	}
	switch {
	case d.ContainerID != "":
		return c.Docker.Logs(ctx, d.ContainerID, tail, follow, w)
	case d.Log != "":
		_, err := io.WriteString(w, d.Log)
		return err
	case d.Kind == store.KindStatic:
		return fmt.Errorf("%s is a static site, it has no logs", name)
	}
	return fmt.Errorf("there are no logs for deployment %d", id)
}

// checkDomains cleans up hostnames and drops those the app already has.
func (c *Core) checkDomains(app string, hosts []string) ([]string, error) {
	dash, err := c.dashboardDomain()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, h := range hosts {
		h, err := cleanHost(h)
		if err != nil {
			return nil, err
		}
		if h == dash {
			return nil, fmt.Errorf("%s already belongs to the dashboard", h)
		}
		owner, err := c.Store.DomainOwner(h)
		switch {
		case err != nil && !errors.Is(err, store.ErrNotFound):
			return nil, err
		case err == nil && owner != app:
			return nil, fmt.Errorf("%s already belongs to %s", h, owner)
		case err != nil && !slices.Contains(out, h):
			out = append(out, h)
		}
	}
	return out, nil
}

// AddDomain connects a hostname to an app.
func (c *Core) AddDomain(ctx context.Context, name, host string) error {
	return c.change(name, func(app *store.App) error {
		hosts, err := c.checkDomains(name, []string{host})
		if err != nil {
			return err
		}
		if len(hosts) == 0 {
			return fmt.Errorf("%s already has the domain %s", name, host)
		}
		if err := c.Store.AddDomain(app.ID, hosts[0]); err != nil {
			return err
		}
		if err := c.applyCaddy(ctx); err != nil {
			return errors.Join(err, c.Store.RemoveDomain(app.ID, hosts[0]))
		}
		return nil
	})
}

// RemoveDomain disconnects a hostname from an app.
func (c *Core) RemoveDomain(ctx context.Context, name, host string) error {
	return c.change(name, func(app *store.App) error {
		h, err := cleanHost(host)
		if err != nil {
			return err
		}
		err = c.Store.RemoveDomain(app.ID, h)
		if errors.Is(err, store.ErrNotFound) {
			return fmt.Errorf("%s has no domain %s", name, h)
		}
		if err != nil {
			return err
		}
		if err := c.applyCaddy(ctx); err != nil {
			return errors.Join(err, c.Store.AddDomain(app.ID, h))
		}
		return nil
	})
}

// Env lists the variables of an app. Secret values never leave the server.
func (c *Core) Env(name string) ([]store.EnvVar, error) {
	app, err := c.app(name)
	if err != nil {
		return nil, err
	}
	vars, err := c.Store.Env(app.ID)
	for i := range vars {
		if vars[i].Secret {
			vars[i].Value = ""
		}
	}
	return vars, err
}

func checkEnv(vars []store.EnvVar) error {
	for _, v := range vars {
		if !envRe.MatchString(v.Key) {
			return fmt.Errorf("invalid variable name %q", v.Key)
		}
		if strings.ContainsRune(v.Value, 0) {
			return fmt.Errorf("the value of %s contains a NUL byte", v.Key)
		}
	}
	return nil
}

// SetEnv adds or replaces variables. With restart the app picks them up now.
func (c *Core) SetEnv(ctx context.Context, name string, vars []store.EnvVar, restart bool, report Reporter) error {
	if err := checkEnv(vars); err != nil {
		return err
	}
	return c.changeEnv(ctx, name, restart, report, func(app *store.App) error {
		return c.Store.SetEnv(app.ID, vars)
	})
}

// UnsetEnv removes a variable.
func (c *Core) UnsetEnv(ctx context.Context, name, key string, restart bool, report Reporter) error {
	return c.changeEnv(ctx, name, restart, report, func(app *store.App) error {
		err := c.Store.UnsetEnv(app.ID, key)
		if errors.Is(err, store.ErrNotFound) {
			return fmt.Errorf("%s has no variable %s", name, key)
		}
		return err
	})
}

func (c *Core) changeEnv(ctx context.Context, name string, restart bool, report Reporter, fn func(*store.App) error) error {
	return c.change(name, func(app *store.App) error {
		if err := fn(app); err != nil {
			return err
		}
		if !restart {
			report("Saved. It takes effect on the next deploy or restart")
			return nil
		}
		return c.refresh(ctx, app, "env change", report)
	})
}

// Volumes lists the persistent directories of an app.
func (c *Core) Volumes(name string) ([]store.Volume, error) {
	app, err := c.app(name)
	if err != nil {
		return nil, err
	}
	return c.Store.Volumes(app.ID)
}

// AddVolume makes a directory inside the container survive deployments.
func (c *Core) AddVolume(ctx context.Context, name, path string, report Reporter) error {
	if !pathRe.MatchString(path) || strings.Contains(path+"/", "/../") || strings.Contains(path+"/", "/./") {
		return fmt.Errorf("invalid path %q: use an absolute path such as /data", path)
	}
	return c.change(name, func(app *store.App) error {
		v := store.Volume{Path: path, Name: "berth-" + name + strings.ReplaceAll(path, "/", "-")}
		vols, err := c.Store.Volumes(app.ID)
		if err != nil {
			return err
		}
		for _, o := range vols {
			if o.Path == path {
				return fmt.Errorf("%s already has a volume at %s", name, path)
			}
			if o.Name == v.Name {
				return fmt.Errorf("%s is too similar to the volume at %s", path, o.Path)
			}
		}
		if err := c.Store.AddVolume(app.ID, v); err != nil {
			return err
		}
		return c.refresh(ctx, app, "volume change", report)
	})
}

// RemoveVolume detaches a directory. The data stays in Docker.
func (c *Core) RemoveVolume(ctx context.Context, name, path string, report Reporter) error {
	return c.change(name, func(app *store.App) error {
		err := c.Store.RemoveVolume(app.ID, path)
		if errors.Is(err, store.ErrNotFound) {
			return fmt.Errorf("%s has no volume at %s", name, path)
		}
		if err != nil {
			return err
		}
		return c.refresh(ctx, app, "volume change", report)
	})
}

// Parts of the Caddyfile that people can edit.
const (
	CaddyExtra  = "extra"  // whole sites, added at the end
	CaddyGlobal = "global" // the global options block
	CaddyApp    = "app"    // directives inside the site of one app
)

// CaddyFull returns the Caddyfile that berth generates.
func (c *Core) CaddyFull() (string, error) {
	cfg, err := c.caddyConfig()
	if err != nil {
		return "", err
	}
	return caddy.Render(cfg), nil
}

// CaddyPart returns one editable part.
func (c *Core) CaddyPart(part, name string) (string, error) {
	switch part {
	case CaddyExtra, CaddyGlobal:
		return c.Store.Setting("caddy_" + part)
	case CaddyApp:
		app, err := c.app(name)
		if err != nil {
			return "", err
		}
		return app.Caddy, nil
	}
	return "", fmt.Errorf("unknown part %q", part)
}

// SetCaddyPart replaces one editable part. If Caddy rejects the result,
// nothing changes.
func (c *Core) SetCaddyPart(ctx context.Context, part, name, text string) error {
	if part == CaddyApp {
		return c.change(name, func(app *store.App) error {
			old := app.Caddy
			app.Caddy = text
			if err := c.Store.SaveApp(app); err != nil {
				return err
			}
			if err := c.applyCaddy(ctx); err != nil {
				app.Caddy = old
				return errors.Join(err, c.Store.SaveApp(app))
			}
			return nil
		})
	}
	old, err := c.CaddyPart(part, "")
	if err != nil {
		return err
	}
	if err := c.Store.SetSetting("caddy_"+part, text); err != nil {
		return err
	}
	if err := c.applyCaddy(ctx); err != nil {
		return errors.Join(err, c.Store.SetSetting("caddy_"+part, old))
	}
	return nil
}

// Info describes the server.
type Info struct {
	Arch      string `json:"arch"`
	Docker    string `json:"docker"`
	CPUs      int    `json:"cpus"`
	MemTotal  int64  `json:"mem_total"`
	MemFree   int64  `json:"mem_free"`
	Swap      int64  `json:"swap"`
	DiskTotal int64  `json:"disk_total"`
	DiskFree  int64  `json:"disk_free"`
}

// Info looks at the server's resources.
func (c *Core) Info(ctx context.Context) (*Info, error) {
	v, err := c.Docker.Version(ctx)
	if err != nil {
		return nil, err
	}
	i := &Info{Arch: v.Arch, Docker: v.Version, CPUs: runtime.NumCPU()}
	i.MemTotal, i.MemFree, i.Swap = memory()
	i.DiskTotal, i.DiskFree = disk(c.DataDir)
	return i, nil
}
