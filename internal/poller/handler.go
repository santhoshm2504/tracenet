package poller

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/santhosh/tracenet/internal/platform/httpx"
	"github.com/santhosh/tracenet/pkg/contracts"
)

type handler struct {
	poller *Poller
	resp   *httpx.Responder
	logger *slog.Logger
	now    func() time.Time
}

func NewHandler(poller *Poller, logger *slog.Logger, now func() time.Time) http.Handler {
	h := &handler{poller: poller, resp: httpx.NewResponder(logger), logger: logger, now: now}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", httpx.Health(h.resp, "poller", now))
	mux.HandleFunc("POST /poll", h.poll)
	return mux
}

func (h *handler) poll(w http.ResponseWriter, r *http.Request) {
	res, err := h.poller.Poll(r.Context())
	if err != nil {
		h.logger.Error("manual poll failed", "error", err)
		h.resp.Error(w, http.StatusBadGateway, err.Error())
		return
	}

	h.resp.JSON(w, http.StatusOK, contracts.PollTriggerResponse{
		Triggered: true,
		PolledAt:  h.now().UTC(),
		Published: res.Published,
		Skipped:   res.Skipped,
		Failed:    res.Failed,
	})
}
