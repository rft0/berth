package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// In a code block or between backticks, at the start or after sudo.
var docsCommand = regexp.MustCompile("(?m)(?:^|`)(?:sudo )?berth ([a-z][^`\n]*)")

// Every command in the README and on the website has to exist, with these
// options and this many arguments.
func TestDocs(t *testing.T) {
	files, err := filepath.Glob("../../docs/content/*.md")
	if err != nil || len(files) == 0 {
		t.Fatalf("no docs: %v", err)
	}
	found := 0
	for _, path := range append(files, "../../README.md") {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		// Only code: prose also has lines that start with "berth".
		var code strings.Builder
		for i, part := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "```") {
			if i%2 == 1 {
				code.WriteString(part)
				continue
			}
			for j, inline := range strings.Split(part, "`") {
				if j%2 == 1 {
					code.WriteString("\n" + inline + "\n")
				}
			}
		}
		for _, m := range docsCommand.FindAllStringSubmatch(code.String(), -1) {
			line, _, _ := strings.Cut(m[1], "#")
			found++
			cmd, rest, err := newRoot().Find(strings.Fields(line))
			if err != nil || !cmd.HasParent() {
				t.Errorf("%s: berth %s: %v", filepath.Base(path), line, err)
				continue
			}
			if err := cmd.ParseFlags(rest); err != nil {
				t.Errorf("%s: berth %s: %v", filepath.Base(path), line, err)
				continue
			}
			// Text such as "`berth rm` keeps the data" names only the command.
			args := cmd.Flags().Args()
			if cmd.Runnable() && len(args) > 0 && cmd.Args != nil {
				if err := cmd.Args(cmd, args); err != nil {
					t.Errorf("%s: berth %s: %v", filepath.Base(path), line, err)
				}
			}
		}
	}
	if found < 80 {
		t.Errorf("found only %d commands", found)
	}
}
