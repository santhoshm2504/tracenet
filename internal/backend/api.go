package backend

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/santhosh/tracenet/internal/platform/httpx"
	"github.com/santhosh/tracenet/pkg/contracts"
)

type PurchaseOrderReader interface {
	ListPurchaseOrders(ctx context.Context) ([]contracts.PurchaseOrderSummary, error)
	GetPurchaseOrder(ctx context.Context, poNumber string) (contracts.PurchaseOrderDetail, error)
}

type PollTrigger interface {
	Trigger(ctx context.Context) (contracts.PollTriggerResponse, error)
}

type api struct {
	reader PurchaseOrderReader
	poll   PollTrigger
	resp   *httpx.Responder
	logger *slog.Logger
}

func NewAPIHandler(reader PurchaseOrderReader, poll PollTrigger, logger *slog.Logger, now func() time.Time, allowedOrigin string) http.Handler {
	a := &api{reader: reader, poll: poll, resp: httpx.NewResponder(logger), logger: logger}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", httpx.Health(a.resp, "backend", now))
	mux.HandleFunc("GET /api/purchase-orders", a.listPurchaseOrders)
	mux.HandleFunc("GET /api/purchase-orders/{poNumber}", a.getPurchaseOrder)
	mux.HandleFunc("POST /api/poll", a.triggerPoll)
	return withCORS(allowedOrigin, mux)
}

func (a *api) listPurchaseOrders(w http.ResponseWriter, r *http.Request) {
	orders, err := a.reader.ListPurchaseOrders(r.Context())
	if err != nil {
		a.internalError(w, "list purchase orders", err)
		return
	}
	a.resp.JSON(w, http.StatusOK, orders)
}

func (a *api) getPurchaseOrder(w http.ResponseWriter, r *http.Request) {
	poNumber := r.PathValue("poNumber")
	detail, err := a.reader.GetPurchaseOrder(r.Context(), poNumber)
	switch {
	case errors.Is(err, ErrPurchaseOrderNotFound):
		a.resp.Error(w, http.StatusNotFound, err.Error())
		return
	case err != nil:
		a.internalError(w, "get purchase order "+poNumber, err)
		return
	}
	a.resp.JSON(w, http.StatusOK, detail)
}

func (a *api) triggerPoll(w http.ResponseWriter, r *http.Request) {
	res, err := a.poll.Trigger(r.Context())
	if err != nil {
		a.logger.Error("trigger poll", "error", err)
		a.resp.Error(w, http.StatusBadGateway, err.Error())
		return
	}
	a.resp.JSON(w, http.StatusOK, res)
}

func (a *api) internalError(w http.ResponseWriter, action string, err error) {
	a.logger.Error(action, "error", err)
	a.resp.Error(w, http.StatusInternalServerError, "internal error")
}

func withCORS(allowedOrigin string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", allowedOrigin)
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
