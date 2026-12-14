package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"berth/internal/core"
)

const password = "correct horse battery"

func open(t *testing.T) (http.Handler, *core.Core) {
	t.Helper()
	t.Setenv("BERTH_DATA", t.TempDir())
	c, err := core.Open()
	if err != nil {
		t.Skip(err) // needs root on Linux
	}
	t.Cleanup(func() { c.Close() })
	for name, admin := range map[string]bool{"root": true, "bob": false} {
		if err := c.AddAccount(name, password, admin); err != nil {
			t.Fatal(err)
		}
	}
	s, err := newServer(c, core.NewMetrics(c))
	if err != nil {
		t.Skip(err) // the site has not been built
	}
	return s.handler(), c
}

func do(h http.Handler, method, path, body string, change func(*http.Request)) *http.Response {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("X-Forwarded-For", "203.0.113.5")
	if change != nil {
		change(r)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Result()
}

func loginBody(name, password string) string {
	return `{"name":"` + name + `","password":"` + password + `"}`
}

// login returns a change for do that makes the request in the name of an account.
func login(t *testing.T, h http.Handler, name, password string) func(*http.Request) {
	t.Helper()
	res := do(h, "POST", "/api/login", loginBody(name, password), nil)
	if res.StatusCode != 204 || len(res.Cookies()) != 1 {
		t.Fatalf("login as %s: %s", name, res.Status)
	}
	return func(r *http.Request) { r.AddCookie(res.Cookies()[0]) }
}

func text(res *http.Response) string {
	body, _ := io.ReadAll(res.Body)
	return string(body)
}

func TestLogin(t *testing.T) {
	h, _ := open(t)
	if res := do(h, "POST", "/api/call/env.list", `{"app":"x"}`, nil); res.StatusCode != 401 {
		t.Errorf("without a login: %s", res.Status)
	}
	res := do(h, "POST", "/api/login", loginBody(" Root ", password), nil)
	if res.StatusCode != 204 || len(res.Cookies()) != 1 {
		t.Fatalf("login: %s", res.Status)
	}
	cookie := res.Cookies()[0]
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode {
		t.Errorf("weak cookie: %v", cookie)
	}
	with := func(r *http.Request) { r.AddCookie(cookie) }

	res = do(h, "POST", "/api/call/env.list", `{"app":"x"}`, with)
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 || !strings.Contains(string(body), `no app named`) {
		t.Errorf("with a login: %s %s", res.Status, body)
	}
	if res := do(h, "GET", "/api/metrics?minutes=60", "", nil); res.StatusCode != 401 {
		t.Errorf("metrics without a login: %s", res.Status)
	}
	res = do(h, "GET", "/api/metrics?minutes=60&app=x", "", with)
	if body, _ := io.ReadAll(res.Body); res.StatusCode != 200 || !strings.Contains(string(body), `"step":30`) {
		t.Errorf("metrics: %s %s", res.Status, body)
	}
	res = do(h, "POST", "/api/call/activity", `{"limit":5}`, with)
	if body, _ := io.ReadAll(res.Body); !strings.Contains(string(body), `"value":[]`) {
		t.Errorf("activity: %s", body)
	}
	for _, method := range []string{"setup", "dashboard.enable", "nonsense"} {
		if res := do(h, "POST", "/api/call/"+method, `{}`, with); res.StatusCode != 404 {
			t.Errorf("%s: %s", method, res.Status)
		}
	}
	if res := do(h, "POST", "/api/call/deploy", `{"app":"x","source":"local","ref":"berth/x:1"}`, with); res.StatusCode != 400 {
		t.Errorf("local deploy: %s", res.Status)
	}
	if res := do(h, "POST", "/api/call/stop", `{"app":"x"}`, func(r *http.Request) {
		with(r)
		r.Header.Set("Sec-Fetch-Site", "cross-site")
	}); res.StatusCode != 403 {
		t.Errorf("request from another site: %s", res.Status)
	}
}

func TestRoles(t *testing.T) {
	h, _ := open(t)
	admin, member := login(t, h, "root", password), login(t, h, "bob", password)

	if body := text(do(h, "GET", "/api/session", "", member)); !strings.Contains(body, `"name":"bob","admin":false`) || strings.Contains(body, "$") {
		t.Errorf("session: %s", body)
	}
	for method, adminsOnly := range methods {
		if !adminsOnly {
			continue
		}
		if res := do(h, "POST", "/api/call/"+method, `{"name":"bob","password":"`+password+`","admin":true}`, member); res.StatusCode != 403 {
			t.Errorf("%s as a member: %s", method, res.Status)
		}
	}
	for _, method := range []string{"caddy.full", "caddy.get", "caddy.set", "account.list", "account.add", "account.password", "account.remove"} {
		if !methods[method] {
			t.Errorf("%s is not only for admins", method)
		}
	}

	list := text(do(h, "POST", "/api/call/account.list", `{}`, admin))
	if !strings.Contains(list, `"name":"bob"`) || !strings.Contains(list, `"name":"root"`) || strings.Contains(list, "600000") {
		t.Errorf("accounts: %s", list)
	}
	for params, want := range map[string]string{
		`{"name":"Eve","password":"` + password + `"}`: `"result"`,
		`{"name":"bob","password":"` + password + `"}`: "already",
		`{"name":"x","password":"short"}`:              "at least 12",
		`{"name":"a b","password":"` + password + `"}`: "invalid username",
	} {
		if body := text(do(h, "POST", "/api/call/account.add", params, admin)); !strings.Contains(body, want) {
			t.Errorf("add %s: %s", params, body)
		}
	}
	login(t, h, "eve", password)

	// Removing somebody logs them out, and one admin always stays.
	if body := text(do(h, "POST", "/api/call/account.remove", `{"name":"bob"}`, admin)); !strings.Contains(body, `"result"`) {
		t.Errorf("remove: %s", body)
	}
	if res := do(h, "GET", "/api/session", "", member); res.StatusCode != 401 {
		t.Errorf("removed account: %s", res.Status)
	}
	if body := text(do(h, "POST", "/api/call/account.remove", `{"name":"root"}`, admin)); !strings.Contains(body, "only admin") {
		t.Errorf("remove the last admin: %s", body)
	}
	if body := text(do(h, "POST", "/api/call/account.remove", `{"name":"bob"}`, admin)); !strings.Contains(body, "no account named") {
		t.Errorf("remove twice: %s", body)
	}
}

func TestPassword(t *testing.T) {
	h, _ := open(t)
	here, elsewhere, other := login(t, h, "bob", password), login(t, h, "bob", password), login(t, h, "root", password)
	const next = "another long password"
	change := func(current, next string, with func(*http.Request)) *http.Response {
		return do(h, "POST", "/api/password", `{"current":"`+current+`","new":"`+next+`"}`, with)
	}
	if res := change(password, next, nil); res.StatusCode != 401 {
		t.Errorf("without a login: %s", res.Status)
	}
	if res := change("wrong", next, here); res.StatusCode != 403 {
		t.Errorf("wrong current password: %s", res.Status)
	}
	if res := change(password, "short", here); res.StatusCode != 400 {
		t.Errorf("short password: %s", res.Status)
	}
	res := change(password, next, here)
	if res.StatusCode != 204 || len(res.Cookies()) != 1 {
		t.Fatalf("change: %s", res.Status)
	}
	fresh := func(r *http.Request) { r.AddCookie(res.Cookies()[0]) }
	for name, c := range map[string]struct {
		with func(*http.Request)
		want int
	}{"this browser": {fresh, 200}, "its old cookie": {here, 401}, "other browsers": {elsewhere, 401}, "other people": {other, 200}} {
		if res := do(h, "GET", "/api/session", "", c.with); res.StatusCode != c.want {
			t.Errorf("%s after the change: %s", name, res.Status)
		}
	}
	if res := do(h, "POST", "/api/login", loginBody("bob", password), nil); res.StatusCode != 403 {
		t.Errorf("old password: %s", res.Status)
	}
	login(t, h, "bob", next)
}

func TestLockout(t *testing.T) {
	h, _ := open(t)
	for _, name := range []string{"root", "root", "nobody", "a b", "root"} {
		// Logging in as somebody else in between does not help.
		login(t, h, "bob", password)
		if res := do(h, "POST", "/api/login", loginBody(name, "wrong"), nil); res.StatusCode != 403 || !strings.Contains(text(res), "username or password") {
			t.Fatalf("wrong password for %s: %s", name, res.Status)
		}
	}
	right := loginBody("root", password)
	if res := do(h, "POST", "/api/login", right, nil); res.StatusCode != 429 {
		t.Errorf("after too many failures: %s", res.Status)
	}
	// Somebody else, and a made-up address in front of the real one.
	if res := do(h, "POST", "/api/login", right, func(r *http.Request) { r.Header.Set("X-Forwarded-For", "203.0.113.9") }); res.StatusCode != 204 {
		t.Errorf("another address: %s", res.Status)
	}
	if res := do(h, "POST", "/api/login", right, func(r *http.Request) { r.Header.Set("X-Forwarded-For", "1.1.1.1, 203.0.113.5") }); res.StatusCode != 429 {
		t.Errorf("made-up address: %s", res.Status)
	}
}

// Somebody who mistypes their own password starts again from zero.
func TestForgiven(t *testing.T) {
	h, _ := open(t)
	for range 3 {
		for range maxFailures - 1 {
			do(h, "POST", "/api/login", loginBody("bob", "wrong"), nil)
		}
		login(t, h, "bob", password)
	}
}

func TestStatic(t *testing.T) {
	h, _ := open(t)
	for path, want := range map[string]int{"/auth/login": 200, "/favicon.svg": 200, "/robots.txt": 200, "/nope.js": 404, "/api/nope": 404, "/../web.go": 307} {
		if res := do(h, "GET", path, "", nil); res.StatusCode != want {
			t.Errorf("%s: %s", path, res.Status)
		}
	}

	with := login(t, h, "bob", password)
	for path, login := range map[string]string{
		"/":                   "/auth/login",
		"/apps":               "/auth/login?next=%2Fapps",
		"/200.html":           "/auth/login?next=%2F200.html",
		"/apps/blog?tab=logs": "/auth/login?next=%2Fapps%2Fblog%3Ftab%3Dlogs",
	} {
		res := do(h, "GET", path, "", nil)
		if body, _ := io.ReadAll(res.Body); res.StatusCode != 303 || res.Header.Get("Location") != login || strings.Contains(string(body), "<aside") {
			t.Errorf("%s without a login: %s %s", path, res.Status, res.Header.Get("Location"))
		}
		if res := do(h, "GET", path, "", with); res.StatusCode != 200 || res.Header.Get("Cache-Control") != "no-store" {
			t.Errorf("%s with a login: %s %s", path, res.Status, res.Header.Get("Cache-Control"))
		}
	}
}
