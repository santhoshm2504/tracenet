package backend_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/santhosh/tracenet/internal/backend"
	"github.com/santhosh/tracenet/pkg/contracts"
)

type fakeStore struct {
	changes     []backend.PendingChange
	applyErr    error
	recordErr   error
	recordedIDs []uint64
	statuses    []contracts.WriteBackStatus
	errMessages []string
}

func (f *fakeStore) ApplyEvent(context.Context, contracts.EventEnvelope) ([]backend.PendingChange, error) {
	return f.changes, f.applyErr
}

func (f *fakeStore) RecordWriteBack(_ context.Context, id uint64, status contracts.WriteBackStatus, errMessage string) error {
	f.recordedIDs = append(f.recordedIDs, id)
	f.statuses = append(f.statuses, status)
	f.errMessages = append(f.errMessages, errMessage)
	return f.recordErr
}

type fakeWriteBack struct {
	err  error
	sent []contracts.WriteBackRequest
}

func (f *fakeWriteBack) WriteBack(_ context.Context, req contracts.WriteBackRequest) error {
	f.sent = append(f.sent, req)
	return f.err
}

func pending(id uint64, shipmentID string) backend.PendingChange {
	return backend.PendingChange{
		ID: id,
		Request: contracts.WriteBackRequest{
			PONumber:      "PO-1001",
			ShipmentID:    shipmentID,
			CorrelationID: "evt-1",
		},
	}
}

func TestProcessorHandle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		store        *fakeStore
		writer       *fakeWriteBack
		wantErr      bool
		wantSent     int
		wantStatuses []contracts.WriteBackStatus
		wantErrText  string
	}{
		{
			name:         "change is written back and marked completed",
			store:        &fakeStore{changes: []backend.PendingChange{pending(7, "S1")}},
			writer:       &fakeWriteBack{},
			wantSent:     1,
			wantStatuses: []contracts.WriteBackStatus{contracts.WriteBackStatusCompleted},
		},
		{
			name:         "write-back failure is recorded and the event still succeeds",
			store:        &fakeStore{changes: []backend.PendingChange{pending(7, "S1")}},
			writer:       &fakeWriteBack{err: errors.New("distributor down")},
			wantSent:     1,
			wantStatuses: []contracts.WriteBackStatus{contracts.WriteBackStatusFailed},
			wantErrText:  "distributor down",
		},
		{
			name:         "every change is written back",
			store:        &fakeStore{changes: []backend.PendingChange{pending(1, "S1"), pending(2, "S2")}},
			writer:       &fakeWriteBack{},
			wantSent:     2,
			wantStatuses: []contracts.WriteBackStatus{contracts.WriteBackStatusCompleted, contracts.WriteBackStatusCompleted},
		},
		{
			name:   "no changes means no write-back",
			store:  &fakeStore{},
			writer: &fakeWriteBack{},
		},
		{
			name:    "store failure is returned and nothing is written back",
			store:   &fakeStore{applyErr: errors.New("mysql unavailable"), changes: []backend.PendingChange{pending(1, "S1")}},
			writer:  &fakeWriteBack{},
			wantErr: true,
		},
		{
			name:         "failing to record the outcome is returned",
			store:        &fakeStore{changes: []backend.PendingChange{pending(1, "S1")}, recordErr: errors.New("mysql unavailable")},
			writer:       &fakeWriteBack{},
			wantErr:      true,
			wantSent:     1,
			wantStatuses: []contracts.WriteBackStatus{contracts.WriteBackStatusCompleted},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			p := backend.NewProcessor(tc.store, tc.writer, slog.New(slog.NewTextHandler(io.Discard, nil)))
			err := p.Handle(context.Background(), contracts.EventEnvelope{EventID: "evt-1"})

			if (err != nil) != tc.wantErr {
				t.Fatalf("error %v, wantErr %v", err, tc.wantErr)
			}
			if len(tc.writer.sent) != tc.wantSent {
				t.Fatalf("sent %d write-backs, want %d", len(tc.writer.sent), tc.wantSent)
			}
			if len(tc.store.statuses) != len(tc.wantStatuses) {
				t.Fatalf("recorded %v, want %v", tc.store.statuses, tc.wantStatuses)
			}
			for i, want := range tc.wantStatuses {
				if tc.store.statuses[i] != want {
					t.Fatalf("status %d is %s, want %s", i, tc.store.statuses[i], want)
				}
			}
			if tc.wantErrText != "" && tc.store.errMessages[0] != tc.wantErrText {
				t.Fatalf("recorded error %q, want %q", tc.store.errMessages[0], tc.wantErrText)
			}
			for i, req := range tc.writer.sent {
				if req.ShipmentID != tc.store.changes[i].Request.ShipmentID {
					t.Fatalf("write-back %d sent for %s", i, req.ShipmentID)
				}
			}
		})
	}
}
