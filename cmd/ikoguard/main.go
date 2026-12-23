package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
)

// Version is replaced by downstream build tooling when a versioned binary is built.
var Version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], os.Stdout, os.Stderr, os.LookupEnv))
}
