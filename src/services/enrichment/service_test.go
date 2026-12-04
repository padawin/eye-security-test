package enrichment_test

import (
	"context"
	"errors"
	"eyesecurity/internal/berror"
	"eyesecurity/src/entities"
	"eyesecurity/src/services/enrichment"
	"eyesecurity/src/upstreams"
	"eyesecurity/test/mocks"
	"log/slog"
	"os"
	"testing"

	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"
)

type EnrichmentServiceTestSuite struct {
	suite.Suite

	ctrl     *gomock.Controller
	db       *mocks.MockEnrichmentModel
	upstream *mocks.MockEnrichmentUpstream
}

func TestEnrichmentServiceTestSuite(t *testing.T) {
	t.Parallel()
	suite.Run(t, new(EnrichmentServiceTestSuite))
}

func (s *EnrichmentServiceTestSuite) SetupTest() {
	s.ctrl = gomock.NewController(s.T())
	s.db = mocks.NewMockEnrichmentModel(s.ctrl)
	s.upstream = mocks.NewMockEnrichmentUpstream(s.ctrl)
}

func (s *EnrichmentServiceTestSuite) TestDoesNothingIfThereAreNoActivityToEnrich() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	batchSize := 10
	service := enrichment.NewService(logger, s.upstream, s.db, batchSize)
	ctx := context.Background()
	s.db.EXPECT().GetActivityToEnrich(ctx, batchSize).Return([]entities.ActivityRow{}, nil)
	err := service.EnrichActivities(ctx)
	s.Require().NoError(err)
}

func givenSomeActivityRows() []entities.ActivityRow {
	return []entities.ActivityRow{
		{
			ID:        1,
			AssetName: "asset 1",
			IP:        "IP 1",
			Category:  "Category 1",
		},
		{
			ID:        2,
			AssetName: "asset 2",
			IP:        "IP 2",
			Category:  "Category 2",
		},
		{
			ID:        3,
			AssetName: "asset 3",
			IP:        "IP 3",
			Category:  "Category 3",
		},
	}
}

func (s *EnrichmentServiceTestSuite) TestSkipsTheRowIfTheUpstreamFails() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	batchSize := 10
	service := enrichment.NewService(logger, s.upstream, s.db, batchSize)
	ctx := context.Background()
	activityRows := givenSomeActivityRows()
	enrichedRow2 := entities.EnrichedActivityRow{
		ASN:           "ASN2",
		Category:      "Category2",
		CorrelationID: 2,
	}
	enrichedRow3 := entities.EnrichedActivityRow{
		ASN:           "ASN3",
		Category:      "Category3",
		CorrelationID: 3,
	}
	// Fetching
	s.db.EXPECT().GetActivityToEnrich(ctx, batchSize).Return(activityRows, nil)
	// Calling upstream
	s.upstream.EXPECT().Enrich(ctx, activityRows[0].ID, activityRows[0].AssetName, activityRows[0].IP, activityRows[0].Category).Return(nil, errors.New("failed enriching"))
	s.upstream.EXPECT().Enrich(ctx, activityRows[1].ID, activityRows[1].AssetName, activityRows[1].IP, activityRows[1].Category).Return(&enrichedRow2, nil)
	s.upstream.EXPECT().Enrich(ctx, activityRows[2].ID, activityRows[2].AssetName, activityRows[2].IP, activityRows[2].Category).Return(&enrichedRow3, nil)
	// Saving enriched data
	s.db.EXPECT().RevertRowAsCreated(ctx, "1").Return(nil)
	s.db.EXPECT().SaveEnrichedData(ctx, "2", enrichedRow2).Return(nil)
	s.db.EXPECT().SaveEnrichedData(ctx, "3", enrichedRow3).Return(nil)
	err := service.EnrichActivities(ctx)
	s.Require().NoError(err)
}

func (s *EnrichmentServiceTestSuite) TestMarkRowsAsErrorsIfTheUpstreamReturns400() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	batchSize := 10
	service := enrichment.NewService(logger, s.upstream, s.db, batchSize)
	ctx := context.Background()
	activityRows := givenSomeActivityRows()
	enrichedRow3 := entities.EnrichedActivityRow{
		ASN:           "ASN3",
		Category:      "Category3",
		CorrelationID: 3,
	}
	// Fetching
	s.db.EXPECT().GetActivityToEnrich(ctx, batchSize).Return(activityRows, nil)
	// Calling upstream
	s.upstream.EXPECT().Enrich(ctx, activityRows[0].ID, activityRows[0].AssetName, activityRows[0].IP, activityRows[0].Category).Return(nil, errors.New("failed enriching"))
	s.upstream.EXPECT().Enrich(ctx, activityRows[1].ID, activityRows[1].AssetName, activityRows[1].IP, activityRows[1].Category).Return(nil, berror.New(upstreams.ErrBadRequest, errors.New("invalid IP")))
	s.upstream.EXPECT().Enrich(ctx, activityRows[2].ID, activityRows[2].AssetName, activityRows[2].IP, activityRows[2].Category).Return(&enrichedRow3, nil)
	// Marked failed row as errored
	s.db.EXPECT().RevertRowAsCreated(ctx, "1").Return(nil)
	s.db.EXPECT().MarkRowAsErrored(ctx, "2", "enrichment", "invalid IP").Return(nil)
	// Saving enriched data
	s.db.EXPECT().SaveEnrichedData(ctx, "3", enrichedRow3).Return(nil)
	err := service.EnrichActivities(ctx)
	s.Require().NoError(err)
}
