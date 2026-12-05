package analytics_test

import (
	"context"
	"errors"
	"eyesecurity/internal/berror"
	"eyesecurity/src/entities"
	"eyesecurity/src/services/analytics"
	"eyesecurity/src/upstreams"
	"eyesecurity/test/mocks"
	"log/slog"
	"os"
	"testing"

	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"
)

type AnalyticsServiceTestSuite struct {
	suite.Suite

	ctrl     *gomock.Controller
	model    *mocks.MockAnalyticsModel
	upstream *mocks.MockAnalyticsUpstream
}

func TestAnalyticsServiceTestSuite(t *testing.T) {
	t.Parallel()
	suite.Run(t, new(AnalyticsServiceTestSuite))
}

func (s *AnalyticsServiceTestSuite) SetupTest() {
	s.ctrl = gomock.NewController(s.T())
	s.model = mocks.NewMockAnalyticsModel(s.ctrl)
	s.upstream = mocks.NewMockAnalyticsUpstream(s.ctrl)
}

func (s *AnalyticsServiceTestSuite) newService(batchSize int) *analytics.Service {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	return analytics.NewService(logger, s.upstream, s.model, batchSize)
}

func givenSomeAnalyticsEvents() []entities.AnalyticsEvent {
	return []entities.AnalyticsEvent{
		{
			ID:            1,
			AssetName:     "asset 1",
			IP:            "IP 1",
			Category:      "T1659",
			ASN:           "ASN1",
			CorrelationID: 11,
			RowIdentifier: "1",
		},
		{
			ID:            2,
			AssetName:     "asset 2",
			IP:            "IP 2",
			Category:      "T1078",
			ASN:           "ASN2",
			CorrelationID: 22,
			RowIdentifier: "2",
		},
	}
}

func (s *AnalyticsServiceTestSuite) TestDoesNothingIfThereAreNoActivitiesToSend() {
	batchSize := 20
	service := s.newService(batchSize)
	ctx := context.Background()

	s.model.EXPECT().GetActivityToSendToAnalytics(ctx, batchSize).Return([]entities.AnalyticsEvent{}, nil)

	err := service.SendActivities(ctx)
	s.Require().NoError(err)
}

func (s *AnalyticsServiceTestSuite) TestSendsTheBatchAndMarksRowsAsDone() {
	batchSize := 20
	service := s.newService(batchSize)
	ctx := context.Background()
	events := givenSomeAnalyticsEvents()

	s.model.EXPECT().GetActivityToSendToAnalytics(ctx, batchSize).Return(events, nil)
	s.upstream.EXPECT().Send(ctx, events).Return(nil)
	s.model.EXPECT().MarkRowsAsDone(ctx, []string{"1", "2"}).Return(nil)

	err := service.SendActivities(ctx)
	s.Require().NoError(err)
}

func (s *AnalyticsServiceTestSuite) TestMarksRowsAsErroredWithTheServerMessageWhenTheUpstreamRejects() {
	batchSize := 20
	service := s.newService(batchSize)
	ctx := context.Background()
	events := givenSomeAnalyticsEvents()

	s.model.EXPECT().GetActivityToSendToAnalytics(ctx, batchSize).Return(events, nil)
	s.upstream.EXPECT().Send(ctx, events).Return(berror.New(upstreams.ErrBadRequest, errors.New("invalid category")))
	s.model.EXPECT().MarkRowsAsErrored(ctx, []string{"1", "2"}, "analytics", "invalid category").Return(nil)

	err := service.SendActivities(ctx)
	s.Require().NoError(err)
}

func (s *AnalyticsServiceTestSuite) TestLeavesRowsEnrichedWhenTheUpstreamFailsTransiently() {
	batchSize := 20
	service := s.newService(batchSize)
	ctx := context.Background()
	events := givenSomeAnalyticsEvents()

	s.model.EXPECT().GetActivityToSendToAnalytics(ctx, batchSize).Return(events, nil)
	s.upstream.EXPECT().Send(ctx, events).Return(errors.New("connection refused"))
	// No status update: rows remain `enriched` so the next run retries them.

	err := service.SendActivities(ctx)
	s.Require().NoError(err)
}

func (s *AnalyticsServiceTestSuite) TestReturnsAnErrorWhenFetchingTheBatchFails() {
	batchSize := 20
	service := s.newService(batchSize)
	ctx := context.Background()

	s.model.EXPECT().GetActivityToSendToAnalytics(ctx, batchSize).Return(nil, errors.New("db down"))

	err := service.SendActivities(ctx)
	s.Require().Error(err)
	s.True(berror.Is(err, analytics.ErrSendActivities))
	s.True(berror.Is(err, analytics.ErrGettingActivitiesToSend))
}

func (s *AnalyticsServiceTestSuite) TestDoesNotFailWhenMarkingRowsAsErroredFails() {
	batchSize := 20
	service := s.newService(batchSize)
	ctx := context.Background()
	events := givenSomeAnalyticsEvents()

	s.model.EXPECT().GetActivityToSendToAnalytics(ctx, batchSize).Return(events, nil)
	s.upstream.EXPECT().Send(ctx, events).Return(berror.New(upstreams.ErrBadRequest, errors.New("invalid category")))
	s.model.EXPECT().MarkRowsAsErrored(ctx, []string{"1", "2"}, "analytics", "invalid category").Return(errors.New("db down"))

	err := service.SendActivities(ctx)
	s.Require().NoError(err)
}

func (s *AnalyticsServiceTestSuite) TestDoesNotFailWhenMarkingRowsAsDoneFails() {
	batchSize := 20
	service := s.newService(batchSize)
	ctx := context.Background()
	events := givenSomeAnalyticsEvents()

	s.model.EXPECT().GetActivityToSendToAnalytics(ctx, batchSize).Return(events, nil)
	s.upstream.EXPECT().Send(ctx, events).Return(nil)
	s.model.EXPECT().MarkRowsAsDone(ctx, []string{"1", "2"}).Return(errors.New("db down"))

	err := service.SendActivities(ctx)
	s.Require().NoError(err)
}
