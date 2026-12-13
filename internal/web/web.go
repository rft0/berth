// Package web serves the dashboard: the prerendered SvelteKit site and a small
// API that passes calls on to the same handlers the command line uses.
package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"berth/internal/agent"
	"berth/internal/core"
	"berth/internal/proto"
	"berth/internal/store"
)

// dist is the output of `npm run build` in web/.
//
//go:embed all:dist
var dist embed.FS

const cookieName = "__Host-berth"

// What can be called from here, and whether only admins may. Setup and the
// dashboard switch need SSH: they could cut off the connection they run on.
//
// Caddy is for admins because it serves the dashboard too: whoever edits it
// could read their passwords.
const everybody, admins = false, true

var methods = map[string]bool{
	"info": everybody, "list": everybody, "deploy": everybody, "rollback": everybody, "update": everybody,
	"restart": everybody, "stop": everybody, "remove": everybody, "deployments": everybody, "activity": everybody,
	"logs": everybody, "domain.add": everybody, "domain.remove": everybody, "env.list": everybody,
	"env.set": everybody, "env.unset": everybody, "volume.list": everybody, "volume.add": everybody,
	"volume.remove": everybody,

	"caddy.full": admins, "caddy.get": admins, "caddy.set": admins,
	"account.list": admins, "account.add": admins, "account.password": admins, "account.remove": admins,
}

type server struct {
	core    *core.Core
	metrics *core.Metrics
	files   map[string]file
	limiter limiter
	uploads string // directory
}

// Serve runs the dashboard until ctx ends, then lets running calls finish.
func Serve(ctx context.Context, c *core.Core, addr string) error {
	metrics := core.NewMetrics(c)
	s, err := newServer(c, metrics)
	if err != nil {
		return err
	}
	go metrics.Run(ctx)
	// Followed logs never end by themselves, so they get their own signal.
	base, stop := context.WithCancel(context.Background())
	defer stop()
	srv := &http.Server{
		Handler:           s.handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		BaseContext:       func(net.Listener) context.Context { return base },
	}
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	log.Printf("berth dashboard on http://%s", addr)
	go s.sweep(ctx)

	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(l) }()
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	stop()
	end, cancel := context.WithTimeout(context.Background(), 140*time.Second)
	defer cancel()
	return srv.Shutdown(end)
}

func newServer(c *core.Core, m *core.Metrics) (*server, error) {
	files, err := loadFiles()
	return &server{
		core: c, metrics: m, files: files,
		limiter: limiter{failures: map[string]*failure{}},
		uploads: filepath.Join(c.DataDir, "uploads"),
	}, err
}

func (s *server) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/login", s.login)
	mux.HandleFunc("POST /api/logout", s.logout)
	mux.HandleFunc("GET /api/session", s.session)
	mux.HandleFunc("POST /api/password", s.password)
	mux.HandleFunc("GET /api/metrics", s.usage)
	mux.HandleFunc("POST /api/call/{method}", s.call)
	mux.HandleFunc("PUT /api/upload/{id}", s.upload)
	mux.HandleFunc("/api/", http.NotFound)
	mux.HandleFunc("/", s.static)

	// Together with the SameSite cookie this keeps other sites from acting in
	// the name of somebody who is logged in.
	guarded := http.NewCrossOriginProtection().Handler(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Robots-Tag", "noindex")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			// no-transform: compressing would hold back live progress.
			h.Set("Cache-Control", "no-store, no-transform")
			limit := int64(1 << 20)
			if strings.HasPrefix(r.URL.Path, "/api/upload/") {
				limit = proto.UploadPart
			}
			r.Body = http.MaxBytesReader(w, r.Body, limit)
			if v := r.Header.Get(proto.VersionHeader); v != "" && v != strconv.Itoa(proto.Version) {
				client, _ := strconv.Atoi(v)
				fail(w, http.StatusBadRequest, proto.Mismatch(client).Error())
				return
			}
		}
		guarded.ServeHTTP(w, r)
	})
}

func fail(w http.ResponseWriter, status int, text string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": text})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	err := json.NewDecoder(r.Body).Decode(v)
	if err != nil {
		fail(w, http.StatusBadRequest, "The request is not valid.")
	}
	return err == nil
}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name, Password string
		CLI            bool // answer with a token instead of a cookie
	}
	if !decode(w, r, &body) {
		return
	}
	account := s.check(w, r, body.Name, body.Password, "That username or password is not right.")
	switch {
	case account == nil:
	case body.CLI:
		if token := s.newSession(w, account, core.CLISession); token != "" {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(proto.Login{Token: token, Name: account.Name})
		}
	default:
		s.start(w, account)
	}
}

