package enrichment

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"eyesecurity/internal/berror"
	"eyesecurity/internal/bhttp"
	"eyesecurity/src/entities"
	"eyesecurity/src/upstreams"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

type enrichRequest struct {
	ID       int    `json:"id"`
	Asset    string `json:"asset"`
	IP       string `json:"ip"`
	Category string `json:"category"`
}

type enrichResponse struct {
	ASN           string `json:"asn"`
	Category      string `json:"category"`
	CorrelationID int    `json:"correlationId"`
}

type enrichErrorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}

func (u *UpstreamImpl) Enrich(ctx context.Context, id int, asset string, ip string, category string) (*entities.EnrichedActivityRow, error) {
	urlStr := fmt.Sprintf("%s/enrichment", strings.TrimRight(u.baseURL, "/"))
	uu, err := url.Parse(urlStr)
	if err != nil {
		// An unparseable URL means the configured host is malformed.
		u.logger.Error("Call enrichment service, invalid URL", "url", urlStr, "error", err.Error())
		return nil, berror.New(ErrParseHost, err)
	}

	data, err := json.Marshal(enrichRequest{ID: id, Asset: asset, IP: ip, Category: category})
	if err != nil {
		u.logger.Error("Call enrichment service, could not encode data", "id", id, "asset", asset, "ip", ip, "category", category, "error", err.Error())
		return nil, err
	}
	bodyReader := bytes.NewReader(data)

	var opts []bhttp.RequestOption
	if u.authorization != "" {
		opts = append(opts, bhttp.WithHeader(authorizationHeader, u.authorization))
	}

	u.logger.Debug("Call enrichment service", "baseURL", u.baseURL, "url", uu.String())
	body, err := u.client.Do(ctx, http.MethodPost, uu.String(), bodyReader, opts...)
	if err != nil {
		u.logger.Debug("Call enrichment service, error", "error", err.Error())
		if cause, ok := berror.Cause(err).(*bhttp.Error); ok {
			if upstreams.IsPermanentStatusCode(cause.StatusCode) {
				return nil, berror.New(upstreams.ErrBadRequest, errors.New(serverMessage(cause)))
			}
		}
		return nil, berror.New(ErrCallClient, err)
	}

	var result enrichResponse
	err = json.Unmarshal(body, &result)
	if err != nil {
		return nil, berror.New(ErrUnmarshalResponse, err)
	}

	res := &entities.EnrichedActivityRow{
		ASN:           result.ASN,
		Category:      result.Category,
		CorrelationID: result.CorrelationID,
	}

	return res, nil
}

// serverMessage extracts the server-provided message from an HTTP error,
// falling back to the HTTP status text when the body is empty.
func serverMessage(httpErr *bhttp.Error) string {
	if message := strings.TrimSpace(string(httpErr.Message)); message != "" {
		return message
	}
	return httpErr.Err
}
