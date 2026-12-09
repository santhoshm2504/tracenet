package distributor

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/santhosh/tracenet/pkg/contracts"
)

var ErrPurchaseOrderNotFound = errors.New("purchase order not found")

//go:embed seed/purchase_orders.json
var seedPurchaseOrders []byte

type ReceivedWriteBack struct {
	Request    contracts.WriteBackRequest `json:"request"`
	ReceivedAt time.Time                  `json:"received_at"`
}

type Store struct {
	mu       sync.Mutex
	now      func() time.Time
	orders   []contracts.DistributorPurchaseOrder
	received []ReceivedWriteBack
	byKey    map[string]int
}

func NewStore(orders []contracts.DistributorPurchaseOrder, now func() time.Time) *Store {
	return &Store{
		now:      now,
		orders:   slices.Clone(orders),
		received: []ReceivedWriteBack{},
		byKey:    map[string]int{},
	}
}

func LoadSeed(now func() time.Time) (*Store, error) {
	var orders []contracts.DistributorPurchaseOrder
	if err := json.Unmarshal(seedPurchaseOrders, &orders); err != nil {
		return nil, fmt.Errorf("decode distributor seed: %w", err)
	}
	return NewStore(orders, now), nil
}

func (s *Store) List() []contracts.DistributorPurchaseOrder {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.orders)
}

func (s *Store) WriteBacks() []ReceivedWriteBack {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.received)
}

func (s *Store) RecordWriteBack(req contracts.WriteBackRequest) (ReceivedWriteBack, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	idx := slices.IndexFunc(s.orders, func(o contracts.DistributorPurchaseOrder) bool {
		return o.PONumber == req.PONumber
	})
	if idx < 0 {
		return ReceivedWriteBack{}, false, fmt.Errorf("record write-back for %s: %w", req.PONumber, ErrPurchaseOrderNotFound)
	}

	key := req.CorrelationID + "|" + req.ShipmentID
	if i, ok := s.byKey[key]; ok {
		return s.received[i], true, nil
	}

	received := ReceivedWriteBack{Request: req, ReceivedAt: s.now().UTC()}
	s.byKey[key] = len(s.received)
	s.received = append(s.received, received)
	s.orders[idx].LastUpdatedDate = received.ReceivedAt
	return received, false, nil
}
