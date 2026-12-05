package bhttp_test

import (
	"context"
	"eyesecurity/internal/berror"
	"eyesecurity/internal/bhttp"
	"eyesecurity/internal/test/server"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/suite"
)

type BHTTPSuite struct {
	suite.Suite
	mux                    *http.ServeMux
	serverShutDownCallBack func()
	port                   int
}

func (s *BHTTPSuite) SetupSuite() {
	var wg sync.WaitGroup
	wg.Add(1)
	s.serverShutDownCallBack = server.CreateHTTPServer(
		func(port int) {
			s.port = port
			wg.Done()
		},
		s.mux,
	)
	wg.Wait()
}

func (s *BHTTPSuite) TearDownSuite() {
	s.serverShutDownCallBack()
}

type HeadersSuite struct {
	*BHTTPSuite
}

func (s *HeadersSuite) TestDoAppliesRequestOptions() {
	headers := make(chan http.Header, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headers <- r.Header.Clone()
		io.WriteString(w, "OK!") //nolint:errcheck
	}))
	defer server.Close()

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	config := bhttp.NewDefaultConfig("useragent")
	client := bhttp.NewClient(logger, config, bhttp.NewPooledClient(config))

	body, err := client.Do(
		context.Background(),
		http.MethodGet,
		server.URL,
		nil,
		bhttp.WithHeader("Authorization", "api-key"),
		bhttp.WithHeaders(http.Header{
			"X-Trace-Id": []string{"first", "second"},
		}),
		bhttp.WithHeader("Content-Type", "application/vnd.api+json"),
	)
	s.Require().NoError(err)
	s.Require().Equal([]byte("OK!"), body)

	got := <-headers
	s.Require().Equal("api-key", got.Get("Authorization"))
	s.Require().Equal([]string{"first", "second"}, got.Values("X-Trace-Id"))
	s.Require().Equal("application/vnd.api+json", got.Get("Content-Type"))
	s.Require().Equal("useragent", got.Get("User-Agent"))
}

// Retriable client test suite

type RetriableClientSuite struct {
	*BHTTPSuite
	callsCount int
}

func getMux(callsCount *int) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/",
		func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, "OK!") //nolint:errcheck
			(*callsCount) = (*callsCount) + 1
		},
	)
	mux.HandleFunc("/400",
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, "400!") //nolint:errcheck
			(*callsCount) = (*callsCount) + 1
		},
	)
	mux.HandleFunc("/500",
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			io.WriteString(w, "500!") //nolint:errcheck
			(*callsCount) = (*callsCount) + 1
		},
	)
	mux.HandleFunc("/429",
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusTooManyRequests)
			io.WriteString(w, "429!") //nolint:errcheck
			(*callsCount) = (*callsCount) + 1
		},
	)

	return mux
}

func TestRetriableClientSuite(t *testing.T) {
	t.Parallel()
	s := &RetriableClientSuite{
		BHTTPSuite: &BHTTPSuite{},
	}
	s.mux = getMux(&s.callsCount)
	suite.Run(t, s)
}

func (s *RetriableClientSuite) SetupTest() {
	s.callsCount = 0
}

func (s *RetriableClientSuite) TestGetFailingEndpointRetries() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	config := bhttp.NewDefaultConfig("useragent")
	config.Retry.MaxRetries = 2
	client := bhttp.NewClient(
		logger, config,
		bhttp.NewPooledClient(config),
		bhttp.WithRetry(config),
	)
	start := time.Now()
	_, err := client.Do(context.Background(), "GET", fmt.Sprintf("http://localhost:%d/500", s.port), nil)
	s.GreaterOrEqual(time.Since(start), 2*time.Second)
	s.Require().Error(err)
	s.True(berror.Is(err, bhttp.ErrMaxRetriesExceeded))
	s.Equal(3, s.callsCount)
}

func (s *RetriableClientSuite) TestGetExhaustedRetriesPreservesTheLastResponse() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	config := bhttp.NewDefaultConfig("useragent")
	config.Retry.MaxRetries = 1
	client := bhttp.NewClient(
		logger, config,
		bhttp.NewPooledClient(config),
		bhttp.WithRetry(config),
	)
	_, err := client.Do(context.Background(), "GET", fmt.Sprintf("http://localhost:%d/500", s.port), nil)
	s.Require().Error(err)
	s.True(berror.Is(err, bhttp.ErrMaxRetriesExceeded))
	s.Equal(2, s.callsCount)
	berr, ok := berror.Cause(err).(*bhttp.Error)
	s.True(ok)
	s.Equal(http.StatusInternalServerError, berr.StatusCode)
	s.Equal([]byte("500!"), berr.Message)
}

func (s *RetriableClientSuite) TestGet429IsRetried() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	config := bhttp.NewDefaultConfig("useragent")
	config.Retry.MaxRetries = 1
	client := bhttp.NewClient(
		logger, config,
		bhttp.NewPooledClient(config),
		bhttp.WithRetry(config),
	)
	_, err := client.Do(context.Background(), "GET", fmt.Sprintf("http://localhost:%d/429", s.port), nil)
	s.Require().Error(err)
	s.True(berror.Is(err, bhttp.ErrMaxRetriesExceeded))
	s.Equal(2, s.callsCount)
	berr, ok := berror.Cause(err).(*bhttp.Error)
	s.True(ok)
	s.Equal(http.StatusTooManyRequests, berr.StatusCode)
	s.Equal([]byte("429!"), berr.Message)
}

