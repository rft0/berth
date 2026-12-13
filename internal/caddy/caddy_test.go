package caddy

import (
	"strings"
	"testing"
)

func TestRender(t *testing.T) {
	got := Render(Config{
		Global: "email me@example.com",
		Extra:  "other.com {\n\trespond hi\n}",
		Sites: []Site{
			{App: "blog", Domains: []string{"a.com", "www.a.com"}, Port: 20000, Custom: "header X-A b"},
			{App: "docs", Domains: []string{"d.com"}, Root: "/srv/docs", SPA: true},
			{App: "off", Domains: []string{"o.com"}, Port: 20001, Stopped: true},
			{App: "hidden", Port: 20002},
		},
	})
	for _, want := range []string{
		"\n{\n\temail me@example.com\n}\n",
		"a.com, www.a.com {\n\theader X-A b\n\tencode zstd gzip\n\treverse_proxy 127.0.0.1:20000\n}",
		"\troot * /srv/docs\n\ttry_files {path} {path}/ /index.html\n\tfile_server\n",
		"o.com {\n\trespond \"This app is stopped.\" 503\n}",
		"# Custom sites\nother.com {",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "hidden") || strings.Contains(got, "20001") {
		t.Errorf("an app without domains or a stopped app is reachable:\n%s", got)
	}
}

func TestErrorLine(t *testing.T) {
	out := `{"level":"info","ts":1,"msg":"using config from file","file":"/x.new"}
{"level":"error","ts":1,"msg":"adapting config using caddyfile: /x.new:16: unrecognized directive: foo"}`
	if got := errorLine([]byte(out), "/x.new"); got != "line 16 of the complete file: unrecognized directive: foo" {
		t.Error(got)
	}
	if got := errorLine([]byte("Error: sending configuration: refused\n"), "/x.new"); got != "sending configuration: refused" {
		t.Error(got)
	}
}
