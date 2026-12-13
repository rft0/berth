// Package dotenv reads .env files.
package dotenv

import (
	"fmt"
	"strings"

	"berth/internal/store"
)

// Parse reads the .env format: KEY=value lines, comments, an optional
// "export", and quotes. Double quotes understand \n and may span lines, which
// private keys need. A $ is always literal, so passwords arrive unchanged.
func Parse(text string) ([]store.EnvVar, error) {
	text = strings.TrimPrefix(text, "\ufeff")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	var vars []store.EnvVar
	for line := 1; text != ""; {
		start := line
		row, rest, _ := strings.Cut(text, "\n")
		text = rest
		line++
		row = strings.TrimSpace(row)
		if row == "" || row[0] == '#' {
			continue
		}
		if after, ok := strings.CutPrefix(row, "export "); ok {
			row = strings.TrimSpace(after)
		}
		key, value, ok := strings.Cut(row, "=")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if !ok || key == "" || strings.ContainsAny(key, " \t") {
			return nil, fmt.Errorf("line %d is not KEY=value", start) // the line itself may be secret
		}
		if value != "" && (value[0] == '"' || value[0] == '\'') {
			quote := value[0]
			value = value[1:]
			end := closing(value, quote)
			for end < 0 {
				if text == "" {
					return nil, fmt.Errorf("the quote on line %d is never closed", start)
				}
				var next string
				next, text, _ = strings.Cut(text, "\n")
				line++
				value += "\n" + next
				end = closing(value, quote)
			}
			if tail := strings.TrimSpace(value[end+1:]); tail != "" && tail[0] != '#' {
				return nil, fmt.Errorf("unexpected text after the quote on line %d", line-1)
			}
			value = value[:end]
			if quote == '"' {
				value = strings.NewReplacer(`\\`, `\`, `\n`, "\n", `\r`, "\r", `\t`, "\t", `\"`, `"`, `\$`, "$").Replace(value)
			}
		} else if strings.HasPrefix(value, "#") {
			value = ""
		} else if i := strings.Index(strings.ReplaceAll(value, "\t", " "), " #"); i >= 0 {
			value = strings.TrimSpace(value[:i])
		}
		vars = append(vars, store.EnvVar{Key: key, Value: value, Secret: true})
	}
	return vars, nil
}

// closing finds the quote that ends s. Only double quotes can be escaped.
func closing(s string, quote byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && quote == '"' {
			i++
		} else if s[i] == quote {
			return i
		}
	}
	return -1
}
