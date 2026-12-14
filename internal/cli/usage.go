package cli

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"berth/internal/core"
	"berth/internal/remote"
)

// usageError is a command that was typed wrong.
type usageError struct {
	text    string
	missing string // the first word that is missing, such as "app"
}

func (e *usageError) Error() string { return e.text }

// explain gives cmd and everything below it errors that say what to type.
func explain(cmd *cobra.Command) {
	cmd.SetFlagErrorFunc(flagError)
	if cmd.HasSubCommands() {
		cmd.SuggestionsMinimumDistance = 2
		cmd.DisableFlagsInUseLine = true
		cmd.Args = unknownCommand
		cmd.RunE = func(cmd *cobra.Command, _ []string) error { return cmd.Help() }
	} else if check := cmd.Args; check != nil {
		cmd.Args = func(cmd *cobra.Command, args []string) error {
			if check(cmd, args) == nil {
				return nil
			}
			return wrongWords(cmd, args)
		}
	}
	for _, c := range cmd.Commands() {
		explain(c)
	}
}

// words returns what a command expects after its name, such as "<app>".
func words(cmd *cobra.Command) []string { return strings.Fields(cmd.Use)[1:] }

func usage(cmd *cobra.Command) string {
	return strings.Join(append([]string{cmd.CommandPath()}, words(cmd)...), " ")
}

func wrongWords(cmd *cobra.Command, args []string) error {
	expected := words(cmd)
	for i, w := range expected {
		if i < len(args) || strings.HasPrefix(w, "[") {
			continue
		}
		name := strings.TrimSuffix(strings.Trim(w, "<>"), "...")
		example := slices.Concat([]string{cmd.CommandPath()}, args, expected[i:])
		return &usageError{fmt.Sprintf("which %s?\nUse: %s", name, strings.Join(example, " ")), name}
	}
	// The words are not repeated here, because one of them could be a secret.
	text := fmt.Sprintf("too many words after `%s`\nUse: %s", cmd.CommandPath(), usage(cmd))
	if len(expected) == 0 {
		for _, c := range cmd.Root().Commands() {
			if c.Name() == args[0] && !c.Hidden {
				text += "\nDid you mean: " + usage(c)
			}
		}
	}
	return &usageError{text: text}
}

func unknownCommand(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return nil
	}
	text := fmt.Sprintf("there is no command `%s %s`", cmd.CommandPath(), args[0])
	if near := cmd.SuggestionsFor(args[0]); len(near) > 0 {
		for i := range near {
			near[i] = cmd.CommandPath() + " " + near[i]
		}
		text += "\nDid you mean: " + strings.Join(near, ", ")
	}
	return &usageError{text: fmt.Sprintf("%s\nAll commands: %s --help", text, cmd.CommandPath())}
}

func flagError(cmd *cobra.Command, err error) error {
	text := err.Error()
	var value *pflag.InvalidValueError
	var empty *pflag.ValueRequiredError
	var unknown *pflag.NotExistError
	switch {
	case errors.As(err, &value):
		kind := "another value"
		switch value.GetFlag().Value.Type() {
		case "int", "int64":
			kind = "a whole number"
		case "float64":
			kind = "a number"
		case "bool":
			kind = "true or false"
		}
		text = fmt.Sprintf("--%s needs %s, not %q", value.GetFlag().Name, kind, value.GetValue())
	case errors.As(err, &empty):
		text = fmt.Sprintf("--%s needs a value", empty.GetFlag().Name)
	case errors.As(err, &unknown):
		option := "--" + unknown.GetSpecifiedName()
		if unknown.GetSpecifiedShortnames() != "" {
			option = "-" + unknown.GetSpecifiedName()
		}
		text = fmt.Sprintf("there is no option %s", option)
	}
	return &usageError{text: fmt.Sprintf("%s\nAll options: %s --help", text, cmd.CommandPath())}
}

// appsHint lists the apps when err is about a missing or wrong app name. It
// returns nothing if that would take long or ask for an SSH password.
func appsHint(err error) string {
	var typed *usageError
	var failed *remote.Error
	if !(errors.As(err, &typed) && typed.missing == "app") &&
		!(errors.As(err, &failed) && strings.HasPrefix(failed.Text, "no app named ")) {
		return ""
	}
	cfg, err := loadConfig()
	if err != nil {
		return ""
	}
	t, err := cfg.target(serverFlag)
	if ssh, ok := t.(remote.Target); err != nil || ok && ssh != "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var apps []core.AppView
	quiet := remote.Handler{Event: func(string) {}, Output: func([]byte) {}}
	if t.Call(ctx, "list", nil, nil, quiet, &apps) != nil || len(apps) == 0 {
		return ""
	}
	names := make([]string, len(apps))
	for i, a := range apps {
		names[i] = a.Name
	}
	return "Your apps: " + strings.Join(names, ", ")
}
