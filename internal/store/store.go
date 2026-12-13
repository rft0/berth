// Package store keeps all berth state in one SQLite file on the server.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// ErrNotFound is returned when a row does not exist.
var ErrNotFound = errors.New("not found")

// Deployment statuses.
const (
	StatusDeploying = "deploying"
	StatusActive    = "active"
	StatusRetired   = "retired" // was active once, can be rolled back to
	StatusFailed    = "failed"
	StatusPruned    = "pruned" // was active once, its image is gone
)

// Deployment kinds.
const (
	KindImage  = "image"
	KindStatic = "static"
)

// Host ports handed out to containers.
const (
	minPort = 20000
	maxPort = 29999
)

// App is one deployed application and its settings.
type App struct {
	ID       int64
	Name     string
	Port     int // port inside the container, 0 = detect from EXPOSE
	Worker   bool
	MemoryMB int
	CPUs     float64 // 0 = no limit
	Health   string  // "" = any HTTP answer is healthy
	SPA      bool
	Stopped  bool
	Caddy    string // extra Caddy directives for this app's site
	ActiveID int64  // 0 = never deployed
}

// Deployment is one attempt to put a version of an app online.
type Deployment struct {
	ID          int64  `json:"id"`
	AppID       int64  `json:"-"`
	Kind        string `json:"kind"`
	Image       string `json:"image"` // image tag, or the site directory name for static
	Status      string `json:"status"`
	Trigger     string `json:"trigger"`
	HostPort    int    `json:"host_port"`
	ContainerID string `json:"container_id"`
	Error       string `json:"error"`
	Log         string `json:"log,omitempty"`
	CreatedAt   int64  `json:"created_at"`
	FinishedAt  int64  `json:"finished_at"`
}

// EnvVar is one environment variable of an app.
type EnvVar struct {
	Key    string `json:"key"`
	Value  string `json:"value"`
	Secret bool   `json:"secret"`
}

// Volume is a persistent directory of an app.
type Volume struct {
	Path string `json:"path"`
	Name string `json:"name"`
}

// Each entry runs once, in order. Never edit an entry that has shipped; append.
var migrations = []string{`
CREATE TABLE apps (
	id        INTEGER PRIMARY KEY,
	name      TEXT NOT NULL UNIQUE,
	port      INTEGER NOT NULL DEFAULT 0,
	worker    INTEGER NOT NULL DEFAULT 0,
	memory_mb INTEGER NOT NULL DEFAULT 512,
	cpus      REAL NOT NULL DEFAULT 0,
	health    TEXT NOT NULL DEFAULT '',
	spa       INTEGER NOT NULL DEFAULT 0,
	stopped   INTEGER NOT NULL DEFAULT 0,
	caddy     TEXT NOT NULL DEFAULT '',
	active_id INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE domains (
	host   TEXT PRIMARY KEY,
	app_id INTEGER NOT NULL REFERENCES apps(id) ON DELETE CASCADE
);
CREATE TABLE env (
	app_id INTEGER NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
	key    TEXT NOT NULL,
	value  TEXT NOT NULL,
	secret INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (app_id, key)
);
CREATE TABLE volumes (
	app_id INTEGER NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
	path   TEXT NOT NULL,
	name   TEXT NOT NULL,
	PRIMARY KEY (app_id, path)
);
CREATE TABLE deployments (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	app_id       INTEGER NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
	kind         TEXT NOT NULL,
	image        TEXT NOT NULL DEFAULT '',
	status       TEXT NOT NULL,
	trigger      TEXT NOT NULL DEFAULT '',
	host_port    INTEGER NOT NULL DEFAULT 0,
	container_id TEXT NOT NULL DEFAULT '',
	error        TEXT NOT NULL DEFAULT '',
	log          TEXT NOT NULL DEFAULT '',
	created_at   INTEGER NOT NULL,
	finished_at  INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX deployments_app ON deployments(app_id, id);
CREATE UNIQUE INDEX deployments_port ON deployments(host_port) WHERE host_port > 0;
CREATE TABLE settings (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);
`, `
CREATE TABLE sessions (
	token   TEXT PRIMARY KEY, -- hashed
	expires INTEGER NOT NULL
);
`, `
CREATE TABLE accounts (
	id         INTEGER PRIMARY KEY,
	name       TEXT NOT NULL UNIQUE,
	password   TEXT NOT NULL, -- hashed
	admin      INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL
);
-- the one password from before becomes the account "admin"
INSERT INTO accounts (name, password, admin, created_at)
	SELECT 'admin', value, 1, unixepoch() FROM settings WHERE key = 'dashboard_password';
DELETE FROM settings WHERE key = 'dashboard_password';
DROP TABLE sessions;
CREATE TABLE sessions (
	token      TEXT PRIMARY KEY, -- hashed
	account_id INTEGER NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
	expires    INTEGER NOT NULL
);
`}

// Store is the SQLite database.
type Store struct{ db *sql.DB }

