package backend

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/santhosh/tracenet/pkg/contracts"
)

type PendingChange struct {
	ID      uint64
	Request contracts.WriteBackRequest
}

type StateStore interface {
	ApplyEvent(ctx context.Context, event contracts.EventEnvelope) ([]PendingChange, error)
	RecordWriteBack(ctx context.Context, changeID uint64, status contracts.WriteBackStatus, errMessage string) error
}

type WriteBackClient interface {
	WriteBack(ctx context.Context, req contracts.WriteBackRequest) error
}

type Processor struct {
	store  StateStore
	writer WriteBackClient
	logger *slog.Logger
}

func NewProcessor(store StateStore, writer WriteBackClient, logger *slog.Logger) *Processor {
	return &Processor{store: store, writer: writer, logger: logger}
}

func (p *Processor) Handle(ctx context.Context, event contracts.EventEnvelope) error {
	changes, err := p.store.ApplyEvent(ctx, event)
	if err != nil {
		return fmt.Errorf("apply event %s: %w", event.EventID, err)
	}

	for _, change := range changes {
		status, errMessage := contracts.WriteBackStatusCompleted, ""
		if err := p.writer.WriteBack(ctx, change.Request); err != nil {
			p.logger.Warn("write-back failed",
				"po_number", change.Request.PONumber,
				"shipment_id", change.Request.ShipmentID,
				"error", err,
			)
			status, errMessage = contracts.WriteBackStatusFailed, err.Error()
		}
		if err := p.store.RecordWriteBack(ctx, change.ID, status, errMessage); err != nil {
			return fmt.Errorf("record write-back %d for event %s: %w", change.ID, event.EventID, err)
		}
	}
	return nil
}
