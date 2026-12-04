package background

import (
	"context"
	"log/slog"
)

type EnrichTaskKey struct{}

type EnrichmentService interface {
	EnrichActivities(ctx context.Context) error
}

type EnrichTask struct {
	logger  *slog.Logger
	service EnrichmentService
}

func NewEnrichTask(logger *slog.Logger, service EnrichmentService) *EnrichTask {
	return &EnrichTask{
		logger:  logger,
		service: service,
	}
}

func (v *EnrichTask) Run(ctx context.Context) error {
	err := v.service.EnrichActivities(ctx)
	if err != nil {
		v.logger.Error("error occurred while enriching activities", "error", err)
	}
	return err
}
