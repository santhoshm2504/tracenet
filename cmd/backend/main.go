package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"github.com/santhosh/tracenet/internal/backend"
	"github.com/santhosh/tracenet/internal/platform/config"
	"github.com/santhosh/tracenet/internal/platform/httpx"
	"github.com/santhosh/tracenet/pkg/contracts"
)

const defaultDSN = "root@tcp(localhost:3306)/tracenet?parseTime=true&loc=UTC"

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("backend stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	signalCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := sql.Open("mysql", config.String("MYSQL_DSN", defaultDSN))
	if err != nil {
		return fmt.Errorf("open mysql: %w", err)
	}
	defer db.Close()
	if err := db.PingContext(signalCtx); err != nil {
		return fmt.Errorf("ping mysql: %w", err)
	}

	brokers := strings.Split(config.String("KAFKA_BROKERS", "localhost:9092,localhost:9094,localhost:9096"), ",")
	source := backend.NewKafkaSource(brokers, contracts.TopicManufacturerPOReceived, contracts.ConsumerGroupBackend)
	dlq := backend.NewKafkaDeadLetterPublisher(brokers, contracts.TopicManufacturerPODLQ)

	processor := backend.NewProcessor(
		backend.NewMySQLStore(db, logger, time.Now),
		backend.NewHTTPWriteBackClient(config.String("DISTRIBUTOR_URL", "http://localhost:8081")),
		logger,
	)
	consumer := backend.NewConsumer(source, processor, dlq, logger, time.Now)

	handler := backend.NewAPIHandler(
		backend.NewMySQLReader(db),
		backend.NewHTTPPollTrigger(config.String("POLLER_URL", "http://localhost:8083")),
		logger,
		time.Now,
		config.String("CORS_ORIGIN", "http://localhost:5173"),
	)

	ctx, cancel := context.WithCancel(signalCtx)
	defer cancel()

	consumerErr := make(chan error, 1)
	go func() {
		consumerErr <- consumer.Run(ctx)
		cancel()
	}()

	serveErr := httpx.ListenAndServe(ctx, logger, config.String("BACKEND_ADDR", ":8080"), handler)

	cancel()
	runErr := <-consumerErr

	return errors.Join(serveErr, runErr, source.Close(), dlq.Close())
}
