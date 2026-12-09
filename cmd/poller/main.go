package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/santhosh/tracenet/internal/platform/config"
	"github.com/santhosh/tracenet/internal/platform/httpx"
	"github.com/santhosh/tracenet/internal/poller"
	"github.com/santhosh/tracenet/pkg/contracts"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("poller stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	interval, err := config.Duration("POLL_INTERVAL", 15*time.Second)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	brokers := strings.Split(config.String("KAFKA_BROKERS", "localhost:9092,localhost:9094,localhost:9096"), ",")

	publisher := poller.NewKafkaPublisher(brokers, contracts.TopicManufacturerPOReceived)
	p := poller.New(
		poller.NewHTTPDistributorClient(config.String("DISTRIBUTOR_URL", "http://localhost:8081")),
		poller.NewHTTPManufacturerClient(config.String("MANUFACTURER_URL", "http://localhost:8082")),
		publisher,
		logger,
		time.Now,
	)

	runDone := make(chan struct{})
	go func() {
		defer close(runDone)
		p.Run(ctx, interval)
	}()

	serveErr := httpx.ListenAndServe(ctx, logger, config.String("POLLER_ADDR", ":8083"), poller.NewHandler(p, logger, time.Now))

	stop()
	<-runDone
	if err := publisher.Close(); err != nil {
		logger.Error("close publisher", "error", err)
	}
	return serveErr
}
