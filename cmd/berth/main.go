// Command berth deploys apps to a small server.
package main

import (
	"os"

	"berth/internal/cli"
)

func main() { os.Exit(cli.Main()) }
