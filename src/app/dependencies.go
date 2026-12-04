package app

import (
	"eyesecurity/src/models"
	"eyesecurity/src/services/activity"
	"log/slog"
)

// Dependencies holds the shared application graph. It is built once per
// process and injected into the HTTP and background entrypoints.
type Dependencies struct {
	DB              *models.DB
	ActivityService *activity.Service
}

type Options struct {
	Config *Config
	DB     *models.DB
	Logger *slog.Logger
}

func BuildDependencies(options Options) Dependencies {
	activityService := activity.NewService(options.DB)

	return Dependencies{
		DB:              options.DB,
		ActivityService: activityService,
	}
}
