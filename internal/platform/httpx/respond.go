package httpx

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/santhosh/tracenet/pkg/contracts"
)

type Responder struct {
	logger *slog.Logger
}

func NewResponder(logger *slog.Logger) *Responder {
	return &Responder{logger: logger}
}

func (r *Responder) JSON(w http.ResponseWriter, status int, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		r.logger.Error("marshal response", "error", err)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if _, err := w.Write(body); err != nil {
		r.logger.Error("write response", "error", err)
	}
}

type errorBody struct {
	Error string `json:"error"`
}

func (r *Responder) Error(w http.ResponseWriter, status int, message string) {
	r.JSON(w, status, errorBody{Error: message})
}

func DecodeJSON(r *http.Request, v any) error {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return fmt.Errorf("decode request body: %w", err)
	}
	return nil
}

func Health(resp *Responder, service string, now func() time.Time) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		resp.JSON(w, http.StatusOK, contracts.HealthResponse{
			Status:    "ok",
			Service:   service,
			Timestamp: now().UTC(),
		})
	}
}
