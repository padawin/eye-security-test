package bhttp

import (
	"log/slog"
	"net"
	"net/http"
)

type PooledClient struct {
	httpClient *http.Client
}

func NewPooledClient(config *Config) *PooledClient {
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   config.Client.Dialer.Timeout,
			KeepAlive: config.Client.Dialer.KeepAlive,
		}).DialContext,
		MaxIdleConns:          config.Client.MaxIdleConns,
		MaxIdleConnsPerHost:   config.Client.MaxIdleConnsPerHost,
		MaxConnsPerHost:       config.Client.MaxConnsPerHost,
		IdleConnTimeout:       config.Client.IdleConnTimeout,
		TLSHandshakeTimeout:   config.Client.TLSHandshakeTimeout,
		ExpectContinueTimeout: config.Client.ExpectContinueTimeout,
	}

	return &PooledClient{
		httpClient: &http.Client{
			Transport: transport,
			Timeout:   config.Client.Timeout,
		},
	}
}

func (c *PooledClient) Do(_ *slog.Logger, req *http.Request) (*http.Response, error) {
	return c.httpClient.Do(req)
}
