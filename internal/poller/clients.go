package poller

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/santhosh/tracenet/pkg/contracts"
)

const clientTimeout = 10 * time.Second

type HTTPDistributorClient struct {
	baseURL string
	client  *http.Client
}

func NewHTTPDistributorClient(baseURL string) *HTTPDistributorClient {
	return &HTTPDistributorClient{baseURL: baseURL, client: &http.Client{Timeout: clientTimeout}}
}

func (c *HTTPDistributorClient) ListPurchaseOrders(ctx context.Context) ([]contracts.DistributorPurchaseOrder, error) {
	var orders []contracts.DistributorPurchaseOrder
	if err := getJSON(ctx, c.client, c.baseURL+"/purchase-orders", &orders); err != nil {
		return nil, fmt.Errorf("list purchase orders: %w", err)
	}
	return orders, nil
}

type HTTPManufacturerClient struct {
	baseURL string
	client  *http.Client
}

func NewHTTPManufacturerClient(baseURL string) *HTTPManufacturerClient {
	return &HTTPManufacturerClient{baseURL: baseURL, client: &http.Client{Timeout: clientTimeout}}
}

func (c *HTTPManufacturerClient) GetPurchaseOrder(ctx context.Context, poNumber string) (contracts.ManufacturerPurchaseOrder, error) {
	var order contracts.ManufacturerPurchaseOrder
	endpoint := c.baseURL + "/manufacturer/purchase-orders/" + url.PathEscape(poNumber)
	if err := getJSON(ctx, c.client, endpoint, &order); err != nil {
		return contracts.ManufacturerPurchaseOrder{}, fmt.Errorf("get purchase order %s: %w", poNumber, err)
	}
	return order, nil
}

func getJSON(ctx context.Context, client *http.Client, endpoint string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("call %s: %w", endpoint, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("call %s: unexpected status %d", endpoint, resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("decode response from %s: %w", endpoint, err)
	}
	return nil
}
