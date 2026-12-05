package bhttp

import (
	"context"
	"errors"
	"eyesecurity/internal/berror"
	"io"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
)

var (
	ErrCreateRequest = errors.New("create request")
)

// RequestOption customizes a single outgoing request, for example by adding
// headers.
type RequestOption func(*http.Request)

// WithHeader sets a request header, replacing any values already present for
// the given key.
func WithHeader(key, value string) RequestOption {
	return func(req *http.Request) {
		req.Header.Set(key, value)
	}
}

// WithHeaders sets the given headers on the request, replacing any values
// already present for the same keys. Multiple values per key are preserved.
func WithHeaders(headers http.Header) RequestOption {
	return func(req *http.Request) {
		for key, values := range headers {
			req.Header.Del(key)
			for _, value := range values {
				req.Header.Add(key, value)
			}
		}
	}
}

func newRequest(ctx context.Context, logger *slog.Logger, config *Config, method, url string, body io.Reader, opts ...RequestOption) (*http.Request, *slog.Logger, error) {
	requestID := uuid.New().String()
	logger = logger.With("method", method, "url", url, "id", requestID)
	logger.Info("create HTTP request", "user_agent", config.ApplicationUserAgent)
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, logger, berror.New(ErrCreateRequest, err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", config.ApplicationUserAgent)

	for _, opt := range opts {
		if opt != nil {
			opt(req)
		}
	}

	return req, logger, nil
}
