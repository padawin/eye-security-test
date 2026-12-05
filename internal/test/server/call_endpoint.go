package server

import (
	"fmt"
	"io"
	"net/http"
	"strings"
)

type callEndpointOptions struct {
	body    io.Reader
	headers map[string]string
}

type callEndpointOptionCB func(*callEndpointOptions)

func WithBody(body string) callEndpointOptionCB {
	return func(options *callEndpointOptions) {
		options.body = strings.NewReader(body)
	}
}

func (s *HTTPSuite) getLocalURL(path string) string {
	return fmt.Sprintf("http://localhost:%d/%s", s.HTTPPort, strings.TrimPrefix(path, "/"))
}

func (s *HTTPSuite) CallEndpoint(endpoint string, method string, optionsCB ...callEndpointOptionCB) (statusCode int, respBody []byte, err error) {
	var req *http.Request
	var res *http.Response

	options := callEndpointOptions{
		headers: map[string]string{},
	}
	for _, optionCB := range optionsCB {
		optionCB(&options)
	}

	req, err = http.NewRequest(method, s.getLocalURL(endpoint), options.body)
	if err != nil {
		err = fmt.Errorf("client: could not create request: %s", err)
		return
	}

	for key, value := range options.headers {
		req.Header.Set(key, value)
	}

	res, err = http.DefaultClient.Do(req)
	if err != nil {
		err = fmt.Errorf("error making http request: %s", err)
		return
	}

	respBody, err = io.ReadAll(res.Body)
	defer res.Body.Close() //nolint:errcheck
	if err != nil {
		err = fmt.Errorf("client: could not read response body: %s", err)
		return
	}

	statusCode = res.StatusCode
	return
}
