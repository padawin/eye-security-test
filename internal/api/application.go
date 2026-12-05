package api

import (
	"context"
	"errors"
	"eyesecurity/internal/response"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"runtime/debug"
	"strings"
	"sync"
	"time"
)

const (
	defaultIdleTimeout    = time.Minute
	defaultReadTimeout    = 5 * time.Second
	defaultWriteTimeout   = 10 * time.Second
	defaultShutdownPeriod = 30 * time.Second
)

type Application struct {
	Logger *slog.Logger

	srv               *http.Server
	shutdownErrorChan chan error
	servicesWaitGroup sync.WaitGroup
	ctx               context.Context
	cancelFunc        context.CancelFunc
}

func NewApplication(ctx context.Context, logger *slog.Logger) *Application {
	ctx, cancelFunc := context.WithCancel(ctx)
	return &Application{
		Logger:     logger,
		ctx:        ctx,
		cancelFunc: cancelFunc,
	}
}

func (app *Application) ServeHTTP(errChan chan error, port int, handler func(app *Application) http.Handler) {
	app.srv = &http.Server{
		Addr:         fmt.Sprintf(":%d", port),
		Handler:      handler(app),
		ErrorLog:     slog.NewLogLogger(app.Logger.Handler(), slog.LevelWarn),
		IdleTimeout:  defaultIdleTimeout,
		ReadTimeout:  defaultReadTimeout,
		WriteTimeout: defaultWriteTimeout,
	}

	app.shutdownErrorChan = make(chan error)

	app.Logger.Info("starting server", slog.Group("server", "addr", app.srv.Addr))

	err := app.srv.ListenAndServe()
	if !errors.Is(err, http.ErrServerClosed) {
		errChan <- err
	}

	err = <-app.shutdownErrorChan
	if err != nil {
		errChan <- err
	}

	close(app.shutdownErrorChan)
	app.Logger.Info("stopped server", slog.Group("server", "addr", app.srv.Addr))
}

func (app *Application) Stop() {
	ctx, cancel := context.WithTimeout(context.Background(), defaultShutdownPeriod)
	defer cancel()
	app.Logger.Info("stop application")
	// Cancel background tasks before waiting for HTTP shutdown so workers stop.
	app.cancelFunc()
	app.shutdownErrorChan <- app.srv.Shutdown(ctx)
}

func (app *Application) WaitShutdown() {
	app.Logger.Info("wait for services to stop")
	app.servicesWaitGroup.Wait()
}

func (app *Application) WithBackgroundTask(enabled bool, taskId any, taskCb BackgroundTaskCb, frequency time.Duration) {
	if !enabled {
		return
	}

	task := NewBackgroundTask(&app.servicesWaitGroup, taskId, taskCb, frequency, app.Logger)
	task.Run(app.ctx)
}

func (app *Application) reportServerError(r *http.Request, err error) {
	var (
		message = "unknown error"
		method  = r.Method
		url     = r.URL.String()
		trace   = string(debug.Stack())
	)
	if err != nil {
		message = err.Error()
	}

	requestAttrs := slog.Group("request", "method", method, "url", url)
	if os.Getenv("DEBUG") != "" {
		app.Logger.Error(message, requestAttrs, "trace", "...")
		trace = strings.ReplaceAll(trace, "\\t", "\t")
		trace = strings.ReplaceAll(trace, "\\n", "\n")
		fmt.Println(trace)
	} else {
		app.Logger.Error(message, requestAttrs, "trace", trace)
	}
}

func (app *Application) errorMessage(w http.ResponseWriter, r *http.Request, status int, message string, headers http.Header) {
	if message == "" {
		message = http.StatusText(status)
	}
	if message == "" {
		message = "Error"
	}
	runes := []rune(message)
	runes[0] = []rune(strings.ToUpper(string(runes[0])))[0]
	message = string(runes)

	err := response.JSONWithHeaders(w, status, map[string]string{"Error": message}, headers)
	if err != nil {
		app.reportServerError(r, err)
		w.WriteHeader(http.StatusInternalServerError)
	}
}

func (app *Application) ServerError(w http.ResponseWriter, r *http.Request, err error) {
	app.reportServerError(r, err)

	var message string
	if os.Getenv("DEBUG") != "" {
		message = err.Error()
	} else {
		message = "The server encountered a problem and could not process your request"
	}
	app.errorMessage(w, r, http.StatusInternalServerError, message, nil)
}

func (app *Application) BadRequest(w http.ResponseWriter, r *http.Request, err error) {
	message := "bad request"
	if err != nil {
		message = err.Error()
	}
	app.errorMessage(w, r, http.StatusBadRequest, message, nil)
}

func (app *Application) ErrorMessage(w http.ResponseWriter, r *http.Request, status int, message string, headers http.Header) {
	app.errorMessage(w, r, status, message, headers)
}
