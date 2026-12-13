package core

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"berth/internal/docker"
	"berth/internal/store"
)

// Where a new version comes from.
const (
	SourceUpload   = "upload"   // payload is a gzipped `docker save` archive
	SourceLocal    = "local"    // Ref was built on the server itself
	SourceRegistry = "registry" // the server pulls Ref
	SourceStatic   = "static"   // payload is a gzipped tar of files
)

const (
	healthTimeout = 90 * time.Second
	workerSettle  = 4 * time.Second
	stopGrace     = 10 * time.Second
)

// DeployRequest asks for a new version of an app.
type DeployRequest struct {
	App      string   `json:"app"`
	Source   string   `json:"source"`
	Ref      string   `json:"ref"` // image tag inside the upload, or in the registry
	Trigger  string   `json:"trigger"`
	Settings Settings `json:"settings"`
	Domains  []string `json:"domains"`
	// Env is added to the variables the app already has.
	Env []store.EnvVar `json:"env,omitempty"`
}

// DeployResult describes the version that is now online.
type DeployResult struct {
	App        string   `json:"app"`
	Deployment int64    `json:"deployment"`
	Domains    []string `json:"domains"`
}

// Deploy puts a new version of an app online, creating the app if needed.
func (c *Core) Deploy(ctx context.Context, r DeployRequest, payload io.Reader, report Reporter) (*DeployResult, error) {
	unlock, err := c.lockApp(r.App)
	if err != nil {
		return nil, err
	}
	defer unlock()

	hosts, err := c.checkDomains(r.App, r.Domains)
	if err != nil {
		return nil, err
	}
	if err := r.Settings.check(); err != nil {
		return nil, err
	}
	if err := checkEnv(r.Env); err != nil {
		return nil, err
	}
	app, err := c.Store.App(r.App)
	if errors.Is(err, store.ErrNotFound) {
		if app, err = c.Store.CreateApp(r.App); err == nil {
			report("Created app %s", r.App)
		}
	}
	if err != nil {
		return nil, err
	}
	r.Settings.apply(app)
	if err := c.Store.SaveApp(app); err != nil {
		return nil, err
	}
	for _, h := range hosts {
		if err := c.Store.AddDomain(app.ID, h); err != nil {
			return nil, err
		}
	}
	if err := c.Store.SetEnv(app.ID, r.Env); err != nil {
		return nil, err
	}
	if err := c.reconcile(ctx, app); err != nil {
		return nil, err
	}

	d := &store.Deployment{AppID: app.ID, Kind: store.KindImage, Trigger: r.Trigger}
	if r.Source == SourceStatic {
		d.Kind = store.KindStatic
	}
	if err := c.Store.CreateDeployment(d); err != nil {
		return nil, err
	}
	if err := c.fetch(ctx, app, d, r, payload, report); err != nil {
		err = c.fail(ctx, d, err)
		c.prune(ctx, app) // a failed image must not stay on the disk
		return nil, err
	}
	if err := c.release(ctx, app, d, report); err != nil {
		c.prune(ctx, app)
		return nil, err
	}
	return c.result(app, d)
}

func (c *Core) result(app *store.App, d *store.Deployment) (*DeployResult, error) {
	domains, err := c.Store.Domains(app.ID)
	return &DeployResult{App: app.Name, Deployment: d.ID, Domains: domains}, err
}

