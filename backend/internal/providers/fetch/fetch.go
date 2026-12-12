// Package fetch is the shared, budgeted HTTP GET used by vacancy adapters.
// Errors carry safe categories only (see providers.Failure).
package fetch

import (
	"context"
	"io"
	"net/http"
	"time"

	"jobhub-ai/backend/internal/providers"
)

const maxBody = 8 << 20

// UserAgent identifies the collector. Sites can block it by name.
const UserAgent = "JobHubCollector/1.0 (+https://jobhub.kz/bot)"

// Budget caps requests per run so one source cannot run away.
type Budget struct {
	Max  int
	Used int
}

func (b *Budget) Remaining() int { return b.Max - b.Used }

// Get fetches url within the budget and returns the body.
func Get(ctx context.Context, client *http.Client, budget *Budget, url string, headers map[string]string) ([]byte, error) {
	if budget != nil {
		if budget.Used >= budget.Max {
			return nil, providers.Failure("REQUEST_BUDGET_EXHAUSTED")
		}
		budget.Used++
	}
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, providers.Failure("INVALID_REQUEST")
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept-Language", "ru,kk;q=0.9,en;q=0.8")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, providers.Failure("PROVIDER_REQUEST_FAILED")
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		return nil, providers.Failure("PROVIDER_RATE_LIMITED")
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return nil, providers.Failure("PROVIDER_ACCESS_DENIED")
	case resp.StatusCode == http.StatusNotFound:
		return nil, providers.Failure("PROVIDER_NOT_FOUND")
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		return nil, providers.Failure("PROVIDER_HTTP_ERROR")
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil || len(body) > maxBody {
		return nil, providers.Failure("PROVIDER_RESPONSE_INVALID")
	}
	return body, nil
}
