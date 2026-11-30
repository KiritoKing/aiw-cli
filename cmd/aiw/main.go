package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/KiritoKing/aiw-cli/internal/aiw"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := aiw.RunContext(ctx, os.Args[1:])
	stop()
	code, report := aiw.ExitStatus(err)
	if report {
		fmt.Fprintln(os.Stderr, "aiw:", err)
	}
	if code != 0 {
		os.Exit(code)
	}
}
