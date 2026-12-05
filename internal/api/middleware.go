package api

import (
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"eyesecurity/internal/response"

	"github.com/tomasen/realip"
)

func (app *Application) RecoverPanic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				var err error
				switch v := rec.(type) {
				case error:
					err = v
				default:
					err = fmt.Errorf("panic: %v", v)
				}
				app.ServerError(w, r, err)
			}
		}()

		next.ServeHTTP(w, r)
	})
}

func (app *Application) LogAccess(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mw := response.NewMetricsResponseWriter(w)
		start := time.Now()
		next.ServeHTTP(mw, r)
		duration := time.Since(start)

		var (
			ip     = realip.FromRequest(r)
			method = r.Method
			url    = r.URL.String()
			proto  = r.Proto
		)

		userAttrs := slog.Group("user", "ip", ip)
		requestAttrs := slog.Group("request", "method", method, "url", url, "proto", proto, "duration", duration)
		responseAttrs := slog.Group("response", "status", mw.StatusCode, "size", mw.BytesCount)

		app.Logger.Info("access", userAttrs, requestAttrs, responseAttrs)
	})
}

func RequireAuthenticatedAPIUser(app *Application, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Placeholder authentication middleware for the API
		// Could use JWT, or some API key for example
		next.ServeHTTP(w, r)
	})
}
