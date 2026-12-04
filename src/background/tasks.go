package background

import (
	"eyesecurity/internal/api"
	"eyesecurity/src/app"
)

// Errors should be returned before any call of app.WithBackgroundTask, which
// starts the task.
func Tasks(app *api.Application, apiConfig *app.Config, deps app.Dependencies) error {
	err := validateConfig(apiConfig)
	if err != nil {
		return err
	}
	app.Logger.Info("setting background tasks up")
	return nil
}

func validateConfig(apiConfig *app.Config) error {
	return nil
}
