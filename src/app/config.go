package app

import "time"

type Config struct {
	BaseURL  string `json:"base_url"`
	HTTPPort int    `json:"http_port"`
	DB       struct {
		Dsn         string `json:"dsn"`
		Automigrate bool   `json:"automigrate"`
	} `json:"db"`
	Import struct {
		FieldSeparator string `json:"field_separator"`
	} `json:"import"`
	Tasks struct {
		Enrichment struct {
			Enabled   bool          `json:"enabled"`
			Interval  time.Duration `json:"interval"`
			BatchSize int           `json:"batch_size"`
		} `json:"enrichment"`
		Analytics struct {
			Enabled   bool          `json:"enabled"`
			Interval  time.Duration `json:"interval"`
			BatchSize int           `json:"batch_size"`
		} `json:"analytics"`
	} `json:"tasks"`
	Upstreams struct {
		Enrichment struct {
			UserAgent     string  `json:"user_agent"`
			BaseURL       string  `json:"base_url"`
			MaxRetries    int     `json:"max_retries"`
			BackoffFactor float64 `json:"backoff_factor"`
			Authorization string  `json:"authorization"`
		} `json:"enrichment"`
		Analytics struct {
			UserAgent     string  `json:"user_agent"`
			BaseURL       string  `json:"base_url"`
			MaxRetries    int     `json:"max_retries"`
			BackoffFactor float64 `json:"backoff_factor"`
			Authorization string  `json:"authorization"`
			RateLimiter   struct {
				RPS   float64 `json:"rps"`
				Burst int     `json:"burst"`
			} `json:"rate_limiter"`
		} `json:"analytics"`
	} `json:"upstreams"`
}
