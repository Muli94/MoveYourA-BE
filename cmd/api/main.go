// Command api runs the MoveYourA backend.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	// Walks are cut on dates in the walker's IANA time zone; the distroless image has no zoneinfo of its own.
	_ "time/tzdata"

	"github.com/Muli94/moveyoura-api/internal/app"
	"github.com/Muli94/moveyoura-api/internal/config"
)

// version is set at build time: -ldflags "-X main.version=...".
var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "api:", err)
		os.Exit(1) //nolint:gocritic // stop only restores signal handling; nothing is lost on exit
	}
}

func run(ctx context.Context) error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	a, err := app.New(ctx, cfg, version)
	if err != nil {
		return err
	}
	return a.Run(ctx)
}
