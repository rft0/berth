// Package agent answers one request from a client. It maps method names to
// core functions and knows nothing about SSH, so that an HTTP API can call the
// same handlers later.
package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"

	"berth/internal/core"
	"berth/internal/proto"
	"berth/internal/store"
)

// call is the state of one request.
type call struct {
	core    *core.Core
	payload io.Reader
	out     *writer
}

func (c *call) report(format string, args ...any) {
	c.out.frame(proto.Frame{Type: proto.Event, Text: fmt.Sprintf(format, args...)})
}

type handler func(ctx context.Context, c *call, params json.RawMessage) (any, error)

// on adapts a function with typed params.
func on[P any](fn func(context.Context, *call, P) (any, error)) handler {
	return func(ctx context.Context, c *call, raw json.RawMessage) (any, error) {
		var p P
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &p); err != nil {
				return nil, fmt.Errorf("bad request: %w", err)
			}
		}
		return fn(ctx, c, p)
	}
}

type none struct{}

// SetEnv is the params of env.set.
type SetEnv struct {
	App     string         `json:"app"`
	Vars    []store.EnvVar `json:"vars"`
	Restart bool           `json:"restart"`
}

// Update is the params of update.
type Update struct {
	App      string        `json:"app"`
	Settings core.Settings `json:"settings"`
}

var handlers = map[string]handler{
	"setup": on(func(ctx context.Context, c *call, _ none) (any, error) {
		return nil, c.core.Setup(ctx, c.report, c.out)
	}),
	"info": on(func(ctx context.Context, c *call, _ none) (any, error) { return c.core.Info(ctx) }),
	"list": on(func(ctx context.Context, c *call, _ none) (any, error) { return c.core.List(ctx) }),
	"deploy": on(func(ctx context.Context, c *call, p core.DeployRequest) (any, error) {
		return c.core.Deploy(ctx, p, c.payload, c.report)
	}),
	"rollback": on(func(ctx context.Context, c *call, p proto.Rollback) (any, error) {
		return c.core.Rollback(ctx, p.App, p.ID, c.report)
	}),
	"update": on(func(ctx context.Context, c *call, p Update) (any, error) {
		return nil, c.core.Update(ctx, p.App, p.Settings, c.report)
	}),
	"restart": on(func(ctx context.Context, c *call, p proto.Action) (any, error) {
		return nil, c.core.Restart(ctx, p.App, p.Trigger, c.report)
	}),
	"stop": on(func(ctx context.Context, c *call, p proto.App) (any, error) {
		return nil, c.core.Stop(ctx, p.App)
	}),
	"remove": on(func(ctx context.Context, c *call, p proto.Remove) (any, error) {
		return nil, c.core.Remove(ctx, p.App, p.Volumes, c.report)
	}),
	"deployments": on(func(ctx context.Context, c *call, p proto.Deployments) (any, error) {
		return c.core.Deployments(p.App, p.Limit)
	}),
	"activity": on(func(ctx context.Context, c *call, p proto.Deployments) (any, error) {
		return c.core.Activity(p.Limit)
	}),
	"logs": on(func(ctx context.Context, c *call, p proto.Logs) (any, error) {
		// The client keeps its side open while it listens, so the end of the
		// input means that it left. Without this, following a silent app would
		// leave a process behind.
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		go func() {
			io.Copy(io.Discard, c.payload)
			cancel()
		}()
		err := c.core.Logs(ctx, p.App, p.ID, p.Tail, p.Follow, c.out)
		if ctx.Err() != nil {
			err = nil
		}
		return nil, err
	}),
	"domain.add": on(func(ctx context.Context, c *call, p proto.Domain) (any, error) {
		return nil, c.core.AddDomain(ctx, p.App, p.Host)
	}),
	"domain.remove": on(func(ctx context.Context, c *call, p proto.Domain) (any, error) {
		return nil, c.core.RemoveDomain(ctx, p.App, p.Host)
	}),
	"env.list": on(func(ctx context.Context, c *call, p proto.App) (any, error) { return c.core.Env(p.App) }),
	"env.set": on(func(ctx context.Context, c *call, p SetEnv) (any, error) {
		return nil, c.core.SetEnv(ctx, p.App, p.Vars, p.Restart, c.report)
	}),
	"env.unset": on(func(ctx context.Context, c *call, p proto.EnvUnset) (any, error) {
		return nil, c.core.UnsetEnv(ctx, p.App, p.Key, p.Restart, c.report)
	}),
	"volume.list": on(func(ctx context.Context, c *call, p proto.App) (any, error) { return c.core.Volumes(p.App) }),
	"volume.add": on(func(ctx context.Context, c *call, p proto.Volume) (any, error) {
		return nil, c.core.AddVolume(ctx, p.App, p.Path, c.report)
	}),
	"volume.remove": on(func(ctx context.Context, c *call, p proto.Volume) (any, error) {
		return nil, c.core.RemoveVolume(ctx, p.App, p.Path, c.report)
	}),
	"caddy.full": on(func(ctx context.Context, c *call, _ none) (any, error) { return c.core.CaddyFull() }),
	"caddy.get": on(func(ctx context.Context, c *call, p proto.Caddy) (any, error) {
		return c.core.CaddyPart(p.Part, p.App)
	}),
	"caddy.set": on(func(ctx context.Context, c *call, p proto.Caddy) (any, error) {
		return nil, c.core.SetCaddyPart(ctx, p.Part, p.App, p.Text)
	}),
	"dashboard.enable": on(func(ctx context.Context, c *call, p proto.Dashboard) (any, error) {
		return nil, c.core.EnableDashboard(ctx, p.Host, c.report)
	}),
	"dashboard.disable": on(func(ctx context.Context, c *call, _ none) (any, error) {
		return nil, c.core.DisableDashboard(ctx)
	}),
	"dashboard.restart": on(func(ctx context.Context, c *call, _ none) (any, error) {
		return nil, c.core.RestartDashboard(ctx)
	}),
	"account.list": on(func(ctx context.Context, c *call, _ none) (any, error) { return c.core.Accounts() }),
	"account.add": on(func(ctx context.Context, c *call, p proto.Account) (any, error) {
		return nil, c.core.AddAccount(p.Name, p.Password, p.Admin)
	}),
	"account.password": on(func(ctx context.Context, c *call, p proto.Account) (any, error) {
		return nil, c.core.SetPassword(p.Name, p.Password)
	}),
	"account.remove": on(func(ctx context.Context, c *call, p proto.Account) (any, error) {
		return nil, c.core.RemoveAccount(p.Name)
	}),
}

