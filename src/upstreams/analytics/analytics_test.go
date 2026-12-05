package analytics_test

import (
	"context"
	"errors"
	"eyesecurity/internal/berror"
	"eyesecurity/internal/bhttp"
	"eyesecurity/src/entities"
	"eyesecurity/src/upstreams"
	"eyesecurity/src/upstreams/analytics"
	"eyesecurity/test/mocks"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"
)

type AnalyticsUpstreamTestSuite struct {
	suite.Suite

	ctrl   *gomock.Controller
	client *mocks.MockClient
}

func TestAnalyticsUpstreamTestSuite(t *testing.T) {
	t.Parallel()
	suite.Run(t, new(AnalyticsUpstreamTestSuite))
}

func (s *AnalyticsUpstreamTestSuite) SetupTest() {
	s.ctrl = gomock.NewController(s.T())
	s.client = mocks.NewMockClient(s.ctrl)
}

func (s *AnalyticsUpstreamTestSuite) newUpstream(baseURL string) *analytics.UpstreamImpl {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	return analytics.NewUpstream(s.client, baseURL, "eye-am-hiring", logger)
}

func givenAnalyticsEvents() []entities.AnalyticsEvent {
	return []entities.AnalyticsEvent{
		{
			ID:            23493,
			AssetName:     "DC01",
			IP:            "192.168.0.1",
			Category:      "T1659",
			ASN:           "ASN1337",
			CorrelationID: 23578,
			RowIdentifier: "23493",
		},
		{
			ID:            23494,
			AssetName:     "NB0483D",
			IP:            "10.0.0.1",
			Category:      "T1078",
			ASN:           "ASN4242",
			CorrelationID: 23579,
			RowIdentifier: "23494",
		},
	}
}

func (s *AnalyticsUpstreamTestSuite) TestSendPostsTheEventsWithAuthorization() {
	upstream := s.newUpstream("https://api.heyering.com/")
	ctx := context.Background()
	events := givenAnalyticsEvents()
	expectedBody := `[
		{"id":23493,"asset":"DC01","ip":"192.168.0.1","category":"T1659","asn":"ASN1337","correlationId":23578},
		{"id":23494,"asset":"NB0483D","ip":"10.0.0.1","category":"T1078","asn":"ASN4242","correlationId":23579}
	]`

	s.client.EXPECT().
		Do(ctx, http.MethodPost, "https://api.heyering.com/analytics", gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, _, _ string, body io.Reader, opts ...bhttp.RequestOption) ([]byte, error) {
			req := httptest.NewRequest(http.MethodPost, "https://api.heyering.com/analytics", nil)
			for _, opt := range opts {
				opt(req)
			}
			s.Equal("eye-am-hiring", req.Header.Get("Authorization"))

			sent, err := io.ReadAll(body)
			s.Require().NoError(err)
			s.JSONEq(expectedBody, string(sent))

			return []byte(`{"status":"ok","itemsIngested":2}`), nil
		})

	err := upstream.Send(ctx, events)
	s.Require().NoError(err)
}

func (s *AnalyticsUpstreamTestSuite) TestSendReturnsBadRequestWithTheServerMessage() {
	upstream := s.newUpstream("https://api.heyering.com/")
	ctx := context.Background()
	events := givenAnalyticsEvents()

	s.client.EXPECT().
		Do(ctx, http.MethodPost, "https://api.heyering.com/analytics", gomock.Any(), gomock.Any()).
		Return(nil, berror.New(bhttp.ErrStatusCode, &bhttp.Error{
			StatusCode: http.StatusBadRequest,
			Err:        http.StatusText(http.StatusBadRequest),
			Message:    []byte("invalid category"),
			URL:        "https://api.heyering.com/analytics",
		}))

	err := upstream.Send(ctx, events)
	s.Require().Error(err)
	s.True(berror.Is(err, upstreams.ErrBadRequest))
	s.Equal("invalid category", berror.Cause(err).Error())
}

