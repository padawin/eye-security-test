package background

import (
	"context"
	"log/slog"
)

type AnalyticsTaskKey struct{}

type AnalyticsService interface {
	SendActivities(ctx context.Context) error
}

type AnalyticsTask struct {
	logger  *slog.Logger
	service AnalyticsService
}

func NewAnalyticsTask(logger *slog.Logger, service AnalyticsService) *AnalyticsTask {
	return &AnalyticsTask{
		logger:  logger,
		service: service,
	}
}

func (t *AnalyticsTask) Run(ctx context.Context) error {
	err := t.service.SendActivities(ctx)
	if err != nil {
		t.logger.Error("error occurred while sending activities to analytics", "error", err)
	}
	return err
}
