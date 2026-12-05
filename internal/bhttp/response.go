package bhttp

import (
	"errors"
	"eyesecurity/internal/berror"
	"io"
	"log/slog"
	"net/http"
)

var (
	ErrNilResponse = errors.New("nil response")
	ErrReadBody    = errors.New("read body")
	ErrStatusCode  = errors.New("got status code >= 400")
)

func handleResponse(logger *slog.Logger, resp *http.Response) ([]byte, error) {
	if resp == nil {
		return nil, ErrNilResponse
	}
	defer resp.Body.Close() //nolint:errcheck

	logger.Info("got HTTP response", "status_code", resp.StatusCode)

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, berror.New(ErrReadBody, err)
	}

	httpErr := checkResponse(resp, body)
	if httpErr != nil {
		return nil, berror.New(ErrStatusCode, httpErr)
	}

	return body, nil
}

func checkResponse(resp *http.Response, body []byte) error {
	if resp.StatusCode >= 400 {
		return &Error{
			StatusCode: resp.StatusCode,
			Err:        http.StatusText(resp.StatusCode),
			Message:    body,
			URL:        resp.Request.URL.String(),
		}
	}
	return nil
}
