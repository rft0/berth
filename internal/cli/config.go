package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"berth/internal/remote"
)

// config remembers your servers. It lives on the PC, not in your projects.
type config struct {
	Current string            `json:"current"`
	Servers map[string]string `json:"servers"`          // name -> SSH destination or address of a dashboard
	Logins  map[string]string `json:"logins,omitempty"` // address of a dashboard -> token
}

func configPath() (string, error) {
	if p := os.Getenv("BERTH_CONFIG"); p != "" {
		return p, nil
	}
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "berth", "config.json"), err
}

func loadConfig() (*config, error) {
	c := &config{Servers: map[string]string{}, Logins: map[string]string{}}
	path, err := configPath()
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, c); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if c.Servers == nil {
		c.Servers = map[string]string{}
	}
	if c.Logins == nil {
		c.Logins = map[string]string{}
	}
	return c, nil
}

func (c *config) save() error {
	path, err := configPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o600)
}

// checkNew makes sure that name does not already stand for another server.
func (c *config) checkNew(name, host string) error {
	if old, ok := c.Servers[name]; ok && old != host {
		return fmt.Errorf("the name %q already belongs to %s: pick another one", name, old)
	}
	return nil
}

// add remembers a server and makes it the current one.
func (c *config) add(name, host string) error {
	c.Servers[name] = host
	c.Current = name
	return c.save()
}

// nameOf returns the name of a server, which is its domain for a new one.
func (c *config) nameOf(url string) string {
	for _, name := range slices.Sorted(maps.Keys(c.Servers)) {
		if c.Servers[name] == url {
			return name
		}
	}
	_, host, _ := strings.Cut(url, "://")
	return host
}

// remove forgets a server and, unless another name still uses it, its login.
func (c *config) remove(name string) {
	host := c.Servers[name]
	delete(c.Servers, name)
	if c.Current == name {
		c.Current = ""
	}
	if !slices.Contains(slices.Collect(maps.Values(c.Servers)), host) {
		delete(c.Logins, host)
	}
}

// server returns the connection for an SSH destination or a dashboard.
func (c *config) server(host string) remote.Server {
	if remote.IsURL(host) {
		return &remote.Dashboard{URL: host, Token: c.Logins[host]}
	}
	return remote.Target(host)
}

// target picks the server: --server as a saved name or an address, then the
// current server, then this machine if it is one.
func (c *config) target(flag string) (remote.Server, error) {
	name := flag
	if name == "" {
		name = c.Current
	}
	if host, ok := c.Servers[name]; ok {
		return c.server(host), nil
	}
	if _, ok := c.Logins[flag]; ok {
		return c.server(flag), nil
	}
	if flag != "" {
		return remote.Target(flag), remote.CheckHost(flag)
	}
	if onServer() {
		return remote.Target(""), nil
	}
	return nil, errors.New("no server yet: run `berth login <domain of your dashboard>`, or `berth setup user@host` for a new server")
}
