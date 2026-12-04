package handlers

import (
	"eyesecurity/internal/api"
	"eyesecurity/src/app"
	apihandlers "eyesecurity/src/handlers/api"
	"net/http"
)

func Routes(config *app.Config, deps app.Dependencies) func(app *api.Application) http.Handler {
	return func(app *api.Application) http.Handler {
		root := http.NewServeMux()
		apiMux := http.NewServeMux()

		activityService := deps.ActivityService

		// API
		apiMux.Handle("POST /api/activity", apihandlers.SaveActivity(app, config, activityService))

		// Rule #7: Authentication/Authorization of the API is out of scope, This line is to wrap an hypothetical
		// authentication middleware
		root.Handle("/api/", api.RequireAuthenticatedAPIUser(app, apiMux))

		return app.LogAccess(app.RecoverPanic(root))
	}
}
