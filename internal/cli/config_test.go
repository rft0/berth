package cli

import (
	"path/filepath"
	"testing"

	"berth/internal/remote"
)

func TestConfig(t *testing.T) {
	t.Setenv("BERTH_CONFIG", filepath.Join(t.TempDir(), "config.json"))
	const url = "https://berth.example.com"
	c, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if name := c.nameOf(url); name != "berth.example.com" {
		t.Errorf("new name: %s", name)
	}
	c.add("old", "root@203.0.113.10")
	c.Logins[url] = "token"
	if err := c.add("web", url); err != nil {
		t.Fatal(err)
	}
	if c, err = loadConfig(); err != nil {
		t.Fatal(err)
	}
	if name := c.nameOf(url); name != "web" {
		t.Errorf("known name: %s", name)
	}
	for _, flag := range []string{"", "web", url} {
		s, err := c.target(flag)
		if d, ok := s.(*remote.Dashboard); err != nil || !ok || d.URL != url || d.Token != "token" {
			t.Errorf("target(%q) = %v, %v", flag, s, err)
		}
	}
	for flag, want := range map[string]remote.Target{"old": "root@203.0.113.10", "me@host": "me@host"} {
		if s, err := c.target(flag); err != nil || s != want {
			t.Errorf("target(%q) = %v, %v", flag, s, err)
		}
	}
	if _, err := c.target("https://unknown.example.com"); err == nil {
		t.Error("a dashboard without a login was accepted")
	}
	if _, err := c.dashboard("old"); err == nil {
		t.Error("an SSH server was taken for a dashboard")
	}

	c.add("twin", url)
	c.remove("web")
	if c.Logins[url] == "" {
		t.Error("the login went although another name uses it")
	}
	c.remove("twin")
	if len(c.Logins) != 0 || c.Current != "" {
		t.Errorf("left over: %v", c)
	}
}
