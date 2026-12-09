package poller

import (
	"errors"
	"fmt"
	"strings"

	"github.com/santhosh/tracenet/pkg/contracts"
)

var ErrUnknownStatus = errors.New("unknown purchase order status")

func NormalizeStatus(raw string) (contracts.POStatus, error) {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "OPEN", "ACTIVE", "PENDING", "IN PROGRESS", "IN_PROGRESS":
		return contracts.POStatusOpen, nil
	case "CLOSED", "COMPLETED", "FULFILLED", "CANCELLED", "CANCELED":
		return contracts.POStatusClosed, nil
	default:
		return "", fmt.Errorf("status %q: %w", raw, ErrUnknownStatus)
	}
}
