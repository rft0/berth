package remote

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCleanURL(t *testing.T) {
	for in, want := range map[string]string{
		"Berth.example.com":             "https://berth.example.com",
		"https://berth.example.com/":    "https://berth.example.com",
		"https://b.example.com/a?b=c#d": "https://b.example.com",
		"b.example.com:8443":            "https://b.example.com:8443",
		"http://localhost:7420/":        "http://localhost:7420",
		"http://127.0.0.1:7420":         "http://127.0.0.1:7420",
	} {
		if got, err := CleanURL(in); err != nil || got != want {
			t.Errorf("CleanURL(%q) = %q, %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "http://berth.example.com", "root@203.0.113.10", "ssh://x", "https://", "http://localhost.evil.com"} {
		if got, err := CleanURL(bad); err == nil {
			t.Errorf("%q was accepted as %q", bad, got)
		}
	}
}

// Another website must never get a password or a token.
func TestCheck(t *testing.T) {
	asked := false
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { asked = true }))
	defer other.Close()
	for name, h := range map[string]http.HandlerFunc{
		"a website":  func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("<html>")) },
		"an error":   func(w http.ResponseWriter, r *http.Request) { http.Error(w, "<html>", 525) },
		"a login":    func(w http.ResponseWriter, r *http.Request) { http.Error(w, "no", 401) },
		"a redirect": func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, other.URL, 307) },
	} {
		srv := httptest.NewServer(h)
		if err := (&Dashboard{URL: srv.URL}).Check(t.Context()); err == nil || !strings.Contains(err.Error(), "berth dashboard") {
			t.Errorf("%s: %v", name, err)
		}
		srv.Close()
	}
	if asked {
		t.Error("the redirect was followed")
	}
}
