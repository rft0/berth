package store

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "berth.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	app, err := s.CreateApp("blog")
	if err != nil {
		t.Fatal(err)
	}
	if app.MemoryMB != 512 || app.ActiveID != 0 {
		t.Errorf("bad defaults: %+v", app)
	}
	if _, err := s.CreateApp("blog"); !IsDuplicate(err) {
		t.Errorf("duplicate app: %v", err)
	}

	var deps [2]*Deployment
	for i := range deps {
		deps[i] = &Deployment{AppID: app.ID, Kind: KindImage, Image: "x"}
		if err := s.CreateDeployment(deps[i]); err != nil {
			t.Fatal(err)
		}
		if err := s.ReservePort(deps[i], func(p int) bool { return p != minPort }); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Activate(app.ID, deps[i]); err != nil {
			t.Fatal(err)
		}
	}
	if deps[0].HostPort != minPort+1 || deps[1].HostPort != minPort+2 {
		t.Errorf("ports %d and %d", deps[0].HostPort, deps[1].HostPort)
	}

	if err := s.AddDomain(app.ID, "a.com"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetEnv(app.ID, []EnvVar{{Key: "A", Value: "1"}, {Key: "A", Value: "2", Secret: true}}); err != nil {
		t.Fatal(err)
	}

	// Everything survives a restart.
	s.Close()
	if s, err = Open(path); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if app, err = s.App("blog"); err != nil || app.ActiveID != deps[1].ID {
		t.Fatalf("active %+v, %v", app, err)
	}
	if d, _ := s.Deployment(app.ID, deps[0].ID); d.Status != StatusRetired {
		t.Errorf("old deployment is %s", d.Status)
	}
	if env, _ := s.Env(app.ID); len(env) != 1 || env[0] != (EnvVar{"A", "2", true}) {
		t.Errorf("env %+v", env)
	}

	if err := s.DeleteApp(app.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DomainOwner("a.com"); !errors.Is(err, ErrNotFound) {
		t.Errorf("the domain outlived its app: %v", err)
	}
}

// The one dashboard password of earlier versions becomes the account "admin".
func TestMigratePassword(t *testing.T) {
	path := filepath.Join(t.TempDir(), "berth.db")
	all := migrations
	migrations = all[:2]
	s, err := Open(path)
	migrations = all
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetSetting("dashboard_password", "hash"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if s, err = Open(path); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	accounts, err := s.Accounts()
	if err != nil || len(accounts) != 1 {
		t.Fatalf("%v, %v", accounts, err)
	}
	if a := accounts[0]; a.Name != "admin" || a.Password != "hash" || !a.Admin || a.CreatedAt == 0 {
		t.Errorf("got %+v", a)
	}
	if old, _ := s.Setting("dashboard_password"); old != "" {
		t.Error("the old password is still there")
	}
}