// fetch brings the new version onto the server and names it in d.Image.
func (c *Core) fetch(ctx context.Context, app *store.App, d *store.Deployment, r DeployRequest, payload io.Reader, report Reporter) error {
	repo := "berth/" + app.Name
	quiet := func(string) {}
	switch r.Source {
	case SourceStatic:
		d.Image = strconv.FormatInt(d.ID, 10)
		if err := c.Store.SaveDeployment(d); err != nil {
			return err
		}
		n, err := extract(c.siteDir(app.Name, d.Image), payload)
		if err != nil {
			return fmt.Errorf("receive files: %w", err)
		}
		if n == 0 {
			return errors.New("the directory is empty")
		}
		report("Received %d files", n)
		return nil

	case SourceUpload, SourceLocal:
		if !strings.HasPrefix(r.Ref, repo+":") {
			return fmt.Errorf("unexpected image name %q", r.Ref)
		}
		d.Image = r.Ref
		if err := c.Store.SaveDeployment(d); err != nil {
			return err
		}
		if r.Source == SourceLocal {
			break
		}
		zr, err := gzip.NewReader(payload)
		if err != nil {
			return fmt.Errorf("receive image: %w", err)
		}
		if err := c.Docker.LoadImage(ctx, zr, quiet); err != nil {
			return fmt.Errorf("load image: %w", err)
		}

	case SourceRegistry:
		report("Pulling %s", r.Ref)
		_, missing := c.Docker.InspectImage(ctx, r.Ref)
		if err := c.Docker.PullImage(ctx, r.Ref, quiet); err != nil {
			return fmt.Errorf("pull image: %w", err)
		}
		// Keep it under a name of our own: a tag like :latest moves, and
		// rollback has to find the exact version again.
		tag := strconv.FormatInt(d.ID, 10)
		if err := c.Docker.TagImage(ctx, r.Ref, repo, tag); err != nil {
			return err
		}
		d.Image = repo + ":" + tag
		if err := c.Store.SaveDeployment(d); err != nil {
			return err
		}
		if docker.IsNotFound(missing) {
			c.Docker.RemoveImage(ctx, r.Ref) // only drops the extra name
		}

	default:
		return fmt.Errorf("unknown source %q", r.Source)
	}

	img, err := c.Docker.InspectImage(ctx, d.Image)
	if err != nil {
		return err
	}
	v, err := c.Docker.Version(ctx)
	if err != nil {
		return err
	}
	if img.Architecture != v.Arch {
		return fmt.Errorf("the image is built for %s but the server is %s", img.Architecture, v.Arch)
	}
	return nil
}

// release takes a deployment whose image or files are on the server, starts
// it, moves the traffic over and retires the version before it. When anything
// goes wrong the old version stays online.
func (c *Core) release(ctx context.Context, app *store.App, d *store.Deployment, report Reporter) error {
	var old *store.Deployment
	if app.ActiveID != 0 {
		var err error
		if old, err = c.Store.Deployment(app.ID, app.ActiveID); err != nil {
			return c.fail(ctx, d, err)
		}
	}

	// Two copies of a worker would do its jobs twice, so it stops first.
	swapped := false
	if d.Kind == store.KindImage && app.Worker && old != nil && old.ContainerID != "" && !app.Stopped {
		report("Stopping the old worker")
		if err := c.Docker.StopContainer(ctx, old.ContainerID, stopGrace); err != nil && !docker.IsNotFound(err) {
			return c.fail(ctx, d, err)
		}
		swapped = true
	}
	undo := func(cause error) error {
		err := c.fail(ctx, d, cause)
		if swapped {
			if e := c.Docker.StartContainer(ctx, old.ContainerID); e != nil {
				return fmt.Errorf("%w (and the old worker did not start again: %v)", err, e)
			}
		}
		return err
	}

	if d.Kind == store.KindImage {
		if err := c.start(ctx, app, d, report); err != nil {
			return undo(err)
		}
	}

	wasStopped := app.Stopped
	app.Stopped = false
	if err := c.Store.SaveApp(app); err != nil {
		return undo(err)
	}
	if _, err := c.Store.Activate(app.ID, d); err != nil {
		return undo(err)
	}
	if err := c.applyCaddy(ctx); err != nil {
		app.Stopped = wasStopped
		return undo(errors.Join(err, c.Store.SaveApp(app), c.reactivate(app, old)))
	}
	app.ActiveID = d.ID
	report("Deployment %d is live", d.ID)

	// The new version is online: from here on problems are only leftovers,
	// which the next deployment cleans up.
	if old != nil {
		if old.HostPort != 0 && !wasStopped {
			time.Sleep(time.Second) // let Caddy finish requests in flight
		}
		if err := c.retire(ctx, old); err != nil {
			report("Warning: could not remove the old container: %v", err)
		}
	}
	if err := c.prune(ctx, app); err != nil {
		report("Warning: could not clean up old versions: %v", err)
	}
	return nil
}

