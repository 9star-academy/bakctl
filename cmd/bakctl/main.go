package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/9star-academy/bakctl/internal/cli"
)

var version = "dev"

func main() {
	os.Exit(run())
}

func run() int {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	return cli.Execute(ctx, version, os.Stdout, os.Stderr, os.Args[1:])
}