// password changes the password of the person who is logged in. That ends all
// their logins, so this browser gets a new one.
func (s *server) password(w http.ResponseWriter, r *http.Request) {
	account := s.allowed(w, r)
	if account == nil {
		return
	}
	var body struct{ Current, New string }
	if !decode(w, r, &body) {
		return
	}
	if err := core.CheckNewPassword(body.New); err != nil {
		fail(w, http.StatusBadRequest, err.Error())
		return
	}
	if s.check(w, r, account.Name, body.Current, "Your current password is not right.") == nil {
		return
	}
	if err := s.core.SetPassword(account.Name, body.New); err != nil {
		log.Printf("password: %v", err)
		fail(w, http.StatusInternalServerError, "The server could not change the password. See journalctl -u berth.")
		return
	}
	s.start(w, account)
}

// check returns the account for a name and a password. If they do not match, it
// answers the request itself and returns nil.
func (s *server) check(w http.ResponseWriter, r *http.Request, name, password, wrong string) (account *store.Account) {
	// An invalid name becomes "", which no account has.
	name, _ = core.CleanAccount(name)
	// Only Caddy can reach this port, and it puts the real address here.
	ip := r.Header.Get("X-Forwarded-For")
	ip = strings.TrimSpace(ip[strings.LastIndex(ip, ",")+1:])
	ok, wait, err := s.limiter.try(ip, name, func() (ok bool, err error) {
		account, err = s.core.CheckLogin(name, password)
		return account != nil, err
	})
	switch {
	case err != nil:
		log.Printf("login: %v", err)
		fail(w, http.StatusInternalServerError, "The server could not check the password. See journalctl -u berth.")
		return nil
	case wait > 0:
		fail(w, http.StatusTooManyRequests, fmt.Sprintf("Too many wrong passwords. Try again in %d minutes.", int(wait.Minutes())+1))
		return nil
	case !ok:
		log.Printf("login: wrong password for %q from %s", name, ip)
		// 401 is only for requests that need a login.
		fail(w, http.StatusForbidden, wrong)
		return nil
	}
	return account
}

// start logs this browser in.
func (s *server) start(w http.ResponseWriter, account *store.Account) {
	if token := s.newSession(w, account, core.BrowserSession); token != "" {
		setCookie(w, token, int(core.BrowserSession.Seconds()))
		w.WriteHeader(http.StatusNoContent)
	}
}

// newSession returns the token of a new login. If that fails, it answers the
// request itself and returns "".
func (s *server) newSession(w http.ResponseWriter, account *store.Account, lifetime time.Duration) string {
	token, err := s.core.NewSession(account, lifetime)
	if err != nil {
		log.Printf("login: %v", err)
		fail(w, http.StatusInternalServerError, "The server could not log you in. See journalctl -u berth.")
		return ""
	}
	return token
}

func setCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: value, Path: "/", MaxAge: maxAge,
		Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
}

// token is the cookie of a browser or the token of a command line.
func token(r *http.Request) string {
	if t, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
		return t
	}
	if c, err := r.Cookie(cookieName); err == nil {
		return c.Value
	}
	return ""
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	if err := s.core.EndSession(token(r)); err != nil {
		log.Printf("logout: %v", err)
		fail(w, http.StatusInternalServerError, "The server could not log you out.")
		return
	}
	setCookie(w, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

// allowed returns who is logged in. If nobody is, it answers the request itself
// and returns nil.
func (s *server) allowed(w http.ResponseWriter, r *http.Request) *store.Account {
	account, err := s.core.Session(token(r))
	if err != nil {
		log.Printf("session: %v", err)
		fail(w, http.StatusInternalServerError, "The server could not check your login.")
		return nil
	}
	if account == nil {
		fail(w, http.StatusUnauthorized, "You are not logged in.")
	}
	return account
}

func (s *server) session(w http.ResponseWriter, r *http.Request) {
	if account := s.allowed(w, r); account != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(account)
	}
}