func (c *Core) reactivate(app *store.App, old *store.Deployment) error {
	_, err := c.Store.Activate(app.ID, old)
	return err
}

// start creates the container of d and waits until it works.
func (c *Core) start(ctx context.Context, app *store.App, d *store.Deployment, report Reporter) error {
	spec := docker.ContainerSpec{
		Name:  fmt.Sprintf("berth-%s-%d", app.Name, d.ID),
		Image: d.Image,
		Labels: map[string]string{
			docker.LabelApp:        app.Name,
			docker.LabelDeployment: strconv.FormatInt(d.ID, 10),
		},
		MemoryMB: app.MemoryMB,
		CPUs:     app.CPUs,
		Network:  network,
		Alias:    app.Name,
	}
	vars, err := c.Store.Env(app.ID)
	if err != nil {
		return err
	}
	envPort := ""
	for _, v := range vars {
		spec.Env = append(spec.Env, v.Key+"="+v.Value)
		if v.Key == "PORT" {
			envPort = v.Value
		}
	}
	if !app.Worker {
		if spec.Port, err = c.port(ctx, app, d, envPort); err != nil {
			return err
		}
		if envPort == "" {
			spec.Env = append(spec.Env, fmt.Sprintf("PORT=%d", spec.Port))
		}
		if err := c.Store.ReservePort(d, portFree); err != nil {
			return err
		}
		spec.HostPort = d.HostPort
	}
	vols, err := c.Store.Volumes(app.ID)
	if err != nil {
		return err
	}
	for _, v := range vols {
		spec.Volumes = append(spec.Volumes, v.Name+":"+v.Path)
	}

	if err := c.Docker.EnsureNetwork(ctx, network); err != nil {
		return err
	}
	report("Starting container")
	if d.ContainerID, err = c.Docker.CreateContainer(ctx, spec); err != nil {
		return err
	}
	if err := c.Store.SaveDeployment(d); err != nil {
		return err
	}
	if err := c.Docker.StartContainer(ctx, d.ContainerID); err != nil {
		return err
	}
	if err := c.waitHealthy(ctx, app, d, spec.Port, report); err != nil {
		return err
	}
	return c.Docker.KeepRunning(ctx, d.ContainerID)
}

// port finds out which port the app listens on: the --port setting wins, then
// the app's own PORT variable, then EXPOSE.
func (c *Core) port(ctx context.Context, app *store.App, d *store.Deployment, envPort string) (int, error) {
	if app.Port != 0 {
		return app.Port, nil
	}
	if envPort != "" {
		p, err := strconv.Atoi(envPort)
		if err != nil || p < 1 || p > 65535 {
			return 0, fmt.Errorf("the variable PORT is %q, which is not a port", envPort)
		}
		return p, nil
	}
	img, err := c.Docker.InspectImage(ctx, d.Image)
	if err != nil {
		return 0, err
	}
	var ports []string
	for p := range img.Config.ExposedPorts {
		if n, ok := strings.CutSuffix(p, "/tcp"); ok {
			ports = append(ports, n)
		}
	}
	slices.Sort(ports)
	switch len(ports) {
	case 1:
		return strconv.Atoi(ports[0])
	case 0:
		return 0, errors.New("the image does not say which port it listens on: pass --port, or --worker if it has none")
	}
	return 0, fmt.Errorf("the image exposes several ports (%s): pick one with --port", strings.Join(ports, ", "))
}

func portFree(p int) bool {
	l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p))
	if err != nil {
		return false
	}
	l.Close()
	return true
}

