package cli

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"berth/internal/dotenv"
	"berth/internal/store"
)

func envImportCmd() *cobra.Command {
	var noRestart bool
	cmd := &cobra.Command{
		Use: "import <app> [file]", Short: "Store the variables of a .env file as secrets",
		Long: `Send the variables of a .env file (default: .env in the current folder) to the
server and store them as secrets. The file itself stays on this PC.

Variables with the same name are replaced, all others stay as they are.`,
		Args: cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			file := ".env"
			if len(args) == 2 {
				file = args[1]
			}
			vars, err := readEnvFile(file)
			if err != nil {
				return err
			}
			return setEnv(cmd, args[0], vars, noRestart)
		},
	}
	noRestartFlag(cmd, &noRestart)
	return cmd
}

func readEnvFile(file string) ([]store.EnvVar, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	vars, err := dotenv.Parse(string(raw))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	if len(vars) == 0 {
		return nil, fmt.Errorf("%s has no variables", file)
	}
	return vars, nil
}

// warnEnvInImage warns when `COPY . .` would bake a .env file into the image.
func warnEnvInImage(dir string) {
	if _, err := os.Stat(filepath.Join(dir, ".env")); errors.Is(err, os.ErrNotExist) {
		return
	}
	raw, _ := os.ReadFile(filepath.Join(dir, ".dockerignore"))
	ignored := false
	for line := range strings.Lines(string(raw)) {
		line = strings.TrimSpace(line)
		pattern, negated := strings.CutPrefix(line, "!")
		pattern = strings.TrimPrefix(strings.TrimPrefix(pattern, "**/"), "/")
		if ok, _ := path.Match(pattern, ".env"); ok {
			ignored = !negated
		}
	}
	if !ignored {
		step("Warning: .env is not in .dockerignore, so the build may copy your secrets into the image")
	}
}
