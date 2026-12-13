package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"berth/internal/remote"
)

// config remembers your servers. It lives on the PC, not in your projects.
type config struct {
	Current string            `json:"current"`
	Servers map[string]string `json:"servers"` // name -> SSH destination
}

func configPath() (string, error) {
	if p := os.Getenv("BERTH_CONFIG"); p != "" {
		return p, nil
	}
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "berth", "config.json"), err
}

func loadConfig() (*config, error) {
	c := &config{Servers: map[string]string{}}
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

// target picks the server: --server as a saved name or an SSH destination,
// then the current server, then this machine if it is one.
func (c *config) target(flag string) (remote.Target, error) {
	name := flag
	if name == "" {
		name = c.Current
	}
	if host, ok := c.Servers[name]; ok {
		return remote.Target(host), nil
	}
	if flag != "" {
		return remote.Target(flag), remote.CheckHost(flag)
	}
	if onServer() {
		return "", nil
	}
	return "", errors.New("no server yet: run `berth setup user@host`")
}