func (c *Core) waitHealthy(ctx context.Context, app *store.App, d *store.Deployment, port int, report Reporter) error {
	timeout := healthTimeout
	if app.Worker {
		timeout = workerSettle
		report("Checking that the worker keeps running")
	} else {
		report("Waiting for the app to answer on port %d", port)
	}
	host := "localhost"
	if domains, err := c.Store.Domains(app.ID); err == nil && len(domains) > 0 {
		host = domains[0] // some frameworks reject hosts they do not know
	}
	path := app.Health
	if path == "" {
		path = "/"
	}
	client := &http.Client{
		Timeout:       5 * time.Second,
		Transport:     &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}

	last := "it never answered"
	for deadline := time.Now().Add(timeout); time.Now().Before(deadline); time.Sleep(300 * time.Millisecond) {
		s, err := c.Docker.ContainerState(ctx, d.ContainerID)
		if err != nil {
			return err
		}
		if !s.Running {
			if s.OOMKilled {
				return fmt.Errorf("the app ran out of memory (limit %d MB): raise it with --memory", app.MemoryMB)
			}
			return fmt.Errorf("the app exited with code %d", s.ExitCode)
		}
		if app.Worker {
			continue
		}
		req, err := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("http://127.0.0.1:%d%s", d.HostPort, path), nil)
		if err != nil {
			return err
		}
		req.Host = host
		req.Header.Set("X-Forwarded-Proto", "https")
		req.Header.Set("User-Agent", "berth-health-check")
		res, err := client.Do(req)
		if err != nil {
			continue // nobody listens yet
		}
		res.Body.Close()
		if app.Health == "" || res.StatusCode < 400 {
			return nil
		}
		last = fmt.Sprintf("%s answered %s", path, res.Status)
	}
	if app.Worker {
		return nil
	}
	return fmt.Errorf("the app was not healthy after %s: %s (is %d the right port, and does the app listen on 0.0.0.0?)", timeout, last, port)
}

// FailedError is a deployment that did not make it. Log has the last lines the
// app printed.
type FailedError struct {
	Err error
	Log string
}

func (e *FailedError) Error() string { return e.Err.Error() }
func (e *FailedError) Unwrap() error { return e.Err }

// fail records the failure of d and removes its container.
func (c *Core) fail(ctx context.Context, d *store.Deployment, cause error) error {
	failed := &FailedError{Err: cause}
	if d.ContainerID != "" {
		var buf bytes.Buffer
		if c.Docker.Logs(ctx, d.ContainerID, 40, false, &buf) == nil {
			failed.Log = buf.String()
		}
		if err := c.Docker.RemoveContainer(ctx, d.ContainerID); err != nil {
			failed.Err = fmt.Errorf("%w (cleanup: %v)", failed.Err, err)
		}
	}
	d.Status, d.Error, d.Log = store.StatusFailed, cause.Error(), failed.Log
	d.ContainerID, d.HostPort, d.FinishedAt = "", 0, time.Now().Unix()
	if err := c.Store.SaveDeployment(d); err != nil {
		failed.Err = fmt.Errorf("%w (cleanup: %v)", failed.Err, err)
	}
	return failed
}

// retire removes the container of a version that no longer gets traffic.
func (c *Core) retire(ctx context.Context, d *store.Deployment) error {
	if d.ContainerID != "" {
		if err := c.Docker.StopContainer(ctx, d.ContainerID, stopGrace); err != nil && !docker.IsNotFound(err) {
			return err
		}
		if err := c.Docker.RemoveContainer(ctx, d.ContainerID); err != nil {
			return err
		}
	}
	d.Status, d.ContainerID, d.HostPort = store.StatusRetired, "", 0
	return c.Store.SaveDeployment(d)
}

