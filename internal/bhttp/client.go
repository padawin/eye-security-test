package bhttp

// mockable bhttp_client.go

import (
	"context"
	"io"
	"log/slog"
	"net/http"
)

// HTTPClient is the transport-level client that actually executes requests.
// Middlewares and concrete clients such as PooledClient implement it.
type HTTPClient interface {
	Do(logger *slog.Logger, req *http.Request) (*http.Response, error)
}

// Middleware wraps an HTTPClient to add cross-cutting behaviour such as
// retries or rate limiting.
type Middleware func(HTTPClient) HTTPClient

type Client interface {
	Do(ctx context.Context, method, url string, body io.Reader, opts ...RequestOption) ([]byte, error)
}

type ClientImpl struct {
	httpClient HTTPClient
	logger     *slog.Logger
	config     *Config
}

func NewClient(logger *slog.Logger, config *Config, httpClient HTTPClient, middlewares ...Middleware) *ClientImpl {
	clientMiddleware := httpClient
	for _, middleware := range middlewares {
		clientMiddleware = middleware(clientMiddleware)
	}
	return &ClientImpl{
		httpClient: clientMiddleware,
		logger:     logger,
		config:     config,
	}
}

func (c *ClientImpl) Do(ctx context.Context, method, url string, body io.Reader, opts ...RequestOption) ([]byte, error) {
	req, logger, err := newRequest(ctx, c.logger, c.config, method, url, body, opts...)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(logger, req)
	if err != nil {
		return nil, err
	}
	return handleResponse(logger, resp)
}
