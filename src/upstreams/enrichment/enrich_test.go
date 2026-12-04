package enrichment_test

import (
	"bytes"
	"context"
	"eyesecurity/internal/berror"
	"eyesecurity/internal/bhttp"
	"eyesecurity/src/upstreams"
	"eyesecurity/src/upstreams/enrichment"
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

type EnrichTestSuite struct {
	suite.Suite

	ctrl   *gomock.Controller
	client *mocks.MockClient
}

func TestEnrichTestSuite(t *testing.T) {
	t.Parallel()
	suite.Run(t, new(EnrichTestSuite))
}

func (s *EnrichTestSuite) SetupTest() {
	s.ctrl = gomock.NewController(s.T())
	s.client = mocks.NewMockClient(s.ctrl)
}

func (s *EnrichTestSuite) TestGetCallsTheEnrichmentService() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	up := enrichment.NewUpstream(s.client, "https://api.heyering.com/", "eye-am-hiring", logger)
	ctx := context.Background()
	request := `{"id":23493,"asset":"DC01","ip":"192.168.0.1","category":"contentinjection"}`
	response := `{

    "asn": "ASN1337",
    "category": "T1659",
    "correlationId": 23578

}`
	s.client.EXPECT().
		Do(ctx, http.MethodPost, "https://api.heyering.com/enrichment", bytes.NewReader([]byte(request)), gomock.Any()).
		DoAndReturn(func(_ context.Context, _, _ string, _ io.Reader, opts ...bhttp.RequestOption) ([]byte, error) {
			req := httptest.NewRequest(http.MethodPost, "https://api.heyering.com/enrichment", nil)
			for _, opt := range opts {
				opt(req)
			}
			s.Equal("eye-am-hiring", req.Header.Get("Authorization"))
			return []byte(response), nil
		})
	enrichedRow, err := up.Enrich(ctx, 23493, "DC01", "192.168.0.1", "contentinjection")
	s.Require().NoError(err)
	s.Equal("ASN1337", enrichedRow.ASN)
	s.Equal("T1659", enrichedRow.Category)
	s.Equal(23578, enrichedRow.CorrelationID)
}

func (s *EnrichTestSuite) TestReturnsTheErrorIfA400Occurs() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	up := enrichment.NewUpstream(s.client, "https://api.heyering.com/", "eye-am-hiring", logger)
	ctx := context.Background()
	request := `{"id":23493,"asset":"DC01","ip":"192.168.0.1","category":"contentinjection"}`
	response := `{

    "error": "Bad request",
    "message": "Invalid category"

}`
	s.client.EXPECT().
		Do(ctx, http.MethodPost, "https://api.heyering.com/enrichment", bytes.NewReader([]byte(request)), gomock.Any()).
		Return(
			[]byte(response),
			&bhttp.Error{
				StatusCode: http.StatusBadRequest,
				Err:        "Bad request",
				Message:    []byte("invalid category"),
				URL:        "https://api.heyering.com/enrichment",
			},
		)
	_, err := up.Enrich(ctx, 23493, "DC01", "192.168.0.1", "contentinjection")
	s.Require().Error(err)
	s.True(berror.Is(err, upstreams.ErrBadRequest))
	s.Equal("invalid category", berror.Cause(err).Error())
}
