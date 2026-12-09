package backend

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/santhosh/tracenet/pkg/contracts"
)

const (
	writeBackTimeout = 10 * time.Second
	pollTimeout      = 30 * time.Second
)

type HTTPWriteBackClient struct {
	baseURL string
	client  *http.Client
}

func NewHTTPWriteBackClient(baseURL string) *HTTPWriteBackClient {
	return &HTTPWriteBackClient{baseURL: baseURL, client: &http.Client{Timeout: writeBackTimeout}}
}

func (c *HTTPWriteBackClient) WriteBack(ctx context.Context, req contracts.WriteBackRequest) error {
	body, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("marshal write-back: %w", err)
	}

	endpoint := c.baseURL + "/purchase-orders/" + url.PathEscape(req.PONumber) + "/write-back"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build write-back request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.client.Do(httpReq)
	if err != nil {
		return fmt.Errorf("call %s: %w", endpoint, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("call %s: unexpected status %d", endpoint, resp.StatusCode)
	}
	return nil
}

type HTTPPollTrigger struct {
	baseURL string
	client  *http.Client
}

func NewHTTPPollTrigger(baseURL string) *HTTPPollTrigger {
	return &HTTPPollTrigger{baseURL: baseURL, client: &http.Client{Timeout: pollTimeout}}
}

func (t *HTTPPollTrigger) Trigger(ctx context.Context) (contracts.PollTriggerResponse, error) {
	endpoint := t.baseURL + "/poll"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, nil)
	if err != nil {
		return contracts.PollTriggerResponse{}, fmt.Errorf("build poll request: %w", err)
	}

	resp, err := t.client.Do(req)
	if err != nil {
		return contracts.PollTriggerResponse{}, fmt.Errorf("call %s: %w", endpoint, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return contracts.PollTriggerResponse{}, fmt.Errorf("call %s: unexpected status %d", endpoint, resp.StatusCode)
	}
	var out contracts.PollTriggerResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return contracts.PollTriggerResponse{}, fmt.Errorf("decode poll response: %w", err)
	}
	return out, nil
}
