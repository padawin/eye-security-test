package bhttp

import (
	"errors"
	"eyesecurity/internal/berror"
	"log/slog"
	"net/http"

	"golang.org/x/time/rate"
)

var (
	ErrRateLimiter = errors.New("waiting for slot in rate limiter")
)

type RateLimitingOption struct {
	client  HTTPClient
	limiter *rate.Limiter
}

func WithRateLimiting(config *Config) Middleware {
	return func(client HTTPClient) HTTPClient {
		return &RateLimitingOption{
			client:  client,
			limiter: rate.NewLimiter(rate.Limit(config.RateLimiter.RPS), config.RateLimiter.Burst),
		}
	}
}

func (rlc *RateLimitingOption) Do(logger *slog.Logger, req *http.Request) (*http.Response, error) {
	logger.Info("wait for rate limiter before doing request")
	err := rlc.limiter.Wait(req.Context())
	if err != nil {
		return nil, berror.New(ErrRateLimiter, err)
	}

	logger.Info("do request")
	return rlc.client.Do(logger, req)
}
