package enrichment

import (
	"eyesecurity/internal/bhttp"
	"log/slog"
)

const authorizationHeader = "Authorization"

type UpstreamImpl struct {
	client        bhttp.Client
	baseURL       string
	authorization string
	logger        *slog.Logger
}

func NewUpstream(client bhttp.Client, baseURL, authorization string, logger *slog.Logger) *UpstreamImpl {
	return &UpstreamImpl{
		client:        client,
		baseURL:       baseURL,
		authorization: authorization,
		logger:        logger,
	}
}