// Serve reads one request from in and answers it on out.
func Serve(ctx context.Context, in io.Reader, out io.Writer) {
	w := &writer{enc: json.NewEncoder(out)}
	value, err := serve(ctx, in, w)
	finish(w, value, err)
}

// Run answers one call for a core that is already open.
func Run(ctx context.Context, c *core.Core, method string, params json.RawMessage, payload io.Reader, out io.Writer) {
	w := &writer{enc: json.NewEncoder(out)}
	value, err := run(ctx, &call{core: c, payload: payload, out: w}, method, params)
	finish(w, value, err)
}

func run(ctx context.Context, c *call, method string, params json.RawMessage) (any, error) {
	h, ok := handlers[method]
	if !ok {
		return nil, fmt.Errorf("the server does not know %q: run `berth upgrade`", method)
	}
	return h(ctx, c, params)
}

func finish(w *writer, value any, err error) {
	if err != nil {
		f := proto.Frame{Type: proto.Error, Text: err.Error()}
		var failed *core.FailedError
		if errors.As(err, &failed) {
			f.Data = []byte(failed.Log)
		}
		w.frame(f)
		return
	}
	raw, err := json.Marshal(value)
	if err != nil {
		w.frame(proto.Frame{Type: proto.Error, Text: err.Error()})
		return
	}
	w.frame(proto.Frame{Type: proto.Result, Value: raw})
}

func serve(ctx context.Context, in io.Reader, w *writer) (any, error) {
	br := bufio.NewReaderSize(in, 64<<10)
	line, err := br.ReadBytes('\n')
	if err != nil {
		return nil, fmt.Errorf("read request: %w", err)
	}
	var req proto.Request
	if err := json.Unmarshal(line, &req); err != nil {
		return nil, fmt.Errorf("bad request: %w", err)
	}
	if req.Version != proto.Version {
		return nil, fmt.Errorf("berth on your PC and on the server do not match (protocol %d and %d): update the older one; `berth upgrade` updates the server", req.Version, proto.Version)
	}
	c, err := core.Open()
	if err != nil {
		return nil, err
	}
	defer c.Close()
	return run(ctx, &call{core: c, payload: br, out: w}, req.Method, req.Params)
}

// writer sends frames. Used as an io.Writer it sends output frames.
type writer struct {
	mu  sync.Mutex
	enc *json.Encoder
}

func (w *writer) frame(f proto.Frame) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.enc.Encode(f)
}

func (w *writer) Write(p []byte) (int, error) {
	if err := w.frame(proto.Frame{Type: proto.Output, Data: p}); err != nil {
		return 0, err
	}
	return len(p), nil
}
