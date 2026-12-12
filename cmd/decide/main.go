package main

import (
	"context"
	"os"

	"github.com/kazuki-oshino/decide/internal/cli"
)

func main() {
	// Keep the OS default for interrupts so a blocked read on stdin also terminates.
	os.Exit(cli.Run(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
