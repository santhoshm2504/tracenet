package manufacturer

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/santhosh/tracenet/internal/platform/httpx"
)

type handler struct {
	svc    *Service
	resp   *httpx.Responder
	logger *slog.Logger
}

func NewHandler(svc *Service, logger *slog.Logger, now func() time.Time) http.Handler {
	h := &handler{svc: svc, resp: httpx.NewResponder(logger), logger: logger}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", httpx.Health(h.resp, "manufacturer", now))
	mux.HandleFunc("GET /manufacturer/purchase-orders/{poNumber}", h.getPurchaseOrder)
	mux.HandleFunc("POST /manufacturer/reset", h.reset)
	return mux
}

func (h *handler) getPurchaseOrder(w http.ResponseWriter, r *http.Request) {
	poNumber := r.PathValue("poNumber")

	order, err := h.svc.Lookup(poNumber)
	switch {
	case errors.Is(err, ErrNotFound):
		h.resp.Error(w, http.StatusNotFound, err.Error())
		return
	case err != nil:
		h.logger.Error("lookup purchase order", "po_number", poNumber, "error", err)
		h.resp.Error(w, http.StatusInternalServerError, "internal error")
		return
	}

	h.logger.Info("purchase order looked up", "po_number", poNumber, "status", order.Status)
	h.resp.JSON(w, http.StatusOK, order)
}

func (h *handler) reset(w http.ResponseWriter, _ *http.Request) {
	h.svc.Reset()
	h.logger.Info("lookup counters reset")
	w.WriteHeader(http.StatusNoContent)
}
