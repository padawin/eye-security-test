package analytics

// mockable analytics.go

import (
	"context"
	"errors"
	"eyesecurity/internal/berror"
	"eyesecurity/src/entities"
	"eyesecurity/src/upstreams"
	"fmt"
	"log/slog"
)

const errSourceAnalytics = "analytics"

var (
	ErrSendActivities          = errors.New("sending activity rows to analytics")
	ErrGettingActivitiesToSend = errors.New("getting activity rows to send to analytics")
)

type AnalyticsModel interface {
	GetActivityToSendToAnalytics(ctx context.Context, batchSize int) ([]entities.AnalyticsEvent, error)
	MarkRowsAsDone(ctx context.Context, identifiers []string) error
	MarkRowsAsErrored(ctx context.Context, identifiers []string, errorSource, errorMessage string) error
}

type AnalyticsUpstream interface {
	Send(ctx context.Context, events []entities.AnalyticsEvent) error
}

type Service struct {
	logger    *slog.Logger
	batchSize int
	model     AnalyticsModel
	upstream  AnalyticsUpstream
}

func NewService(logger *slog.Logger, analyticsUpstream AnalyticsUpstream, analyticsModel AnalyticsModel, batchSize int) *Service {
	return &Service{
		logger:    logger,
		batchSize: batchSize,
		model:     analyticsModel,
		upstream:  analyticsUpstream,
	}
}

// SendActivities fetches batchSize enriched activity rows, sends them to the
// Analytics Service in a single request and updates their delivery status.
// A permanent rejection (bad request) marks the batch as errored. Transient
// failures leave rows as `enriched` so the next run retries them; delivery is
// therefore at-least-once and consumers must be idempotent on event id.
func (s *Service) SendActivities(ctx context.Context) error {
	events, err := s.model.GetActivityToSendToAnalytics(ctx, s.batchSize)
	if err != nil {
		s.logger.Error("Failed fetching activity rows to send to analytics", "error", err.Error())
		return berror.New(ErrSendActivities, ErrGettingActivitiesToSend, err)
	}

	if len(events) == 0 {
		return nil
	}

	identifiers := identifiers(events)
	s.logger.Debug(fmt.Sprintf("Send %d activity rows to analytics", len(events)))
	if err := s.upstream.Send(ctx, events); err != nil {
		s.logger.Error("Failed sending activity rows to analytics", "error", err.Error())
		// Only mark rows as errored for input/business rejections. Network
		// failures and 5xx responses are transient: keep rows `enriched` so the
		// next run retries them.
		if berror.Is(err, upstreams.ErrBadRequest) {
			if err := s.model.MarkRowsAsErrored(ctx, identifiers, errSourceAnalytics, errorMessage(err)); err != nil {
				s.logger.Error("Failed marking activity rows as errored", "error", err.Error())
			}
		}
		return nil
	}

	if err := s.model.MarkRowsAsDone(ctx, identifiers); err != nil {
		// The rows stay `enriched`, so the next run sends the batch again.
		// Delivery is at-least-once; log and let the task continue.
		s.logger.Error("Failed marking activity rows as done", "error", err.Error())
	}

	return nil
}

func identifiers(events []entities.AnalyticsEvent) []string {
	ids := make([]string, 0, len(events))
	for _, event := range events {
		ids = append(ids, event.RowIdentifier)
	}
	return ids
}

// errorMessage returns the deepest cause, which for upstream errors is the
// message returned by the server.
func errorMessage(err error) string {
	if cause := berror.Cause(err); cause != nil {
		return cause.Error()
	}
	return err.Error()
}
