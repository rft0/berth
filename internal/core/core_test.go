package core

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
)

func TestCheckName(t *testing.T) {
	for name, ok := range map[string]bool{"blog": true, "a": true, "my-app2": true, "": false, "Blog": false, "2x": false, "a-": false, "../x": false, "a b": false} {
		if (CheckName(name) == nil) != ok {
			t.Errorf("CheckName(%q) ok = %v, want %v", name, !ok, ok)
		}
	}
}

func TestCleanHost(t *testing.T) {
	if h, err := cleanHost(" Blog.Example.COM. "); err != nil || h != "blog.example.com" {
		t.Errorf("got %q, %v", h, err)
	}
	for _, bad := range []string{"localhost", "https://a.com", "a.com:80", "a.com {", "*.a.com", "a..com", "a.com\nb.com"} {
		if _, err := cleanHost(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func archive(t *testing.T, headers ...tar.Header) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for _, h := range headers {
		h.Mode, h.Size = 0o600, 0
		if h.Typeflag == tar.TypeReg {
			h.Size = 2
		}
		if err := tw.WriteHeader(&h); err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeReg {
			tw.Write([]byte("hi"))
		}
	}
	tw.Close()
	zw.Close()
	return buf.Bytes()
}

func TestExtract(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sites", "app", "1")
	ok := archive(t, tar.Header{Name: "index.html", Typeflag: tar.TypeReg}, tar.Header{Name: "a/b/c.txt", Typeflag: tar.TypeReg})
	if n, err := extract(dir, bytes.NewReader(ok)); err != nil || n != 2 {
		t.Fatalf("got %d, %v", n, err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "a", "b", "c.txt")); err != nil || string(b) != "hi" {
		t.Errorf("got %q, %v", b, err)
	}

	for name, h := range map[string]tar.Header{
		"parent":  {Name: "../../evil", Typeflag: tar.TypeReg},
		"symlink": {Name: "link", Linkname: "/etc", Typeflag: tar.TypeSymlink},
	} {
		if _, err := extract(filepath.Join(t.TempDir(), "s", "a", "1"), bytes.NewReader(archive(t, h))); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := extract(filepath.Join(t.TempDir(), "s", "a", "1"), bytes.NewReader(ok[:len(ok)-4])); err == nil {
		t.Error("a cut-off upload was accepted")
	}
}
