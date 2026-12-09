package distributor

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/santhosh/tracenet/internal/platform/httpx"
	"github.com/santhosh/tracenet/pkg/contracts"
)

type handler struct {
	store  *Store
	resp   *httpx.Responder
	logger *slog.Logger
}

func NewHandler(store *Store, logger *slog.Logger, now func() time.Time) http.Handler {
	h := &handler{store: store, resp: httpx.NewResponder(logger), logger: logger}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", httpx.Health(h.resp, "distributor", now))
	mux.HandleFunc("GET /purchase-orders", h.listPurchaseOrders)
	mux.HandleFunc("POST /purchase-orders/{poNumber}/write-back", h.writeBack)
	mux.HandleFunc("GET /write-backs", h.listWriteBacks)
	return mux
}

func (h *handler) listPurchaseOrders(w http.ResponseWriter, _ *http.Request) {
	h.resp.JSON(w, http.StatusOK, h.store.List())
}

func (h *handler) listWriteBacks(w http.ResponseWriter, _ *http.Request) {
	h.resp.JSON(w, http.StatusOK, h.store.WriteBacks())
}

func (h *handler) writeBack(w http.ResponseWriter, r *http.Request) {
	poNumber := r.PathValue("poNumber")

	var req contracts.WriteBackRequest
	if err := httpx.DecodeJSON(r, &req); err != nil {
		h.resp.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := validateWriteBack(poNumber, req); err != nil {
		h.resp.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	received, duplicate, err := h.store.RecordWriteBack(req)
	switch {
	case errors.Is(err, ErrPurchaseOrderNotFound):
		h.resp.Error(w, http.StatusNotFound, err.Error())
		return
	case err != nil:
		h.logger.Error("record write-back", "po_number", poNumber, "error", err)
		h.resp.Error(w, http.StatusInternalServerError, "internal error")
		return
	}

	message := "write-back recorded"
	if duplicate {
		message = "duplicate write-back ignored"
	}
	h.logger.Info("write-back received",
		"po_number", req.PONumber,
		"shipment_id", req.ShipmentID,
		"correlation_id", req.CorrelationID,
		"duplicate", duplicate,
	)
	h.resp.JSON(w, http.StatusOK, contracts.WriteBackResponse{
		Accepted:   true,
		PONumber:   req.PONumber,
		ShipmentID: req.ShipmentID,
		ReceivedAt: received.ReceivedAt,
		Message:    message,
	})
}

func validateWriteBack(pathPO string, req contracts.WriteBackRequest) error {
	switch {
	case req.PONumber != pathPO:
		return errors.New("po_number in body does not match path")
	case req.LineItemNumber == 0:
		return errors.New("line_item_number must be positive")
	case blank(req.ProductNumber):
		return errors.New("missing product_number")
	case blank(req.ShipmentID):
		return errors.New("missing shipment_id")
	case blank(req.CorrelationID):
		return errors.New("missing correlation_id")
	case blank(string(req.ShipmentStatus)):
		return errors.New("missing shipment_status")
	case req.PreviousEstimatedShipmentDate.IsZero():
		return errors.New("missing previous_estimated_shipment_date")
	case req.NewEstimatedShipmentDate.IsZero():
		return errors.New("missing new_estimated_shipment_date")
	case req.ChangeDetectedAt.IsZero():
		return errors.New("missing change_detected_at")
	}
	return nil
}

func blank(s string) bool {
	return strings.TrimSpace(s) == ""
}
