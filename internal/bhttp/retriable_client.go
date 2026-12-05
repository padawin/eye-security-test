package bhttp

import (
	"context"
	"errors"
	"eyesecurity/internal/berror"
	"io"
	"log/slog"
	"math"
	"net/http"
	"time"
)

var (
	ErrMaxRetriesExceeded = errors.New("max retries exceeded")
	ErrRewindRequestBody  = errors.New("rewind request body for retry")
)

type RetryOption struct {
	client        HTTPClient
	maxRetries    int
	backoffFactor float64
}

func WithRetry(config *Config) Middleware {
	return func(client HTTPClient) HTTPClient {
		return &RetryOption{
			client:        client,
			maxRetries:    config.Retry.MaxRetries,
			backoffFactor: config.Retry.BackoffFactor,
		}
	}
}

func (rc *RetryOption) Do(logger *slog.Logger, req *http.Request) (*http.Response, error) {
	var resp *http.Response
	var err error

	logger.Info("try doing request")
	for attempt := 0; attempt <= rc.maxRetries; attempt++ {
		if attempt > 0 {
			delay := time.Duration(float64(time.Second) * math.Pow(rc.backoffFactor, float64(attempt-1)))
			logger.Info("request failed, wait", "retry_delay", delay)
			select {
			case <-time.After(delay):
			case <-req.Context().Done():
				logger.Info("Context cancelled during retry wait, stopping")
				return nil, req.Context().Err()
			}
		}

		reqCopy := req.Clone(req.Context())
		// The previous attempt consumed req.Body. Rewind it from GetBody so a
		// retried request sends its payload again instead of an empty body.
		if req.GetBody != nil {
			body, bodyErr := req.GetBody()
			if bodyErr != nil {
				return nil, berror.New(ErrRewindRequestBody, bodyErr)
			}
			reqCopy.Body = body
		}
		resp, err = rc.client.Do(logger, reqCopy)

		if err == nil && resp != nil {
			// 429 is retried because the upstream is rate limited and asks the
			// caller to slow down. Other 4xx are terminal.
			if resp.StatusCode < 500 && resp.StatusCode != http.StatusTooManyRequests {
				logger.Info("request succeeded")
				return resp, nil
			}
			if attempt < rc.maxRetries && resp.Body != nil {
				resp.Body.Close() //nolint:errcheck
				resp = nil
			}
		} else if errors.Is(err, context.Canceled) {
			logger.Info("Context cancelled, stopping")
			return nil, err
		} else if err != nil {
			logger.Error("request failed", "error", err)
		}
	}

	logger.Info("all request retries failed, stop")
	if err == nil && resp != nil {
		return nil, exhaustedResponseError(resp)
	}
	if resp != nil && resp.Body != nil {
		resp.Body.Close() //nolint:errcheck
	}
	return nil, berror.New(ErrMaxRetriesExceeded, err)
}

// exhaustedResponseError preserves the last upstream response (status, body
// and URL) in the error chain while keeping the ErrMaxRetriesExceeded
// sentinel. It consumes and closes the response body.
func exhaustedResponseError(resp *http.Response) error {
	var body []byte
	if resp.Body != nil {
		defer resp.Body.Close() //nolint:errcheck

		var err error
		body, err = io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if err != nil {
			return berror.New(ErrMaxRetriesExceeded, err)
		}
	}

	url := ""
	if resp.Request != nil {
		url = resp.Request.URL.String()
	}

	httpErr := &Error{
		StatusCode: resp.StatusCode,
		Err:        http.StatusText(resp.StatusCode),
		Message:    body,
		URL:        url,
	}
	return berror.New(ErrMaxRetriesExceeded, httpErr)
}
