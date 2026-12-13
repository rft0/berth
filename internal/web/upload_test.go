package web

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"berth/internal/core"
	"berth/internal/proto"
	"berth/internal/remote"
)

func connect(t *testing.T, h http.Handler, name string) *remote.Dashboard {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	d := &remote.Dashboard{URL: srv.URL}
	if err := d.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got, err := d.Login(t.Context(), name, password); err != nil || got != name {
		t.Fatalf("login: %q, %v", got, err)
	}
	return d
}

func files(t *testing.T, c *core.Core) (out []string) {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(c.DataDir, "uploads", "*"))
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestCommandLine(t *testing.T) {
	h, _ := open(t)
	d := connect(t, h, "bob")
	ctx := t.Context()

	if _, err := (&remote.Dashboard{URL: d.URL}).Login(ctx, "bob", "wrong"); err == nil || !strings.Contains(err.Error(), "username or password") {
		t.Errorf("wrong password: %v", err)
	}
	var events []map[string]any
	if err := d.Call(ctx, "activity", proto.Deployments{Limit: 5}, nil, remote.Handler{}, &events); err != nil {
		t.Errorf("call: %v", err)
	}
	for method, want := range map[string]string{
		"account.list":     "Only an admin",
		"setup":            "SSH",
		"dashboard.enable": "SSH",
		"env.list":         "no app named",
	} {
		if err := d.Call(ctx, method, struct{}{}, nil, remote.Handler{}, nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", method, err)
		}
	}
	if err := d.Logout(ctx); err != nil {
		t.Fatal(err)
	}
	if err := d.Call(ctx, "list", nil, nil, remote.Handler{}, nil); err == nil || !strings.Contains(err.Error(), "berth login") {
		t.Errorf("after logging out: %v", err)
	}

	res := do(h, "GET", "/api/session", "", func(r *http.Request) { r.Header.Set(proto.VersionHeader, "999") })
	if body := text(res); res.StatusCode != 400 || !strings.Contains(body, "do not match") {
		t.Errorf("other protocol: %s %s", res.Status, body)
	}
}

func TestUpload(t *testing.T) {
	h, c := open(t)
	bob, root := login(t, h, "bob", password), login(t, h, "root", password)
	id := rand.Text()
	put := func(id, offset, body string, with func(*http.Request)) int {
		return do(h, "PUT", "/api/upload/"+id+"?offset="+offset, body, with).StatusCode
	}
	for name, got := range map[string][2]int{
		"no login":        {put(id, "0", "x", nil), 401},
		"bad id":          {put("..%2f..%2fberth.db", "0", "x", bob), 400},
		"short id":        {put("ABC", "0", "x", bob), 400},
		"no offset":       {put(id, "", "x", bob), 400},
		"negative offset": {put(id, "-1", "x", bob), 400},
		"no start":        {put(id, "5", "x", bob), 409},
		"too large":       {put(rand.Text(), "0", strings.Repeat("x", proto.UploadPart+1), bob), 413},
		"whole part":      {put(rand.Text(), "0", strings.Repeat("x", proto.UploadPart), bob), 204},
	} {
		if got[0] != got[1] {
			t.Errorf("%s: got %d, want %d", name, got[0], got[1])
		}
	}
	for _, f := range files(t, c) {
		os.Remove(f)
	}

	// A part that comes twice changes nothing, and nobody reaches the upload of
	// somebody else.
	for _, p := range []struct {
		offset, body string
		with         func(*http.Request)
		want         int
	}{{"0", "hello ", bob, 204}, {"6", "world", bob, 204}, {"0", "hello ", bob, 204}, {"6", "world", bob, 204}, {"12", "!", bob, 409}, {"11", "!", root, 409}} {
		if got := put(id, p.offset, p.body, p.with); got != p.want {
			t.Errorf("%q at %s: %d", p.body, p.offset, got)
		}
	}
	found := files(t, c)
	if len(found) != 1 {
		t.Fatalf("files: %v", found)
	}
	if b, err := os.ReadFile(found[0]); err != nil || string(b) != "hello world" {
		t.Errorf("got %q, %v", b, err)
	}

	deploy := func(source, id string, with func(*http.Request)) int {
		return do(h, "POST", "/api/call/deploy?upload="+id, `{"app":"A B","source":"`+source+`"}`, with).StatusCode
	}
	if got := deploy("static", id, root); got != 409 {
		t.Errorf("the upload of somebody else: %d", got)
	}
	if got := deploy("static", "../berth.db", bob); got != 409 {
		t.Errorf("bad upload id: %d", got)
	}
	if got := deploy("local", id, bob); got != 400 {
		t.Errorf("local source: %d", got)
	}
	if got := deploy("static", "", bob); got != 400 {
		t.Errorf("no upload: %d", got)
	}
	// This one gets as far as the name of the app, and the file goes either way.
	if got := deploy("static", id, bob); got != 200 || len(files(t, c)) != 0 {
		t.Errorf("deploy: %d, left over: %v", got, files(t, c))
	}
}

// Every second request fails, as on a bad connection. The server has to end up
// with exactly what was sent.
func TestUploadRetries(t *testing.T) {
	h, c := open(t)
	old := remote.RetryAfter
	remote.RetryAfter = []time.Duration{0, 0, 0}
	defer func() { remote.RetryAfter = old }()

	n := 0
	var stored []byte
	d := connect(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/upload/") {
			if n++; n%4 == 1 {
				w.WriteHeader(http.StatusBadGateway)
				return
			} else if n%4 == 3 {
				// It arrives, but the answer gets lost.
				h.ServeHTTP(httptest.NewRecorder(), r)
				panic(http.ErrAbortHandler)
			}
		}
		if strings.HasSuffix(r.URL.Path, "/deploy") {
			for _, f := range files(t, c) {
				stored, _ = os.ReadFile(f)
			}
		}
		h.ServeHTTP(w, r)
	}), "bob")

	data := make([]byte, 2*proto.UploadPart+12345)
	rand.Read(data)
	err := d.Call(t.Context(), "deploy", core.DeployRequest{App: "A B", Source: core.SourceStatic}, func(w io.Writer) error {
		_, err := io.Copy(w, struct{ io.Reader }{bytes.NewReader(data)})
		return err
	}, remote.Handler{}, nil)
	var failed *remote.Error
	if !errors.As(err, &failed) {
		t.Errorf("deploy: %v", err)
	}
	if !bytes.Equal(stored, data) {
		t.Errorf("the server got %d bytes, want %d", len(stored), len(data))
	}
}

func TestSweep(t *testing.T) {
	dir := t.TempDir()
	for name, age := range map[string]time.Duration{"old": 2 * uploadLifetime, "new": 0} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(-age)
		os.Chtimes(path, at, at)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	(&server{uploads: dir}).sweep(ctx)
	if left, _ := os.ReadDir(dir); len(left) != 1 || left[0].Name() != "new" {
		t.Errorf("left: %v", left)
	}
}

func TestHeartbeat(t *testing.T) {
	var out struct {
		sync.Mutex
		bytes.Buffer
	}
	beat := make(chan struct{})
	stop := heartbeat(writerFunc(func(p []byte) (int, error) {
		out.Lock()
		defer out.Unlock()
		if out.Len() == 0 {
			defer close(beat)
		}
		return out.Write(p)
	}), time.Millisecond)
	<-beat
	stop()
	if !strings.HasPrefix(out.String(), "{}\n") {
		t.Errorf("got %q", out.String())
	}
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }
