package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"gointegrity/internal/cli"
)

// Override at build time with: go build -ldflags '-X main.version=v1.0.0' ./cmd/gointegrity
var version = "0.1.0"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	app := cli.App{In: os.Stdin, Out: os.Stdout, Err: os.Stderr, Version: version}
	code := app.Run(ctx, os.Args[1:])
	stop() // os.Exit does not execute deferred functions.
	os.Exit(code)
}