func (s *RetriableClientSuite) TestRetriedRequestSendsTheBodyAgain() {
	var bodies []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		s.Require().NoError(err)
		bodies = append(bodies, string(body))
		if len(bodies) == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		io.WriteString(w, "OK!") //nolint:errcheck
	}))
	defer server.Close()

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	config := bhttp.NewDefaultConfig("useragent")
	config.Retry.MaxRetries = 1
	client := bhttp.NewClient(
		logger, config,
		bhttp.NewPooledClient(config),
		bhttp.WithRetry(config),
	)

	body, err := client.Do(context.Background(), http.MethodPost, server.URL, strings.NewReader("payload"))
	s.Require().NoError(err)
	s.Equal([]byte("OK!"), body)
	s.Equal([]string{"payload", "payload"}, bodies)
}

func (s *RetriableClientSuite) TestGetWorkingEndpointMakesOneCall() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	config := bhttp.NewDefaultConfig("useragent")
	config.Retry.MaxRetries = 2
	client := bhttp.NewClient(
		logger, config,
		bhttp.NewPooledClient(config),
		bhttp.WithRetry(config),
	)
	start := time.Now()
	body, err := client.Do(context.Background(), "GET", fmt.Sprintf("http://localhost:%d/", s.port), nil)
	s.Less(time.Since(start), 1*time.Second)
	s.Require().NoError(err)
	s.Equal(1, s.callsCount)
	s.Require().NoError(err)
	s.Equal([]byte("OK!"), body)
}

func (s *RetriableClientSuite) TestGet4xxEndpointMakesOneCall() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	config := bhttp.NewDefaultConfig("useragent")
	config.Retry.MaxRetries = 2
	client := bhttp.NewClient(
		logger, config,
		bhttp.NewPooledClient(config),
		bhttp.WithRetry(config),
	)
	start := time.Now()
	_, err := client.Do(context.Background(), "GET", fmt.Sprintf("http://localhost:%d/400", s.port), nil)
	s.Less(time.Since(start), 1*time.Second)
	s.Equal(1, s.callsCount)
	s.Require().Error(err)
	s.True(berror.Is(err, bhttp.ErrStatusCode))
	berr, ok := berror.Cause(err).(*bhttp.Error)
	s.True(ok)
	s.Equal(400, berr.StatusCode)
	s.Equal(fmt.Sprintf("http://localhost:%d/400", s.port), berr.URL)
}

// Rate limited client test suite

type RateLimitedClientSuite struct {
	*BHTTPSuite
}

func TestRateLimitedClientSuite(t *testing.T) {
	t.Parallel()
	s := &RateLimitedClientSuite{
		BHTTPSuite: &BHTTPSuite{},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/200",
		func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(500 * time.Millisecond)
			io.WriteString(w, "OK!") //nolint:errcheck
		},
	)
	s.mux = mux
	suite.Run(t, s)
}

func (s *RateLimitedClientSuite) TestWithNothingInQueueResultComesQuickly() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	config := bhttp.NewDefaultConfig("useragent")
	config.Retry.MaxRetries = 2
	client := bhttp.NewClient(
		logger, config,
		bhttp.NewPooledClient(config),
		bhttp.WithRateLimiting(config),
	)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{}, 1)
	var err error
	var body []byte
	go func() {
		body, err = client.Do(ctx, "GET", fmt.Sprintf("http://localhost:%d/200", s.port), nil)
		s.Require().NoError(err)
		done <- struct{}{}
	}()
	select {
	case <-time.After(800 * time.Millisecond):
		s.Fail("timeout")
	case <-done:
		close(done)
	}
	cancel()
	s.Require().NoError(err)
	s.Equal([]byte("OK!"), body)
}

func (s *RateLimitedClientSuite) TestWaitsToHaveASlotInQueue() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	config := bhttp.NewDefaultConfig("useragent")
	config.Retry.MaxRetries = 2
	client := bhttp.NewClient(
		logger, config,
		bhttp.NewPooledClient(config),
		bhttp.WithRateLimiting(config),
	)
	ctx, cancel := context.WithCancel(context.Background())
	start := time.Now()
	_, _ = client.Do(ctx, "GET", fmt.Sprintf("http://localhost:%d/200", s.port), nil)
	done := make(chan struct{}, 1)
	var body []byte
	var err error
	go func() {
		body, err = client.Do(ctx, "GET", fmt.Sprintf("http://localhost:%d/200", s.port), nil)
		s.Require().NoError(err)
		done <- struct{}{}
	}()
	select {
	case <-time.After(2 * time.Second):
		s.Fail("timeout")
	case <-done:
		close(done)
		s.Greater(time.Since(start), time.Second)
	}
	cancel()
	s.Require().NoError(err)
	s.Equal([]byte("OK!"), body)
}
