package backend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/santhosh/tracenet/pkg/contracts"
)

type Message struct {
	Topic     string
	Partition int
	Offset    int64
	Key       []byte
	Value     []byte
}

type MessageSource interface {
	Fetch(ctx context.Context) (Message, error)
	Commit(ctx context.Context, msg Message) error
}

type EventHandler interface {
	Handle(ctx context.Context, event contracts.EventEnvelope) error
}

type DeadLetterPublisher interface {
	Publish(ctx context.Context, msg contracts.DeadLetterMessage) error
}

type Consumer struct {
	source  MessageSource
	handler EventHandler
	dlq     DeadLetterPublisher
	logger  *slog.Logger
	now     func() time.Time
}

func NewConsumer(source MessageSource, handler EventHandler, dlq DeadLetterPublisher, logger *slog.Logger, now func() time.Time) *Consumer {
	return &Consumer{source: source, handler: handler, dlq: dlq, logger: logger, now: now}
}

func (c *Consumer) Run(ctx context.Context) error {
	for {
		msg, err := c.source.Fetch(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("fetch message: %w", err)
		}

		if err := c.process(ctx, msg); err != nil {
			if ctx.Err() != nil && errors.Is(err, context.Canceled) {
				return nil
			}
			return err
		}
	}
}

func (c *Consumer) process(ctx context.Context, msg Message) error {
	event, err := decode(msg.Value)
	if err != nil {
		if err := c.deadLetter(ctx, msg, err); err != nil {
			return err
		}
	} else if err := c.handler.Handle(ctx, event); err != nil {
		return fmt.Errorf("handle event %s at partition %d offset %d: %w", event.EventID, msg.Partition, msg.Offset, err)
	}

	if err := c.source.Commit(ctx, msg); err != nil {
		return fmt.Errorf("commit partition %d offset %d: %w", msg.Partition, msg.Offset, err)
	}
	return nil
}

func (c *Consumer) deadLetter(ctx context.Context, msg Message, cause error) error {
	c.logger.Error("routing message to dead letter topic",
		"partition", msg.Partition,
		"offset", msg.Offset,
		"error", cause,
	)
	dead := contracts.DeadLetterMessage{
		OriginalTopic: msg.Topic,
		Partition:     msg.Partition,
		Offset:        msg.Offset,
		Key:           string(msg.Key),
		Error:         cause.Error(),
		FailedAt:      c.now().UTC(),
		RawPayload:    string(msg.Value),
	}
	if err := c.dlq.Publish(ctx, dead); err != nil {
		return fmt.Errorf("publish partition %d offset %d to dead letter topic: %w", msg.Partition, msg.Offset, err)
	}
	return nil
}

func decode(value []byte) (contracts.EventEnvelope, error) {
	var event contracts.EventEnvelope
	if err := json.Unmarshal(value, &event); err != nil {
		return contracts.EventEnvelope{}, fmt.Errorf("decode event: %w", err)
	}
	if err := event.Validate(); err != nil {
		return contracts.EventEnvelope{}, err
	}
	return event, nil
}
