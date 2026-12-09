package poller

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/santhosh/tracenet/pkg/contracts"
)

type DistributorClient interface {
	ListPurchaseOrders(ctx context.Context) ([]contracts.DistributorPurchaseOrder, error)
}

type ManufacturerClient interface {
	GetPurchaseOrder(ctx context.Context, poNumber string) (contracts.ManufacturerPurchaseOrder, error)
}

type Publisher interface {
	Publish(ctx context.Context, event contracts.EventEnvelope) error
}

type Result struct {
	Published int
	Skipped   int
	Failed    int
}

type Poller struct {
	distributor  DistributorClient
	manufacturer ManufacturerClient
	publisher    Publisher
	logger       *slog.Logger
	now          func() time.Time

	mu sync.Mutex
}

func New(
	distributor DistributorClient,
	manufacturer ManufacturerClient,
	publisher Publisher,
	logger *slog.Logger,
	now func() time.Time,
) *Poller {
	return &Poller{
		distributor:  distributor,
		manufacturer: manufacturer,
		publisher:    publisher,
		logger:       logger,
		now:          now,
	}
}

func (p *Poller) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		res, err := p.Poll(ctx)
		if err != nil {
			p.logger.Error("poll cycle failed", "error", err)
		} else {
			p.logger.Info("poll cycle finished", "published", res.Published, "skipped", res.Skipped, "failed", res.Failed)
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (p *Poller) Poll(ctx context.Context) (Result, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	orders, err := p.distributor.ListPurchaseOrders(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("list distributor purchase orders: %w", err)
	}

	var res Result
	for _, o := range orders {
		if err := ctx.Err(); err != nil {
			return res, fmt.Errorf("poll interrupted: %w", err)
		}

		status, err := NormalizeStatus(o.Status)
		if err != nil {
			p.logger.Warn("skipping purchase order", "po_number", o.PONumber, "error", err)
			res.Failed++
			continue
		}
		if status != contracts.POStatusOpen {
			res.Skipped++
			continue
		}

		if err := p.publishOrder(ctx, o.PONumber); err != nil {
			p.logger.Warn("publish purchase order failed", "po_number", o.PONumber, "error", err)
			res.Failed++
			continue
		}
		res.Published++
	}
	return res, nil
}

func (p *Poller) publishOrder(ctx context.Context, poNumber string) error {
	payload, err := p.manufacturer.GetPurchaseOrder(ctx, poNumber)
	if err != nil {
		return fmt.Errorf("get manufacturer purchase order %s: %w", poNumber, err)
	}

	payload.Status, err = NormalizeStatus(string(payload.Status))
	if err != nil {
		return fmt.Errorf("normalize manufacturer status for %s: %w", poNumber, err)
	}

	event := contracts.EventEnvelope{
		EventID:      uuid.NewString(),
		PONumber:     poNumber,
		SourceSystem: contracts.SourceSystemManufacturer,
		CapturedAt:   p.now().UTC(),
		Payload:      payload,
	}
	if err := p.publisher.Publish(ctx, event); err != nil {
		return fmt.Errorf("publish purchase order %s: %w", poNumber, err)
	}
	return nil
}
