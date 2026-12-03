package metric_sender

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	models "github.com/mersikovs/korob.git/internal/model"
)

// Sender defines the contract for executing HTTP requests.
type Sender interface {
	Do(req *http.Request) (*http.Response, error)
}

type HTTPSender struct {
	client  Sender
	baseURL string
}

func NewHTTPSender(client Sender, address string) *HTTPSender {
	return &HTTPSender{
		client:  client,
		baseURL: fmt.Sprintf("http://%s/updates/", address),
	}
}

func (s *HTTPSender) Send(ctx context.Context, metrics map[string]models.Metrics) error {
	return PostMetricsBatch(ctx, s.client, s.baseURL, metrics)
}

// PostMetricsBatch serializes a map of metrics into a JSON array and sends it
func PostMetricsBatch(sendCtx context.Context, sender Sender, baseURL string, metrics map[string]models.Metrics) error {
	metricsSlice := make([]models.Metrics, 0)
	for _, v := range metrics {
		metricsSlice = append(metricsSlice, v)
	}

	jsonData, err := json.Marshal(metricsSlice)
	if err != nil {
		return fmt.Errorf("create json error: %w", err)
	}

	buf := bytes.NewBuffer(jsonData)

	ctx, cancel := context.WithTimeout(sendCtx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "POST", baseURL, buf)
	if err != nil {
		return fmt.Errorf("create request error: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Content-Encoding", "gzip")
	req.Header.Set("Accept-Encoding", "gzip")

	resp, err := sender.Do(req)
	if err != nil {
		return fmt.Errorf("sent metrics error: %w", err)
	}
	defer resp.Body.Close()

	if resp != nil && resp.Body != nil {
		if err := resp.Body.Close(); err != nil {
			return fmt.Errorf("body close error: %w", err)
		}
	}

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("sent metrics error status: %s", resp.Status)
	}

	return nil
}
