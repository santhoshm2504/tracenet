package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/santhosh/tracenet/internal/distributor"
	"github.com/santhosh/tracenet/internal/platform/config"
	"github.com/santhosh/tracenet/internal/platform/httpx"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("distributor stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	store, err := distributor.LoadSeed(time.Now)
	if err != nil {
		return fmt.Errorf("load seed: %w", err)
	}

	addr := config.String("DISTRIBUTOR_ADDR", ":8081")
	return httpx.ListenAndServe(ctx, logger, addr, distributor.NewHandler(store, logger, time.Now))
}
