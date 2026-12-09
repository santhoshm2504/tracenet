package manufacturer

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/santhosh/tracenet/pkg/contracts"
)

var ErrNotFound = errors.New("purchase order not found")

//go:embed seed/purchase_orders.json
var seedPurchaseOrders []byte

type Service struct {
	mu        sync.Mutex
	now       func() time.Time
	orders    map[string]contracts.ManufacturerPurchaseOrder
	scenarios map[string]scenario
	lookups   map[string]int
}

func LoadSeed(now func() time.Time) (*Service, error) {
	var orders []contracts.ManufacturerPurchaseOrder
	if err := json.Unmarshal(seedPurchaseOrders, &orders); err != nil {
		return nil, fmt.Errorf("decode manufacturer seed: %w", err)
	}

	byNumber := make(map[string]contracts.ManufacturerPurchaseOrder, len(orders))
	for _, o := range orders {
		if o.PONumber == "" {
			return nil, errors.New("manufacturer seed contains an order without po_number")
		}
		if _, dup := byNumber[o.PONumber]; dup {
			return nil, fmt.Errorf("manufacturer seed contains duplicate po_number %s", o.PONumber)
		}
		byNumber[o.PONumber] = o
	}

	return &Service{
		now:       now,
		orders:    byNumber,
		scenarios: defaultScenarios(),
		lookups:   map[string]int{},
	}, nil
}

func (s *Service) Lookup(poNumber string) (contracts.ManufacturerPurchaseOrder, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	base, ok := s.orders[poNumber]
	if !ok {
		return contracts.ManufacturerPurchaseOrder{}, fmt.Errorf("lookup %s: %w", poNumber, ErrNotFound)
	}

	s.lookups[poNumber]++
	order := s.scenarios[poNumber].apply(base, s.lookups[poNumber])
	order.SourceUpdatedAt = s.now().UTC()
	return order, nil
}

func (s *Service) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	clear(s.lookups)
}
