package dotenv

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// The dashboard has a parser of its own, which runs the same cases:
// web/test/dotenv.test.mjs.
func TestParse(t *testing.T) {
	data, err := os.ReadFile("testdata/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name, Text string
		Want       [][2]string
		Error      string // the line that the message names
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			vars, err := Parse(c.Text)
			if c.Error != "" {
				if err == nil || !strings.Contains(err.Error(), "line "+c.Error) {
					t.Fatalf("got %v, want an error about line %s", err, c.Error)
				}
				return
			}
			if err != nil || len(vars) != len(c.Want) {
				t.Fatalf("got %+v, %v", vars, err)
			}
			for i, w := range c.Want {
				if vars[i].Key != w[0] || vars[i].Value != w[1] || !vars[i].Secret {
					t.Errorf("got %+v, want %q", vars[i], w)
				}
			}
		})
	}
}
