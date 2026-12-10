package backend_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/santhosh/tracenet/internal/backend"
	"github.com/santhosh/tracenet/pkg/contracts"
)

type callLog struct {
	calls []string
}

func (l *callLog) add(format string, args ...any) {
	l.calls = append(l.calls, fmt.Sprintf(format, args...))
}

type fakeSource struct {
	log       *callLog
	queue     []backend.Message
	cancel    context.CancelFunc
	commitErr error
}

func (f *fakeSource) Fetch(ctx context.Context) (backend.Message, error) {
	if len(f.queue) == 0 {
		f.cancel()
		return backend.Message{}, ctx.Err()
	}
	msg := f.queue[0]
	f.queue = f.queue[1:]
	return msg, nil
}

func (f *fakeSource) Commit(_ context.Context, msg backend.Message) error {
	f.log.add("commit:%d", msg.Offset)
	return f.commitErr
}

type fakeHandler struct {
	log *callLog
	err error
}

func (f *fakeHandler) Handle(_ context.Context, event contracts.EventEnvelope) error {
	f.log.add("handle:%s", event.EventID)
	return f.err
}

type fakeDLQ struct {
	log  *callLog
	err  error
	sent []contracts.DeadLetterMessage
}

func (f *fakeDLQ) Publish(_ context.Context, msg contracts.DeadLetterMessage) error {
	f.log.add("dlq:%d", msg.Offset)
	f.sent = append(f.sent, msg)
	return f.err
}

func validEvent(id string) []byte {
	event := contracts.EventEnvelope{
		EventID:      id,
		PONumber:     "PO-1001",
		SourceSystem: contracts.SourceSystemManufacturer,
		CapturedAt:   time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC),
		Payload: contracts.ManufacturerPurchaseOrder{
			PONumber:        "PO-1001",
			Status:          contracts.POStatusOpen,
			OrderDate:       contracts.MustParseDate("2026-06-01"),
			SourceUpdatedAt: time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC),
		},
	}
	b, err := json.Marshal(event)
	if err != nil {
		panic(err)
	}
	return b
}

func message(offset int64, value []byte) backend.Message {
	return backend.Message{Topic: contracts.TopicManufacturerPOReceived, Partition: 2, Offset: offset, Key: []byte("PO-1001"), Value: value}
}

type harness struct {
	log      *callLog
	source   *fakeSource
	handler  *fakeHandler
	dlq      *fakeDLQ
	consumer *backend.Consumer
	ctx      context.Context
}

func newHarness(queue ...backend.Message) *harness {
	ctx, cancel := context.WithCancel(context.Background())
	log := &callLog{}
	h := &harness{
		log:     log,
		source:  &fakeSource{log: log, queue: queue, cancel: cancel},
		handler: &fakeHandler{log: log},
		dlq:     &fakeDLQ{log: log},
		ctx:     ctx,
	}
	h.consumer = backend.NewConsumer(h.source, h.handler, h.dlq, slog.New(slog.NewTextHandler(io.Discard, nil)), time.Now)
	return h
}

func TestConsumerCommitsOnlyAfterHandling(t *testing.T) {
	t.Parallel()

	h := newHarness(message(10, validEvent("evt-1")), message(11, validEvent("evt-2")))

	if err := h.consumer.Run(h.ctx); err != nil {
		t.Fatalf("run: %v", err)
	}

	want := []string{"handle:evt-1", "commit:10", "handle:evt-2", "commit:11"}
	if fmt.Sprint(h.log.calls) != fmt.Sprint(want) {
		t.Fatalf("calls %v, want %v", h.log.calls, want)
	}
}

func TestConsumerRoutesPoisonPillsToDLQ(t *testing.T) {
	t.Parallel()

	missingPO := validEvent("evt-9")
	var parsed map[string]any
	if err := json.Unmarshal(missingPO, &parsed); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	parsed["po_number"] = ""
	missingPO, err := json.Marshal(parsed)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	tests := []struct {
		name  string
		value []byte
	}{
		{name: "invalid json", value: []byte(`{not json`)},
		{name: "missing po_number", value: missingPO},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := newHarness(message(5, tc.value), message(6, validEvent("evt-2")))

			if err := h.consumer.Run(h.ctx); err != nil {
				t.Fatalf("run: %v", err)
			}

			want := []string{"dlq:5", "commit:5", "handle:evt-2", "commit:6"}
			if fmt.Sprint(h.log.calls) != fmt.Sprint(want) {
				t.Fatalf("calls %v, want %v", h.log.calls, want)
			}
			dead := h.dlq.sent[0]
			if dead.OriginalTopic != contracts.TopicManufacturerPOReceived || dead.Partition != 2 || dead.Offset != 5 {
				t.Fatalf("dead letter lost origin metadata: %+v", dead)
			}
			if dead.Error == "" || dead.RawPayload != string(tc.value) {
				t.Fatalf("dead letter missing error or raw payload: %+v", dead)
			}
		})
	}
}

func TestConsumerStopsWithoutCommittingOnHandlerError(t *testing.T) {
	t.Parallel()

	h := newHarness(message(1, validEvent("evt-1")), message(2, validEvent("evt-2")))
	h.handler.err = errors.New("mysql unavailable")

	err := h.consumer.Run(h.ctx)

	if !errors.Is(err, h.handler.err) {
		t.Fatalf("got %v, want handler error", err)
	}
	if want := []string{"handle:evt-1"}; fmt.Sprint(h.log.calls) != fmt.Sprint(want) {
		t.Fatalf("calls %v, want %v: nothing may be committed and the next message must not be read", h.log.calls, want)
	}
}

func TestConsumerStopsWithoutCommittingWhenDLQFails(t *testing.T) {
	t.Parallel()

	h := newHarness(message(1, []byte(`{not json`)), message(2, validEvent("evt-2")))
	h.dlq.err = errors.New("broker unavailable")

	err := h.consumer.Run(h.ctx)

	if !errors.Is(err, h.dlq.err) {
		t.Fatalf("got %v, want dlq error", err)
	}
	if want := []string{"dlq:1"}; fmt.Sprint(h.log.calls) != fmt.Sprint(want) {
		t.Fatalf("calls %v, want %v", h.log.calls, want)
	}
}

func TestConsumerReturnsCleanlyOnShutdown(t *testing.T) {
	t.Parallel()

	h := newHarness()

	if err := h.consumer.Run(h.ctx); err != nil {
		t.Fatalf("got %v, want nil on context cancellation", err)
	}
}