// reconcile cleans up after a deployment that was cut off, for example by a
// reboot. The caller holds the app lock, so nothing else is in flight.
func (c *Core) reconcile(ctx context.Context, app *store.App) error {
	containers, err := c.Docker.Containers(ctx, app.Name)
	if err != nil {
		return err
	}
	active := strconv.FormatInt(app.ActiveID, 10)
	var stale []string
	for _, ct := range containers {
		if ct.Labels[docker.LabelDeployment] != active {
			stale = append(stale, ct.ID)
		}
	}
	deps, err := c.Store.Deployments(app.ID, 0)
	if err != nil {
		return err
	}
	deps = slices.DeleteFunc(deps, func(d *store.Deployment) bool {
		return d.ID == app.ActiveID || (d.Status != store.StatusDeploying && d.HostPort == 0 && d.ContainerID == "")
	})
	if len(stale) == 0 && len(deps) == 0 {
		return nil
	}
	// Caddy may still point at a container that is about to go.
	if err := c.applyCaddy(ctx); err != nil {
		return err
	}
	for _, id := range stale {
		if err := c.Docker.RemoveContainer(ctx, id); err != nil {
			return err
		}
	}
	for _, d := range deps {
		if d.Status == store.StatusDeploying {
			d.Status, d.Error, d.FinishedAt = store.StatusFailed, "interrupted", time.Now().Unix()
		}
		d.HostPort, d.ContainerID = 0, ""
		if err := c.Store.SaveDeployment(d); err != nil {
			return err
		}
	}
	return nil
}

// prune deletes all but the newest versions of an app from the disk.
func (c *Core) prune(ctx context.Context, app *store.App) error {
	deps, err := c.Store.Deployments(app.ID, 0)
	if err != nil {
		return err
	}
	keep := map[string]bool{}
	for _, d := range deps { // newest first
		if len(keep) < keepImages && (d.Status == store.StatusActive || d.Status == store.StatusRetired) {
			keep[d.Image] = true
		}
	}
	for _, d := range deps {
		if d.Image == "" || d.Status == store.StatusPruned || keep[d.Image] {
			continue
		}
		if err := c.removeVersion(ctx, app, d); err != nil {
			return err
		}
		if d.Status == store.StatusFailed {
			d.Image = ""
		} else {
			d.Status = store.StatusPruned
		}
		if err := c.Store.SaveDeployment(d); err != nil {
			return err
		}
	}
	return nil
}

func (c *Core) removeVersion(ctx context.Context, app *store.App, d *store.Deployment) error {
	if d.Image == "" {
		return nil
	}
	if d.Kind == store.KindStatic {
		return os.RemoveAll(c.siteDir(app.Name, d.Image))
	}
	return c.Docker.RemoveImage(ctx, d.Image)
}

// extract unpacks a gzipped tar into a new directory. os.Root keeps every
// path inside it.
func extract(dir string, r io.Reader) (files int, err error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}
	// Caddy must be able to read all of this, whatever the umask is.
	for _, p := range []string{filepath.Dir(filepath.Dir(dir)), filepath.Dir(dir), dir} {
		if err := os.Chmod(p, 0o755); err != nil {
			return 0, err
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return 0, err
	}
	defer root.Close()
	zr, err := gzip.NewReader(r)
	if err != nil {
		return 0, err
	}
	for tr := tar.NewReader(zr); ; {
		h, err := tr.Next()
		if err == io.EOF {
			// Read on to the gzip checksum, which catches a cut-off upload.
			_, err = io.Copy(io.Discard, zr)
			return files, err
		}
		if err != nil {
			return files, err
		}
		name := filepath.FromSlash(strings.Trim(h.Name, "/"))
		switch h.Typeflag {
		case tar.TypeDir:
			if err := mkdir(root, name); err != nil {
				return files, err
			}
		case tar.TypeReg:
			if err := mkdir(root, filepath.Dir(name)); err != nil {
				return files, err
			}
			f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
			if err != nil {
				return files, err
			}
			_, err = io.Copy(f, tr)
			if err = errors.Join(err, f.Chmod(0o644), f.Close()); err != nil {
				return files, err
			}
			files++
		default:
			return files, fmt.Errorf("%s is not a regular file", h.Name)
		}
	}
}

func mkdir(root *os.Root, name string) error {
	if name == "." || name == "" {
		return nil
	}
	if err := mkdir(root, filepath.Dir(name)); err != nil {
		return err
	}
	if err := root.Mkdir(name, 0o755); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return nil
		}
		return err
	}
	return root.Chmod(name, 0o755)
}
