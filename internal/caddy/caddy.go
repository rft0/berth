// Package caddy turns berth's state into a Caddyfile and loads it into Caddy.
package caddy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

// marker is the first line of every Caddyfile berth writes.
const marker = "# Managed by berth."

// Site is one app as Caddy sees it.
type Site struct {
	App     string
	Domains []string
	Port    int    // proxy to this port on loopback
	Root    string // or serve these files
	SPA     bool
	Stopped bool
	Custom  string // extra directives
}

// Config is everything that goes into the Caddyfile.
type Config struct {
	Global string // lines for the global options block
	Extra  string // free-form Caddyfile added at the end
	Sites  []Site
}

// Render writes the Caddyfile.
func Render(c Config) string {
	var b strings.Builder
	b.WriteString(marker + " Do not edit: use `berth caddy edit`.\n")
	if strings.TrimSpace(c.Global) != "" {
		fmt.Fprintf(&b, "\n{\n%s}\n", indent(c.Global))
	}
	for _, s := range c.Sites {
		if len(s.Domains) == 0 {
			continue
		}
		fmt.Fprintf(&b, "\n# %s\n%s {\n", s.App, strings.Join(s.Domains, ", "))
		if strings.TrimSpace(s.Custom) != "" {
			b.WriteString(indent(s.Custom))
		}
		switch {
		case s.Stopped:
			b.WriteString("\trespond \"This app is stopped.\" 503\n")
		case s.Root != "":
			b.WriteString("\tencode zstd gzip\n")
			fmt.Fprintf(&b, "\troot * %s\n", s.Root)
			if s.SPA {
				b.WriteString("\ttry_files {path} {path}/ /index.html\n")
			}
			b.WriteString("\tfile_server\n")
		default:
			b.WriteString("\tencode zstd gzip\n")
			fmt.Fprintf(&b, "\treverse_proxy 127.0.0.1:%d\n", s.Port)
		}
		b.WriteString("}\n")
	}
	if strings.TrimSpace(c.Extra) != "" {
		fmt.Fprintf(&b, "\n# Custom sites\n%s\n", strings.TrimSpace(c.Extra))
	}
	return b.String()
}

func indent(s string) string {
	var b strings.Builder
	for _, line := range strings.Split(strings.Trim(s, "\r\n"), "\n") {
		line = strings.TrimRight(line, "\r")
		if line != "" {
			b.WriteString("\t" + line)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// ErrForeign means that the Caddyfile was written by someone else.
var ErrForeign = errors.New("the Caddyfile on the server is not managed by berth; run `berth setup` to import it")

// Foreign returns the content of the Caddyfile if a person wrote it, and "" if
// it is missing, berth's own, or the sample that the package installs.
func Foreign(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	s := string(raw)
	if strings.HasPrefix(s, marker) || strings.Contains(s, "The Caddyfile is an easy way to configure your Caddy web server") {
		return "", nil
	}
	return strings.TrimSpace(s), nil
}

// Apply loads the config into the running Caddy and then saves it at path.
// Caddy keeps its old config when it rejects the new one, so after an error
// neither the server nor the file has changed.
func Apply(ctx context.Context, path, content string) error {
	if old, err := os.ReadFile(path); err == nil && string(old) == content {
		return nil
	}
	next := path + ".new"
	if err := os.WriteFile(next, []byte(content), 0o644); err != nil {
		return err
	}
	defer os.Remove(next)
	if err := reload(ctx, next); err != nil {
		return err
	}
	return os.Rename(next, path)
}

func reload(ctx context.Context, path string) error {
	out, err := exec.CommandContext(ctx, "caddy", "reload", "--config", path, "--adapter", "caddyfile").CombinedOutput()
	if err == nil {
		return nil
	}
	if msg := errorLine(out, path); msg != "" {
		return fmt.Errorf("caddy rejected the config: %s", msg)
	}
	return fmt.Errorf("caddy reload: %w", err)
}

// errorLine finds the one useful message in what `caddy reload` printed, and
// turns the path of the temporary file into a line number.
func errorLine(out []byte, path string) string {
	msg := string(bytes.TrimSpace(out))
	for line := range strings.Lines(msg) {
		line = strings.TrimSpace(line)
		var entry struct{ Level, Msg string }
		if json.Unmarshal([]byte(line), &entry) == nil && entry.Level == "error" {
			msg = entry.Msg
		} else if rest, ok := strings.CutPrefix(line, "Error: "); ok {
			msg = rest
		}
	}
	msg = strings.TrimPrefix(msg, "adapting config using caddyfile: ")
	msg = regexp.MustCompile(regexp.QuoteMeta(path)+`:(\d+)`).ReplaceAllString(msg, "line $1 of the complete file")
	return strings.TrimSuffix(msg, " import chain: ['']")
}
