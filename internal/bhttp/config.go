package bhttp

import (
	"time"
)

type Config struct {
	Client struct {
		Dialer struct {
			Timeout   time.Duration
			KeepAlive time.Duration
		}
		MaxIdleConns          int
		MaxIdleConnsPerHost   int
		MaxConnsPerHost       int
		IdleConnTimeout       time.Duration
		TLSHandshakeTimeout   time.Duration
		ExpectContinueTimeout time.Duration
		Timeout               time.Duration
	}
	RateLimiter struct {
		RPS   float64
		Burst int
	}
	ApplicationUserAgent string
	Retry                struct {
		MaxRetries    int
		BackoffFactor float64
	}
}

func NewDefaultConfig(applicationUserAgent string) *Config {
	var config Config
	config.Client.Dialer.Timeout = 30 * time.Second
	config.Client.Dialer.KeepAlive = 30 * time.Second
	config.Client.MaxIdleConns = 100
	config.Client.MaxIdleConnsPerHost = 10
	config.Client.MaxConnsPerHost = 20
	config.Client.IdleConnTimeout = 90 * time.Second
	config.Client.TLSHandshakeTimeout = 10 * time.Second
	config.Client.ExpectContinueTimeout = 1 * time.Second
	config.Client.Timeout = 30 * time.Second

	config.RateLimiter.RPS = 5
	config.RateLimiter.Burst = 1

	config.ApplicationUserAgent = applicationUserAgent

	config.Retry.MaxRetries = 10
	config.Retry.BackoffFactor = 1.5

	return &config
}
