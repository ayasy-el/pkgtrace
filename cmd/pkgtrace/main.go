package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/ayasy-el/pkgtrace/internal/pkgtrace"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := pkgtrace.Run(ctx, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}