func (s *AnalyticsUpstreamTestSuite) TestSendReturnsBadRequestWhenRetriesAreExhaustedOnA400() {
	upstream := s.newUpstream("https://api.heyering.com/")
	ctx := context.Background()
	events := givenAnalyticsEvents()

	s.client.EXPECT().
		Do(ctx, http.MethodPost, "https://api.heyering.com/analytics", gomock.Any(), gomock.Any()).
		Return(nil, berror.New(bhttp.ErrMaxRetriesExceeded, &bhttp.Error{
			StatusCode: http.StatusBadRequest,
			Err:        http.StatusText(http.StatusBadRequest),
			Message:    []byte("invalid category"),
			URL:        "https://api.heyering.com/analytics",
		}))

	err := upstream.Send(ctx, events)
	s.Require().Error(err)
	s.True(berror.Is(err, upstreams.ErrBadRequest))
	s.Equal("invalid category", berror.Cause(err).Error())
}

func (s *AnalyticsUpstreamTestSuite) TestSendReturnsTheServerMessageOnServerError() {
	upstream := s.newUpstream("https://api.heyering.com/")
	ctx := context.Background()
	events := givenAnalyticsEvents()

	s.client.EXPECT().
		Do(ctx, http.MethodPost, "https://api.heyering.com/analytics", gomock.Any(), gomock.Any()).
		Return(nil, berror.New(bhttp.ErrStatusCode, &bhttp.Error{
			StatusCode: http.StatusInternalServerError,
			Err:        http.StatusText(http.StatusInternalServerError),
			Message:    []byte("boom"),
			URL:        "https://api.heyering.com/analytics",
		}))

	err := upstream.Send(ctx, events)
	s.Require().Error(err)
	s.True(berror.Is(err, analytics.ErrCallClient))
	s.Equal("boom", berror.Cause(err).Error())
}

func (s *AnalyticsUpstreamTestSuite) TestSendReturnsAnErrorWhenTheStatusIsNotOK() {
	upstream := s.newUpstream("https://api.heyering.com/")
	ctx := context.Background()
	events := givenAnalyticsEvents()
	response := `{"status":"error","itemsIngested":0}`

	s.client.EXPECT().
		Do(ctx, http.MethodPost, "https://api.heyering.com/analytics", gomock.Any(), gomock.Any()).
		Return([]byte(response), nil)

	err := upstream.Send(ctx, events)
	s.Require().Error(err)
	s.True(berror.Is(err, analytics.ErrAnalyticsStatus))
	s.Equal(response, berror.Cause(err).Error())
}

func (s *AnalyticsUpstreamTestSuite) TestSendReturnsAnErrorOnNetworkFailure() {
	upstream := s.newUpstream("https://api.heyering.com/")
	ctx := context.Background()
	events := givenAnalyticsEvents()

	s.client.EXPECT().
		Do(ctx, http.MethodPost, "https://api.heyering.com/analytics", gomock.Any(), gomock.Any()).
		Return(nil, errors.New("connection refused"))

	err := upstream.Send(ctx, events)
	s.Require().Error(err)
	s.True(berror.Is(err, analytics.ErrCallClient))
	s.Equal("connection refused", berror.Cause(err).Error())
}

func (s *AnalyticsUpstreamTestSuite) TestSendDoesNothingForAnEmptyBatch() {
	upstream := s.newUpstream("https://api.heyering.com/")

	err := upstream.Send(context.Background(), nil)
	s.Require().NoError(err)
}

func (s *AnalyticsUpstreamTestSuite) TestSendReturnsAnErrorOnInvalidHost() {
	upstream := s.newUpstream("://invalid")

	err := upstream.Send(context.Background(), givenAnalyticsEvents())
	s.Require().Error(err)
	s.True(berror.Is(err, analytics.ErrParseHost))
}
