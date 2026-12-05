package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	exitOK    = 0
	exitError = 1
	exitUsage = 2

	activityPath     = "/api/activity"
	requestTimeout   = 30 * time.Second
	maxResponseBytes = 1 << 20 // 1 MiB is more than enough for an import response.
)

type saveActivityResponse struct {
	ImportID  string   `json:"import_id"`
	Error     string   `json:"error"`
	RowErrors []string `json:"row_errors"`
}

// apiError represents a non-2xx response from the activity endpoint.
type apiError struct {
	Status    string
	Message   string
	RowErrors []string
	Body      string
}

func (e *apiError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "activity import failed: %s", e.Status)

	if e.Message != "" {
		fmt.Fprintf(&b, ": %s", e.Message)
	}

	for _, rowError := range e.RowErrors {
		fmt.Fprintf(&b, "\n  - %s", rowError)
	}

	// The API normally returns JSON, but fall back to the raw body when it does
	// not (for example a reverse proxy returning an HTML error page).
	if e.Message == "" && len(e.RowErrors) == 0 && e.Body != "" {
		fmt.Fprintf(&b, ": %s", e.Body)
	}

	return b.String()
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		printUsage(stdout)
		return exitOK
	}

	if len(args) != 2 {
		fmt.Fprintf(stderr, "error: expected 2 arguments (CSV file and service domain), got %d\n\n", len(args))
		printUsage(stderr)
		return exitUsage
	}

	filePath, service := args[0], args[1]

	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()

	client := &http.Client{Timeout: requestTimeout}
	response, err := uploadActivity(ctx, client, service, filePath)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return exitError
	}

	fmt.Fprintln(stdout, response.ImportID)
	if len(response.RowErrors) > 0 {
		fmt.Fprintf(stdout, "Some rows have errors:\n")
		for _, rowError := range response.RowErrors {
			fmt.Fprintf(stdout, "  - %s\n", rowError)
		}

	}
	return exitOK
}

func uploadActivity(ctx context.Context, client *http.Client, service, filePath string) (*saveActivityResponse, error) {
	endpoint, err := activityURL(service)
	if err != nil {
		return nil, err
	}

	file, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("open CSV file: %w", err)
	}
	defer file.Close() //nolint:errcheck

	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("inspect CSV file %q: %w", filePath, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("CSV file %q is not a regular file", filePath)
	}
	if info.Size() == 0 {
		return nil, fmt.Errorf("CSV file %q is empty", filePath)
	}

	query := url.Values{}
	query.Set("file_name", filepath.Base(filePath))

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint+"?"+query.Encode(), file)
	if err != nil {
		return nil, fmt.Errorf("build activity request: %w", err)
	}
	req.ContentLength = info.Size()
	req.Header.Set("Content-Type", "text/csv")
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("call activity API: %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read activity API response: %w", err)
	}
	if len(body) > maxResponseBytes {
		return nil, fmt.Errorf("activity API response exceeds %d bytes", maxResponseBytes)
	}

	var payload saveActivityResponse
	decodeErr := json.Unmarshal(body, &payload)

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		apiErr := &apiError{
			Status: resp.Status,
		}
		if decodeErr == nil {
			apiErr.Message = payload.Error
			apiErr.RowErrors = payload.RowErrors
		} else {
			apiErr.Body = truncate(strings.TrimSpace(string(body)), 512)
		}
		return nil, apiErr
	}

	if decodeErr != nil {
		return nil, fmt.Errorf("decode activity API response: %w", decodeErr)
	}
	if payload.ImportID == "" {
		return nil, errors.New("activity API response did not contain an import ID")
	}

	return &payload, nil
}

// activityURL builds the activity endpoint URL from either a bare host
// ("localhost:4444", "api.example.com") or a full base URL.
func activityURL(service string) (string, error) {
	service = strings.TrimSpace(service)
	if service == "" {
		return "", errors.New("service domain must not be empty")
	}

	if !strings.Contains(service, "://") {
		service = defaultScheme(service) + "://" + service
	}

	u, err := url.Parse(service)
	if err != nil {
		return "", fmt.Errorf("invalid service domain %q: %w", service, err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("invalid service domain %q: scheme must be http or https", service)
	}
	if u.Host == "" {
		return "", fmt.Errorf("invalid service domain %q: host is missing", service)
	}

	u.Path = strings.TrimSuffix(u.Path, "/") + activityPath
	u.RawQuery = ""
	u.Fragment = ""

	return u.String(), nil
}

// defaultScheme keeps local development convenient while defaulting to TLS for
// anything that looks like a real domain.
func defaultScheme(service string) string {
	host := service
	if i := strings.IndexAny(host, "/?#"); i >= 0 {
		host = host[:i]
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")

	switch host {
	case "localhost", "127.0.0.1", "::1":
		return "http"
	default:
		return "https"
	}
}

func truncate(value string, max int) string {
	if len(value) <= max {
		return value
	}
	return value[:max] + "..."
}

func printUsage(w io.Writer) {
	fmt.Fprint(w, `Usage:
  eyesecurity-cli <csv-file> <service-domain>

Uploads a CSV activity file to POST /api/activity and prints the import ID
returned by the service on success. On failure it prints the API error and any
row errors to stderr.

Arguments:
  csv-file         Path to the CSV file to upload.
  service-domain   Service host with optional port, or a full base URL.
                   The scheme defaults to https, or http for localhost.

Exit codes:
  0  import created successfully
  1  file, request, or server error
  2  invalid command-line usage

Examples:
  eyesecurity-cli ./example.csv localhost:4444
  eyesecurity-cli ./example.csv https://api.example.com
`)
}
