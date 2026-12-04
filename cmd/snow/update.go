package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"

	"github.com/emmyfong/snow/internal/update"
)

func runUpdate(stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	next, err := update.Install(ctx, version)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "snow update:", err)
		return 1
	}
	if next == version {
		_, _ = fmt.Fprintf(stdout, "Snow %s is up to date.\n", version)
		return 0
	}
	_, _ = fmt.Fprintf(stdout, "Updated Snow from %s to %s.\n", version, next)
	_, _ = fmt.Fprintln(stdout, "The next launch offers to restart any older Snow server. Restarting stops the programs in its panes.")
	return 0
}
