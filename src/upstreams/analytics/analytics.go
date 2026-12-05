package analytics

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

// analyticsEvent mirrors the AnalyticsEvent schema from the OpenAPI document.
type analyticsEvent struct {
	ID            int    `json:"id"`
	Asset         string `json:"asset"`
	IP            string `json:"ip"`
	Category      string `json:"category"`
	ASN           string `json:"asn"`
	CorrelationID int    `json:"correlationId"`
}

// analyticsResponse mirrors the AnalyticsSuccessResponse schema.
type analyticsResponse struct {
	Status        string `json:"status"`
	ItemsIngested int    `json:"itemsIngested"`
}

// Send delivers the provided events to the Analytics Service.
func (u *UpstreamImpl) Send(ctx context.Context, events []entities.AnalyticsEvent) error {
	if len(events) == 0 {
		return nil
	}

	urlStr := fmt.Sprintf("%s/analytics", strings.TrimRight(u.baseURL, "/"))
	uu, err := url.Parse(urlStr)
	if err != nil {
		return berror.New(ErrParseHost, err)
	}

	payload := make([]analyticsEvent, 0, len(events))
	for _, event := range events {
		payload = append(payload, analyticsEvent{
			ID:            event.ID,
			Asset:         event.AssetName,
			IP:            event.IP,
			Category:      event.Category,
			ASN:           event.ASN,
			CorrelationID: event.CorrelationID,
		})
	}

	data, err := json.Marshal(payload)
	if err != nil {
		return berror.New(ErrEncodeRequest, err)
	}

	var opts []bhttp.RequestOption
	if u.authorization != "" {
		opts = append(opts, bhttp.WithHeader(authorizationHeader, u.authorization))
	}

	u.logger.Debug("Call analytics service", "baseURL", u.baseURL, "url", uu.String(), "items", len(events))
	body, err := u.client.Do(ctx, http.MethodPost, uu.String(), bytes.NewReader(data), opts...)
	if err != nil {
		u.logger.Debug("Call analytics service, error", "error", err.Error())
		// The deepest cause is an *bhttp.Error both when the HTTP client
		// returns a non-retryable status and when retries are exhausted.
		if cause, ok := berror.Cause(err).(*bhttp.Error); ok {
			message := serverMessage(cause)
			if upstreams.IsPermanentStatusCode(cause.StatusCode) {
				return berror.New(upstreams.ErrBadRequest, errors.New(message))
			}
			return berror.New(ErrCallClient, errors.New(message))
		}
		return berror.New(ErrCallClient, err)
	}

	var result analyticsResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return berror.New(ErrUnmarshalResponse, err)
	}
	if result.Status != "ok" {
		return berror.New(ErrAnalyticsStatus, errors.New(serverBodyMessage(body, result.Status)))
	}
	if result.ItemsIngested != len(events) {
		return berror.New(
			ErrAnalyticsStatus,
			fmt.Errorf("analytics service ingested %d of %d items", result.ItemsIngested, len(events)),
		)
	}

	return nil
}

// serverMessage extracts the server-provided message from an HTTP error,
// falling back to the HTTP status text when the body is empty.
func serverMessage(httpErr *bhttp.Error) string {
	if message := strings.TrimSpace(string(httpErr.Message)); message != "" {
		return message
	}
	return httpErr.Err
}

func serverBodyMessage(body []byte, status string) string {
	if message := strings.TrimSpace(string(body)); message != "" {
		return message
	}
	return fmt.Sprintf("Analytics service returned status %q", status)
}
