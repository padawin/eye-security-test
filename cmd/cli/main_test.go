package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/suite"
)

const validCSV = "id;asset_name;ip;created_utc;source;category\n" +
	"1;server_horizon;102.145.229.227;27/02/2024 00:00;pxtrpf;phishing\n"

type CLITestSuite struct {
	suite.Suite
}

func TestCLITestSuite(t *testing.T) {
	t.Parallel()
	suite.Run(t, new(CLITestSuite))
}

func (s *CLITestSuite) writeFile(name, content string) string {
	s.T().Helper()

	path := filepath.Join(s.T().TempDir(), name)
	err := os.WriteFile(path, []byte(content), 0o600)
	s.Require().NoError(err)

	return path
}

func (s *CLITestSuite) TestRunSuccess() {
	var (
		gotMethod        string
		gotPath          string
		gotFileName      string
		gotBody          string
		gotContentType   string
		gotAcceptHeader  string
		gotContentLength int64
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotFileName = r.URL.Query().Get("file_name")
		gotContentType = r.Header.Get("Content-Type")
		gotAcceptHeader = r.Header.Get("Accept")
		gotContentLength = r.ContentLength

		body, err := io.ReadAll(r.Body)
		if err != nil {
			s.Errorf(err, "read request body")
		}
		gotBody = string(body)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"import_id":"0f8fad5b-d9cb-469f-a165-70867728950e"}`))
	}))
	defer server.Close()

	filePath := s.writeFile("activities.csv", validCSV)

	var stdout, stderr strings.Builder
	code := run([]string{filePath, server.URL}, &stdout, &stderr)

	s.Equal(exitOK, code)
	s.Equal("0f8fad5b-d9cb-469f-a165-70867728950e\n", stdout.String())
	s.Empty(stderr.String())
	s.Equal(http.MethodPost, gotMethod)
	s.Equal(activityPath, gotPath)
	s.Equal("activities.csv", gotFileName)
	s.Equal(validCSV, gotBody)
	s.Equal("text/csv", gotContentType)
	s.Equal("application/json", gotAcceptHeader)
	s.Equal(int64(len(validCSV)), gotContentLength)
}

func (s *CLITestSuite) TestRunDisplaysServerErrors() {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"some rows are invalid","row_errors":["Line 1: exactly 6 columns are expected","Line 2: \"nope\" is not a valid IP address"]}`))
	}))
	defer server.Close()

	filePath := s.writeFile("activities.csv", validCSV)

	var stdout, stderr strings.Builder
	code := run([]string{filePath, server.URL}, &stdout, &stderr)

	s.Equal(exitError, code)
	s.Empty(stdout.String())

	for _, want := range []string{
		"400 Bad Request",
		"some rows are invalid",
		"Line 1: exactly 6 columns are expected",
		`Line 2: "nope" is not a valid IP address`,
	} {
		s.Contains(stderr.String(), want)
	}
}

func (s *CLITestSuite) TestRunFallsBackToRawErrorBody() {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("bad gateway\n"))
	}))
	defer server.Close()

	filePath := s.writeFile("activities.csv", validCSV)

	var stdout, stderr strings.Builder
	code := run([]string{filePath, server.URL}, &stdout, &stderr)

	s.Equal(exitError, code)
	s.Contains(stderr.String(), "502 Bad Gateway: bad gateway")
}

func (s *CLITestSuite) TestRunRejectsMalformedSuccessResponse() {
	tests := []struct {
		name      string
		body      string
		wantError string
	}{
		{
			name:      "invalid JSON",
			body:      `{not-json`,
			wantError: "decode activity API response",
		},
		{
			name:      "missing import id",
			body:      `{"row_errors":["unexpected"]}`,
			wantError: "did not contain an import ID",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer server.Close()

			filePath := s.writeFile("activities.csv", validCSV)

			var stdout, stderr strings.Builder
			code := run([]string{filePath, server.URL}, &stdout, &stderr)

			s.Equal(exitError, code)
			s.Contains(stderr.String(), tt.wantError)
		})
	}
}

func (s *CLITestSuite) TestRunRejectsInvalidLocalFiles() {
	dir := s.T().TempDir()
	emptyFile := filepath.Join(dir, "empty.csv")
	err := os.WriteFile(emptyFile, nil, 0o600)
	s.Require().NoError(err)

	tests := []struct {
		name      string
		filePath  string
		wantError string
	}{
		{
			name:      "missing file",
			filePath:  filepath.Join(dir, "missing.csv"),
			wantError: "open CSV file",
		},
		{
			name:      "empty file",
			filePath:  emptyFile,
			wantError: "is empty",
		},
		{
			name:      "directory",
			filePath:  dir,
			wantError: "is not a regular file",
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			var stdout, stderr strings.Builder
			// The local checks must fail before any request is attempted.
			code := run([]string{tt.filePath, "127.0.0.1:1"}, &stdout, &stderr)

			s.Equal(exitError, code)
			s.Contains(stderr.String(), tt.wantError)
		})
	}
}

func (s *CLITestSuite) TestRunUsage() {
	s.Run("no arguments", func() {
		var stdout, stderr strings.Builder
		code := run(nil, &stdout, &stderr)

		s.Equal(exitUsage, code)
		s.Contains(stderr.String(), "Usage:")
	})

	s.Run("one argument", func() {
		var stdout, stderr strings.Builder
		code := run([]string{"activities.csv"}, &stdout, &stderr)

		s.Equal(exitUsage, code)
	})

	s.Run("help", func() {
		var stdout, stderr strings.Builder
		code := run([]string{"--help"}, &stdout, &stderr)

		s.Equal(exitOK, code)
		s.Contains(stdout.String(), "Usage:")
		s.Empty(stderr.String())
	})
}

func (s *CLITestSuite) TestActivityURL() {
	tests := []struct {
		name    string
		service string
		want    string
		wantErr bool
	}{
		{
			name:    "localhost without scheme uses http",
			service: "localhost:4444",
			want:    "http://localhost:4444/api/activity",
		},
		{
			name:    "loopback IPv4 without scheme uses http",
			service: "127.0.0.1:8080/",
			want:    "http://127.0.0.1:8080/api/activity",
		},
		{
			name:    "public host without scheme uses https",
			service: "api.example.com",
			want:    "https://api.example.com/api/activity",
		},
		{
			name:    "explicit scheme and base path are preserved",
			service: "http://example.com/base/",
			want:    "http://example.com/base/api/activity",
		},
		{
			name:    "query and fragment are dropped",
			service: "https://example.com?token=secret#fragment",
			want:    "https://example.com/api/activity",
		},
		{
			name:    "empty service",
			service: " ",
			wantErr: true,
		},
		{
			name:    "unsupported scheme",
			service: "ftp://example.com",
			wantErr: true,
		},
		{
			name:    "missing host",
			service: "https://",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			got, err := activityURL(tt.service)
			if tt.wantErr {
				s.Require().Error(err)
				return
			}

			s.Require().NoError(err)
			s.Equal(tt.want, got)
		})
	}
}
