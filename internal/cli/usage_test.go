package cli

import (
	"io"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func fail(t *testing.T, line string) string {
	t.Helper()
	root := newRoot()
	root.SetArgs(strings.Fields(line))
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	err := root.Execute()
	if err == nil {
		t.Fatalf("berth %s was accepted", line)
	}
	return err.Error()
}

func TestUsageErrors(t *testing.T) {
	for line, want := range map[string]string{
		"logs":                  "which app?\nUse: berth logs <app>",
		"domain add blog":       "which domain?\nUse: berth domain add blog <domain>",
		"env set blog":          "which KEY=value?\nUse: berth env set blog KEY=value...",
		"secret put blog A b":   "too many words after `berth secret put`\nUse: berth secret put <app> <KEY>",
		"deploy a b":            "too many words after `berth deploy`\nUse: berth deploy [app]",
		"apps deployments":      "too many words after `berth ls`\nUse: berth ls\nDid you mean: berth deployments <app>",
		"restrat blog":          "there is no command `berth restrat`\nDid you mean: berth restart\nAll commands: berth --help",
		"domain list":           "there is no command `berth domain list`\nAll commands: berth domain --help",
		"logs blog --foo":       "there is no option --foo\nAll options: berth logs --help",
		"logs blog -x":          "there is no option -x\nAll options: berth logs --help",
		"logs blog --lines":     "--lines needs a value\nAll options: berth logs --help",
		"logs blog --lines abc": "--lines needs a whole number, not \"abc\"\nAll options: berth logs --help",
	} {
		if got := fail(t, line); got != want {
			t.Errorf("berth %s:\n%s\nwant:\n%s", line, got, want)
		}
	}
}

// Every command that needs something has to ask for it by name.
func TestEveryCommandAsks(t *testing.T) {
	var walk func(*cobra.Command)
	walk = func(cmd *cobra.Command) {
		for _, c := range cmd.Commands() {
			walk(c)
		}
		if w := words(cmd); len(w) == 0 || strings.HasPrefix(w[0], "[") {
			return
		}
		line := strings.TrimPrefix(cmd.CommandPath(), "berth ")
		if got := fail(t, line); !strings.HasPrefix(got, "which ") || !strings.Contains(got, "\nUse: berth "+line) {
			t.Errorf("berth %s: %s", line, got)
		}
	}
	walk(newRoot())
}