// Open opens the database, creating and migrating it when needed.
func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	// The file holds secrets: create it private before SQLite touches it. The
	// WAL files SQLite adds next to it inherit these permissions.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	f.Close()

	q := url.Values{}
	q.Add("_pragma", "busy_timeout(10000)")
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "foreign_keys(1)")
	q.Add("_pragma", "synchronous(NORMAL)")
	q.Add("_txlock", "immediate")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("open database %s: %w", path, err)
	}
	return s, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	return s.tx(func(tx *sql.Tx) error {
		var v int
		if err := tx.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
			return err
		}
		if v > len(migrations) {
			return fmt.Errorf("database was created by a newer berth (schema %d, this berth knows %d)", v, len(migrations))
		}
		for ; v < len(migrations); v++ {
			if _, err := tx.Exec(migrations[v]); err != nil {
				return err
			}
		}
		_, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", v))
		return err
	})
}

func (s *Store) tx(fn func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

const appCols = "id, name, port, worker, memory_mb, cpus, health, spa, stopped, caddy, active_id"

type scanner interface{ Scan(...any) error }

func scanApp(r scanner) (*App, error) {
	var a App
	err := r.Scan(&a.ID, &a.Name, &a.Port, &a.Worker, &a.MemoryMB, &a.CPUs, &a.Health, &a.SPA, &a.Stopped, &a.Caddy, &a.ActiveID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &a, err
}

// App finds an app by name.
func (s *Store) App(name string) (*App, error) {
	return scanApp(s.db.QueryRow("SELECT "+appCols+" FROM apps WHERE name = ?", name))
}

// Apps lists all apps by name.
func (s *Store) Apps() ([]*App, error) {
	rows, err := s.db.Query("SELECT " + appCols + " FROM apps ORDER BY name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*App
	for rows.Next() {
		a, err := scanApp(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// CreateApp adds an app with default settings.
func (s *Store) CreateApp(name string) (*App, error) {
	if _, err := s.db.Exec("INSERT INTO apps (name) VALUES (?)", name); err != nil {
		return nil, err
	}
	return s.App(name)
}

// SaveApp writes the app's settings. It leaves the active deployment alone.
func (s *Store) SaveApp(a *App) error {
	_, err := s.db.Exec(`UPDATE apps SET port=?, worker=?, memory_mb=?, cpus=?, health=?, spa=?, stopped=?, caddy=? WHERE id=?`,
		a.Port, a.Worker, a.MemoryMB, a.CPUs, a.Health, a.SPA, a.Stopped, a.Caddy, a.ID)
	return err
}

// DeleteApp removes an app and everything that belongs to it.
func (s *Store) DeleteApp(id int64) error {
	_, err := s.db.Exec("DELETE FROM apps WHERE id = ?", id)
	return err
}

// Domains lists the hostnames of an app.
func (s *Store) Domains(appID int64) ([]string, error) {
	rows, err := s.db.Query("SELECT host FROM domains WHERE app_id = ? ORDER BY rowid", appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// DomainOwner returns the name of the app that uses host, or ErrNotFound.
func (s *Store) DomainOwner(host string) (string, error) {
	var name string
	err := s.db.QueryRow("SELECT a.name FROM domains d JOIN apps a ON a.id = d.app_id WHERE d.host = ?", host).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return name, err
}

// AddDomain gives a hostname to an app.
func (s *Store) AddDomain(appID int64, host string) error {
	_, err := s.db.Exec("INSERT INTO domains (host, app_id) VALUES (?, ?)", host, appID)
	return err
}

// RemoveDomain takes a hostname away from an app.
func (s *Store) RemoveDomain(appID int64, host string) error {
	return affected(s.db.Exec("DELETE FROM domains WHERE app_id = ? AND host = ?", appID, host))
}

// Env lists the environment variables of an app.
func (s *Store) Env(appID int64) ([]EnvVar, error) {
	rows, err := s.db.Query("SELECT key, value, secret FROM env WHERE app_id = ? ORDER BY key", appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EnvVar
	for rows.Next() {
		var e EnvVar
		if err := rows.Scan(&e.Key, &e.Value, &e.Secret); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// SetEnv adds or replaces variables, all or none.
func (s *Store) SetEnv(appID int64, vars []EnvVar) error {
	return s.tx(func(tx *sql.Tx) error {
		for _, v := range vars {
			_, err := tx.Exec(`INSERT INTO env (app_id, key, value, secret) VALUES (?, ?, ?, ?)
				ON CONFLICT (app_id, key) DO UPDATE SET value = excluded.value, secret = excluded.secret`,
				appID, v.Key, v.Value, v.Secret)
			if err != nil {
				return err
			}
		}
		return nil
	})
}

// UnsetEnv removes a variable.
func (s *Store) UnsetEnv(appID int64, key string) error {
	return affected(s.db.Exec("DELETE FROM env WHERE app_id = ? AND key = ?", appID, key))
}

// Volumes lists the persistent directories of an app.
func (s *Store) Volumes(appID int64) ([]Volume, error) {
	rows, err := s.db.Query("SELECT path, name FROM volumes WHERE app_id = ? ORDER BY path", appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Volume
	for rows.Next() {
		var v Volume
		if err := rows.Scan(&v.Path, &v.Name); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// AddVolume adds a persistent directory.
func (s *Store) AddVolume(appID int64, v Volume) error {
	_, err := s.db.Exec("INSERT INTO volumes (app_id, path, name) VALUES (?, ?, ?)", appID, v.Path, v.Name)
	return err
}

// RemoveVolume forgets a persistent directory. The data stays in Docker.
func (s *Store) RemoveVolume(appID int64, path string) error {
	return affected(s.db.Exec("DELETE FROM volumes WHERE app_id = ? AND path = ?", appID, path))
}

const depCols = "id, app_id, kind, image, status, trigger, host_port, container_id, error, log, created_at, finished_at"

func scanDeployment(r scanner) (*Deployment, error) {
	var d Deployment
	err := r.Scan(&d.ID, &d.AppID, &d.Kind, &d.Image, &d.Status, &d.Trigger, &d.HostPort, &d.ContainerID, &d.Error, &d.Log, &d.CreatedAt, &d.FinishedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &d, err
}

// CreateDeployment records the start of a deployment.
func (s *Store) CreateDeployment(d *Deployment) error {
	d.Status = StatusDeploying
	d.CreatedAt = time.Now().Unix()
	res, err := s.db.Exec("INSERT INTO deployments (app_id, kind, image, status, trigger, created_at) VALUES (?, ?, ?, ?, ?, ?)",
		d.AppID, d.Kind, d.Image, d.Status, d.Trigger, d.CreatedAt)
	if err != nil {
		return err
	}
	d.ID, err = res.LastInsertId()
	return err
}

// SaveDeployment writes every changeable field of a deployment.
func (s *Store) SaveDeployment(d *Deployment) error {
	_, err := s.db.Exec("UPDATE deployments SET image=?, status=?, host_port=?, container_id=?, error=?, log=?, finished_at=? WHERE id=?",
		d.Image, d.Status, d.HostPort, d.ContainerID, d.Error, d.Log, d.FinishedAt, d.ID)
	return err
}

// Deployment finds one deployment of an app.
func (s *Store) Deployment(appID, id int64) (*Deployment, error) {
	return scanDeployment(s.db.QueryRow("SELECT "+depCols+" FROM deployments WHERE app_id = ? AND id = ?", appID, id))
}

// Deployments lists the newest deployments of an app, or of all apps if appID
// is 0. limit 0 means all.
func (s *Store) Deployments(appID int64, limit int) ([]*Deployment, error) {
	if limit <= 0 {
		limit = -1
	}
	rows, err := s.db.Query("SELECT "+depCols+" FROM deployments WHERE ? IN (0, app_id) ORDER BY id DESC LIMIT ?", appID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Deployment
	for rows.Next() {
		d, err := scanDeployment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// ReservePort gives a deployment a host port that no other deployment has and
// that free accepts. Ports are fixed rather than picked by Docker so that they
// survive a reboot.
func (s *Store) ReservePort(d *Deployment, free func(port int) bool) error {
	return s.tx(func(tx *sql.Tx) error {
		rows, err := tx.Query("SELECT host_port FROM deployments WHERE host_port > 0")
		if err != nil {
			return err
		}
		used := map[int]bool{}
		for rows.Next() {
			var p int
			if err := rows.Scan(&p); err != nil {
				rows.Close()
				return err
			}
			used[p] = true
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for p := minPort; p <= maxPort; p++ {
			if used[p] || !free(p) {
				continue
			}
			if _, err := tx.Exec("UPDATE deployments SET host_port = ? WHERE id = ?", p, d.ID); err != nil {
				return err
			}
			d.HostPort = p
			return nil
		}
		return errors.New("no free port left")
	})
}

// Activate makes d the active deployment of its app (nil = none) and returns
// the id that was active before.
func (s *Store) Activate(appID int64, d *Deployment) (prev int64, err error) {
	err = s.tx(func(tx *sql.Tx) error {
		if err := tx.QueryRow("SELECT active_id FROM apps WHERE id = ?", appID).Scan(&prev); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE deployments SET status = ? WHERE id = ?", StatusRetired, prev); err != nil {
			return err
		}
		var id int64
		if d != nil {
			id = d.ID
			if _, err := tx.Exec("UPDATE deployments SET status = ?, finished_at = ? WHERE id = ?", StatusActive, time.Now().Unix(), id); err != nil {
				return err
			}
		}
		_, err := tx.Exec("UPDATE apps SET active_id = ? WHERE id = ?", id, appID)
		return err
	})
	if err == nil && d != nil {
		d.Status = StatusActive
	}
	return prev, err
}

// Setting reads a server-wide setting, "" when it is not set.
func (s *Store) Setting(key string) (string, error) {
	var v string
	err := s.db.QueryRow("SELECT value FROM settings WHERE key = ?", key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// SetSetting writes a server-wide setting.
func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec("INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value", key, value)
	return err
}

// IsDuplicate reports whether err is a unique constraint failure.
func IsDuplicate(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}

func affected(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n > 0 {
		return err
	}
	return ErrNotFound
}
