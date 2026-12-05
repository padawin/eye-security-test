package main

import (
	"context"
	"eyesecurity/src/app"
	"eyesecurity/src/background"
	"eyesecurity/src/handlers"
	"eyesecurity/src/models"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"

	"eyesecurity/internal/api"
	"eyesecurity/internal/bhttp"
	"eyesecurity/internal/database"
	"eyesecurity/internal/env"
	"eyesecurity/internal/version"

	"github.com/ilyakaznacheev/cleanenv"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))

	err := run(logger)
	if err != nil {
		trace := string(debug.Stack())
		logger.Error(err.Error(), "trace", trace)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := newConfig()
	if err != nil {
		return err
	}

	errChan := make(chan error, 1)

	appStop, err := RunApp(errChan, logger, cfg)
	if err != nil {
		return err
	}

	err = WaitForQuitOrError(logger, nil, errChan)

	close(errChan)
	appStop()

	return err
}

func buildDB(cfg *app.Config) (database.DB, error) {
	return database.New(cfg.DB.Dsn, cfg.DB.Automigrate)
}

func newConfig() (*app.Config, error) {
	configPath := env.GetString("EYESECURITY_CONFIG_FILE", "")
	cfg := &app.Config{}
	err := cleanenv.ReadConfig(configPath, cfg)
	if err != nil {
		return nil, err
	}

	if len(cfg.Import.FieldSeparator) != 1 {
		return nil, fmt.Errorf("invalid config field import.field_separator: %s, expected single character string", cfg.Import.FieldSeparator)
	}

	if cfg.Tasks.Enrichment.Enabled {
		if cfg.Tasks.Enrichment.Interval <= 0 {
			return nil, fmt.Errorf("invalid config field tasks.enrichment.interval: %d, expected a positive duration", cfg.Tasks.Enrichment.Interval)
		}
		if cfg.Tasks.Enrichment.BatchSize <= 0 {
			return nil, fmt.Errorf("invalid config field tasks.enrichment.batch_size: %d, expected a positive integer", cfg.Tasks.Enrichment.BatchSize)
		}
	}

	if cfg.Tasks.Analytics.Enabled {
		if cfg.Tasks.Analytics.Interval <= 0 {
			return nil, fmt.Errorf("invalid config field tasks.analytics.interval: %d, expected a positive duration", cfg.Tasks.Analytics.Interval)
		}
		// OpenAPI Constraint: The Analytics Service rejects requests carrying more than 20 items.
		if cfg.Tasks.Analytics.BatchSize <= 0 || cfg.Tasks.Analytics.BatchSize > 20 {
			return nil, fmt.Errorf("invalid config field tasks.analytics.batch_size: %d, expected an integer between 1 and 20", cfg.Tasks.Analytics.BatchSize)
		}
		if cfg.Upstreams.Analytics.RateLimiter.RPS <= 0 || cfg.Upstreams.Analytics.RateLimiter.Burst <= 0 {
			return nil, fmt.Errorf(
				"invalid config fields upstreams.analytics.rate_limiter: rps=%v burst=%d, expected positive values",
				cfg.Upstreams.Analytics.RateLimiter.RPS,
				cfg.Upstreams.Analytics.RateLimiter.Burst,
			)
		}
	}

	return cfg, nil
}

func RunApp(errChan chan error, logger *slog.Logger, cfg *app.Config) (func(), error) {
	if os.Getenv("DEBUG") != "" {
		logger.Warn("Application is starting in debug mode")
	}
	dbImpl, err := buildDB(cfg)
	if err != nil {
		return nil, err
	}
	db := models.New(dbImpl)

	enrichmentServiceClient := newEnrichmentServiceClient(logger, cfg)
	analyticsServiceClient := newAnalyticsServiceClient(logger, cfg)

	application := api.NewApplication(context.Background(), logger)
	deps := app.BuildDependencies(app.Options{
		Config:                  cfg,
		DB:                      db,
		Logger:                  logger,
		EnrichmentServiceClient: enrichmentServiceClient,
		AnalyticsServiceClient:  analyticsServiceClient,
	})
	err = background.Tasks(application, cfg, deps)
	if err != nil {
		db.Close()
		return nil, err
	}

	go application.ServeHTTP(errChan, cfg.HTTPPort, handlers.Routes(cfg, deps))
	return func() {
		defer db.Close()
		application.Stop()
		application.WaitShutdown()
		application.Logger.Info("everything is properly stopped")
	}, nil
}

func newEnrichmentServiceClient(logger *slog.Logger, cfg *app.Config) *bhttp.ClientImpl {
	userAgent := cfg.Upstreams.Enrichment.UserAgent
	if userAgent == "" {
		userAgent = defaultUserAgent()
	}
	httpConfig := bhttp.NewDefaultConfig(userAgent)

	httpConfig.Retry.MaxRetries = cfg.Upstreams.Enrichment.MaxRetries
	httpConfig.Retry.BackoffFactor = cfg.Upstreams.Enrichment.BackoffFactor
	return bhttp.NewClient(
		logger, httpConfig,
		bhttp.NewPooledClient(httpConfig),
		bhttp.WithRetry(httpConfig),
	)
}

func newAnalyticsServiceClient(logger *slog.Logger, cfg *app.Config) *bhttp.ClientImpl {
	userAgent := cfg.Upstreams.Analytics.UserAgent
	if userAgent == "" {
		userAgent = defaultUserAgent()
	}
	httpConfig := bhttp.NewDefaultConfig(userAgent)

	httpConfig.Retry.MaxRetries = cfg.Upstreams.Analytics.MaxRetries
	httpConfig.Retry.BackoffFactor = cfg.Upstreams.Analytics.BackoffFactor
	httpConfig.RateLimiter.RPS = cfg.Upstreams.Analytics.RateLimiter.RPS
	httpConfig.RateLimiter.Burst = cfg.Upstreams.Analytics.RateLimiter.Burst

	// Rate limiting is applied inside the retry loop so every retry attempt
	// also waits for a slot in the limiter.
	return bhttp.NewClient(
		logger, httpConfig,
		bhttp.NewPooledClient(httpConfig),
		bhttp.WithRateLimiting(httpConfig),
		bhttp.WithRetry(httpConfig),
	)
}

func defaultUserAgent() string {
	return fmt.Sprintf("eyesecurity/%s", version.Get())
}

func WaitForQuitOrError(logger *slog.Logger, quitChan chan bool, errChan chan error) error {
	sigChan := make(chan os.Signal, 1)
	defer close(sigChan)
	signal.Notify(sigChan, syscall.SIGTERM, syscall.SIGINT)
	for {
		select {
		case err := <-errChan:
			logger.Error("An error occurred")
			return err
		case <-quitChan:
			logger.Info("Received quit request")
			return nil
		case sig := <-sigChan:
			logger.Info("Received signal", "signal", sig)
			return nil
		}
	}
}