// usage answers with the CPU and memory use of the last ?minutes= of the server,
// or of one ?app=.
func (s *server) usage(w http.ResponseWriter, r *http.Request) {
	if s.allowed(w, r) == nil {
		return
	}
	minutes, err := strconv.Atoi(r.FormValue("minutes"))
	if err != nil {
		fail(w, http.StatusBadRequest, "The request is not valid.")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(s.metrics.View(r.FormValue("app"), minutes))
}

// call answers with the same JSON lines that the command line gets over SSH:
// progress as it happens, then a result or an error.
func (s *server) call(w http.ResponseWriter, r *http.Request) {
	account := s.allowed(w, r)
	if account == nil {
		return
	}
	method := r.PathValue("method")
	adminsOnly, known := methods[method]
	if !known {
		fail(w, http.StatusNotFound, "This does not work through the dashboard. Connect over SSH, or run it on the server itself.")
		return
	}
	if adminsOnly && !account.Admin {
		fail(w, http.StatusForbidden, "Only an admin can do this.")
		return
	}
	params, err := io.ReadAll(r.Body)
	if err != nil {
		fail(w, http.StatusRequestEntityTooLarge, "The request is too large.")
		return
	}

	ctx := r.Context()
	if method != "logs" {
		// Closing the tab must not cut a deployment in half.
		ctx = context.WithoutCancel(ctx)
	}
	var payload io.Reader = untilDone{ctx}
	if method == "deploy" {
		var p core.DeployRequest
		err := json.Unmarshal(params, &p)
		switch id := r.FormValue("upload"); {
		case err == nil && p.Source == core.SourceRegistry:
		case err == nil && id != "" && (p.Source == core.SourceUpload || p.Source == core.SourceStatic):
			path := s.uploadPath(account, id)
			f, err := os.Open(path)
			if err != nil {
				fail(w, http.StatusConflict, "The server does not have this upload. Try again.")
				return
			}
			defer os.Remove(path)
			defer f.Close()
			payload = f
		default:
			fail(w, http.StatusBadRequest, "The dashboard deploys images from a registry. Use berth deploy for a folder.")
			return
		}
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	out := &flusher{w: w, c: http.NewResponseController(w)}
	defer heartbeat(out, 15*time.Second)()
	agent.Run(ctx, s.core, method, params, payload, out)
}

// untilDone is an empty payload that ends when the browser goes away.
type untilDone struct{ ctx context.Context }

func (u untilDone) Read([]byte) (int, error) {
	<-u.ctx.Done()
	return 0, io.EOF
}

// flusher sends every line at once.
type flusher struct {
	mu sync.Mutex
	w  io.Writer
	c  *http.ResponseController
}

func (f *flusher) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n, err := f.w.Write(p)
	if err == nil {
		err = f.c.Flush()
	}
	return n, err
}

// file is one file of the site, with a fingerprint for the browser cache.
type file struct {
	data []byte
	etag string
}

func loadFiles() (map[string]file, error) {
	files := map[string]file{}
	err := fs.WalkDir(dist, "dist", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := dist.ReadFile(p)
		files[strings.TrimPrefix(p, "dist")] = file{data, fmt.Sprintf(`"%x"`, sha256.Sum256(data))}
		return err
	})
	if err == nil && files["/200.html"].data == nil {
		err = errors.New("this berth was built without the dashboard: run build.ps1")
	}
	return files, err
}

// loginPage is the only page for somebody who is not logged in.
const loginPage = "/auth/login.html"

// static serves the site. Pages with a variable path, such as /apps/blog, are
// not prerendered: they get 200.html, which loads them in the browser.
func (s *server) static(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name := path.Clean(r.URL.Path)
	f, ok := s.files[name]
	if !ok {
		for _, try := range []string{name + ".html", path.Join(name, "index.html")} {
			if f, ok = s.files[try]; ok {
				name = try
				break
			}
		}
	}
	if !ok {
		if path.Ext(name) != "" && !strings.HasPrefix(name, "/apps/") {
			http.NotFound(w, r)
			return
		}
		name = "/200.html"
		f = s.files[name]
	}
	if path.Ext(name) == ".html" && name != loginPage {
		// Without this, the dashboard would show up for a moment before the
		// browser finds out that it has to log in.
		account, err := s.core.Session(token(r))
		if err != nil {
			log.Printf("session: %v", err)
			http.Error(w, "The server could not check your login. See journalctl -u berth.", http.StatusInternalServerError)
			return
		}
		if account == nil {
			to := strings.TrimSuffix(loginPage, ".html")
			if next := r.URL.RequestURI(); next != "/" {
				to += "?next=" + url.QueryEscape(next)
			}
			w.Header().Set("Cache-Control", "no-store")
			http.Redirect(w, r, to, http.StatusSeeOther)
			return
		}
	}
	switch {
	case strings.HasPrefix(name, "/_app/immutable/"):
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	case path.Ext(name) == ".html":
		// The back button would show a stored page even after logging out.
		w.Header().Set("Cache-Control", "no-store")
	default:
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("ETag", f.etag)
	}
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(f.data))
}

const (
	maxFailures = 5
	lockout     = 15 * time.Minute
)

// failure counts the wrong passwords from one address, by account.
type failure struct {
	names map[string]int
	last  time.Time
}

func (f *failure) count() (n int) {
	for _, c := range f.names {
		n += c
	}
	return n
}

// limiter slows down guessing. It checks one password at a time, so a flood of
// logins cannot take more than one CPU either.
type limiter struct {
	mu       sync.Mutex
	failures map[string]*failure
}

func (l *limiter) try(ip, name string, check func() (bool, error)) (ok bool, wait time.Duration, err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	for k, f := range l.failures {
		if now.Sub(f.last) > lockout {
			delete(l.failures, k)
		}
	}
	f := l.failures[ip]
	if f == nil {
		f = &failure{names: map[string]int{}}
	}
	if f.count() >= maxFailures {
		return false, lockout - now.Sub(f.last), nil
	}
	if ok, err = check(); err != nil {
		return false, 0, err
	}
	if ok {
		// Failures for other names stay, or somebody with an account could log
		// in now and then to go on guessing the password of another one.
		delete(f.names, name)
		return true, 0, nil
	}
	f.names[name]++
	f.last = now
	l.failures[ip] = f
	return false, 0, nil
}
