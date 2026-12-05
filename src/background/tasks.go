package background

import (
	"eyesecurity/internal/api"
	"eyesecurity/src/app"
	"time"
)

// Errors should be returned before any call of app.WithBackgroundTask, which
// starts the task.
func Tasks(app *api.Application, apiConfig *app.Config, deps app.Dependencies) error {
	err := validateConfig(apiConfig)
	if err != nil {
		return err
	}
	app.Logger.Info("setting background tasks up")
	app.WithBackgroundTask(
		apiConfig.Tasks.Enrichment.Enabled,
		EnrichTaskKey{},
		NewEnrichTask(app.Logger, deps.EnrichmentService).Run,
		time.Second*apiConfig.Tasks.Enrichment.Interval,
	)
	app.WithBackgroundTask(
		apiConfig.Tasks.Analytics.Enabled,
		AnalyticsTaskKey{},
		NewAnalyticsTask(app.Logger, deps.AnalyticsService).Run,
		time.Second*apiConfig.Tasks.Analytics.Interval,
	)
	return nil
}

func validateConfig(apiConfig *app.Config) error {
	return nil
}
