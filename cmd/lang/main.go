package main

import (
	"os"

	"lang/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:]))
}
