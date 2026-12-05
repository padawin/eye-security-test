package app

import (
	"eyesecurity/internal/bhttp"
	"eyesecurity/src/models"
	"eyesecurity/src/services/activity"
	"eyesecurity/src/services/analytics"
	"eyesecurity/src/services/enrichment"
	analyticsupstream "eyesecurity/src/upstreams/analytics"
	enrichmentupstream "eyesecurity/src/upstreams/enrichment"
	"log/slog"
)

// Dependencies holds the shared application graph. It is built once per
// process and injected into the HTTP and background entrypoints.
type Dependencies struct {
	DB                *models.DB
	ActivityService   *activity.Service
	EnrichmentService *enrichment.Service
	AnalyticsService  *analytics.Service
}

type Options struct {
	Config                  *Config
	DB                      *models.DB
	Logger                  *slog.Logger
	EnrichmentServiceClient bhttp.Client
	AnalyticsServiceClient  bhttp.Client
}

func BuildDependencies(options Options) Dependencies {
	enrichmentUpstream := enrichmentupstream.NewUpstream(
		options.EnrichmentServiceClient,
		options.Config.Upstreams.Enrichment.BaseURL,
		options.Config.Upstreams.Enrichment.Authorization,
		options.Logger,
	)
	analyticsUpstream := analyticsupstream.NewUpstream(
		options.AnalyticsServiceClient,
		options.Config.Upstreams.Analytics.BaseURL,
		options.Config.Upstreams.Analytics.Authorization,
		options.Logger,
	)
	activityService := activity.NewService(options.DB)
	enrichmentService := enrichment.NewService(
		options.Logger,
		enrichmentUpstream,
		options.DB,
		options.Config.Tasks.Enrichment.BatchSize,
	)
	analyticsService := analytics.NewService(
		options.Logger,
		analyticsUpstream,
		options.DB,
		options.Config.Tasks.Analytics.BatchSize,
	)

	return Dependencies{
		DB:                options.DB,
		ActivityService:   activityService,
		EnrichmentService: enrichmentService,
		AnalyticsService:  analyticsService,
	}
}
