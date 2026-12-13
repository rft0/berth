package cli

import "testing"

func TestParseMemory(t *testing.T) {
	for in, want := range map[string]int{"128m": 128, "256": 256, "1g": 1024, "2GB": 2048, "64MB": 64} {
		if got, err := parseMemory(in); err != nil || got != want {
			t.Errorf("parseMemory(%q) = %d, %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "m", "1.5g", "-1", "12k"} {
		if _, err := parseMemory(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestNameFrom(t *testing.T) {
	for in, want := range map[string]string{"/x/My Blog": "my-blog", "/x/app_2.0": "app-2-0", "/x/_site_": "site"} {
		if got := nameFrom(in); got != want {
			t.Errorf("nameFrom(%q) = %q, want %q", in, got, want)
		}
	}
}
