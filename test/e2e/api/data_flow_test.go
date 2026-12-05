package api_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"eyesecurity/internal/api"
	"eyesecurity/internal/bhttp"
	"eyesecurity/internal/database"
	"eyesecurity/internal/test/server"
	"eyesecurity/src/app"
	"eyesecurity/src/background"
	"eyesecurity/src/entities"
	"eyesecurity/src/handlers"
	"eyesecurity/src/models"
	"eyesecurity/test"
	"fmt"
	"log/slog"
	"math/rand"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/suite"
)

// upstreamAuthorization is the value configured for both upstreams. The mock
// servers assert it is present so the suite also covers that credentials are
// propagated to the enrichment and analytics services.
const upstreamAuthorization = "eye-am-hiring"

// FullDataFlowTestSuite covers the complete pipeline:
//
//	CSV -> POST /api/activity -> database
//	    -> enrichment background task -> Enrichment Service
//	    -> analytics background task  -> Analytics Service
//
// The Enrichment and Analytics services are replaced by real local HTTP
// servers (created with server.CreateHTTPServer) so the production HTTP clients,
// retry middleware and payload encoding are exercised end-to-end.
//
// The background tasks are invoked once per "tick" rather than through the
// scheduler. This runs the exact same task/service code path while keeping the
// test deterministic: there is no interval waiting and no race with the test
// assertions. Scheduler behaviour itself is not business logic and is already
// covered by the smaller units.
type FullDataFlowTestSuite struct {
	server.HTTPSuite

	logger *slog.Logger
	deps   app.Dependencies

	enrichmentMock *enrichmentMock
	analyticsMock  *analyticsMock

	// The background tasks query the whole activity table. To keep assertions
	// exact while other suites mutate the shared test database in parallel, this
	// suite migrates and uses its own Postgres schema.
	schemaName    string
	isolatedDB    database.DB
	adminConn     *sqlx.DB
	stopAPIServer func()

	stopEnrichmentServer func()
	stopAnalyticsServer  func()
}

func TestFullDataFlowTestSuite(t *testing.T) {
	t.Parallel()
	suite.Run(t, new(FullDataFlowTestSuite))
}

func (s *FullDataFlowTestSuite) SetupSuite() {
	s.logger = slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))

	s.enrichmentMock = newEnrichmentMock()
	s.enrichmentMock.baseURL, s.stopEnrichmentServer = startMockServer(s.enrichmentMock.handler())

	s.analyticsMock = newAnalyticsMock()
	s.analyticsMock.baseURL, s.stopAnalyticsServer = startMockServer(s.analyticsMock.handler())

	s.setupIsolatedDatabase()
	s.deps = s.buildDependencies()
	s.startAPIServer()
}

func (s *FullDataFlowTestSuite) SetupTest() {
	s.enrichmentMock.reset()
	s.analyticsMock.reset()
}

func (s *FullDataFlowTestSuite) TearDownSuite() {
	if s.stopEnrichmentServer != nil {
		s.stopEnrichmentServer()
	}
	if s.stopAnalyticsServer != nil {
		s.stopAnalyticsServer()
	}
	if s.stopAPIServer != nil {
		s.stopAPIServer()
	}
	if s.isolatedDB != nil {
		s.Require().NoError(s.isolatedDB.Close())
	}
	if s.adminConn != nil {
		if s.schemaName != "" {
			_, err := s.adminConn.Exec(`DROP SCHEMA IF EXISTS ` + s.schemaName + ` CASCADE`)
			s.Require().NoError(err)
		}
		s.Require().NoError(s.adminConn.Close())
	}
}

// setupIsolatedDatabase creates a throw-away schema, runs the real migrations in
// it, and wires it into the embedded HTTPSuite so CallEndpoint and the DB
// helpers use the isolated database.
func (s *FullDataFlowTestSuite) setupIsolatedDatabase() {
	s.schemaName = fmt.Sprintf("e2e_data_flow_%d_%d", time.Now().UnixNano(), rand.Intn(1_000_000))

	adminConn, err := sqlx.Connect("postgres", "postgres://"+test.DbDsn)
	s.Require().NoError(err)
	s.adminConn = adminConn

	_, err = adminConn.Exec(`CREATE SCHEMA ` + s.schemaName)
	s.Require().NoError(err)

	isolated, err := database.New(test.DbDsn+"&search_path="+s.schemaName, true)
	s.Require().NoError(err)
	s.isolatedDB = isolated

	s.HTTPSuite.Suite.DB = isolated
	s.HTTPSuite.DB = models.New(isolated)
}

func (s *FullDataFlowTestSuite) startAPIServer() {
	cfg := &app.Config{}
	cfg.Import.FieldSeparator = "\t"

	application := api.NewApplication(context.Background(), s.logger)
	ready := make(chan struct{})
	s.stopAPIServer = server.CreateHTTPServer(
		func(port int) {
			s.HTTPPort = port
			cfg.HTTPPort = port
			close(ready)
		},
		handlers.Routes(cfg, s.deps)(application),
	)
	<-ready
}

func (s *FullDataFlowTestSuite) TestActivityIsEnrichedThenSentToAnalytics() {
	rows := givenActivityRows()
	s.uploadActivity(rows)

	for _, row := range rows {
		s.Equal("created", s.activityStatus(row.identifier()))
	}
	s.Empty(s.analyticsMock.calls(), "analytics must not be called before enrichment")

	s.runEnrichmentTask()

	for _, row := range rows {
		s.expectActivityStatus(row.identifier(), "enriched")
		s.expectEnrichedRow(row)
	}
	s.expectEnrichmentCalls(rows)

	s.runAnalyticsTask()

	for _, row := range rows {
		s.expectActivityStatus(row.identifier(), "done")
	}
	s.expectAnalyticsCalls(rows)
}

func (s *FullDataFlowTestSuite) TestEnrichmentTransientFailureIsRetriedBeforeAnalytics() {
	rows := givenActivityRows()
	s.uploadActivity(rows)

	// Every enrichment call of the first tick fails with a 5xx. This is the
	// "intermittent Enrichment Service issue" from the task specification.
	s.enrichmentMock.failNext(len(rows))

	s.runEnrichmentTask()

	for _, row := range rows {
		// Transient failures must leave the row retryable, not errored.
		s.expectActivityStatus(row.identifier(), "created")
		s.False(s.activityEnrichedRow(row.identifier()).Valid)
	}
	s.Empty(s.analyticsMock.calls(), "analytics must not receive unenriched rows")

	s.runEnrichmentTask()
	for _, row := range rows {
		s.expectActivityStatus(row.identifier(), "enriched")
	}
	// One failed attempt and one successful attempt per row.
	s.Require().Len(s.enrichmentMock.calls(), len(rows)*2)
	s.expectEnrichmentCalls(rows)

	s.runAnalyticsTask()
	for _, row := range rows {
		s.expectActivityStatus(row.identifier(), "done")
	}
	s.expectAnalyticsCalls(rows)
}

func (s *FullDataFlowTestSuite) TestAnalyticsTransientFailureLeavesRowsForTheNextTick() {
	rows := givenActivityRows()
	s.uploadActivity(rows)
	s.runEnrichmentTask()

	s.analyticsMock.failNext(1)

	s.runAnalyticsTask()

	for _, row := range rows {
		// A transient analytics failure keeps the rows enriched; delivery is
		// at-least-once and the next tick retries the same batch.
		s.expectActivityStatus(row.identifier(), "enriched")
	}

	s.runAnalyticsTask()
	for _, row := range rows {
		s.expectActivityStatus(row.identifier(), "done")
	}

	calls := s.analyticsMock.calls()
	s.Require().Len(calls, 2)
	s.False(calls[0].Succeeded)
	s.True(calls[1].Succeeded)
	s.expectEvents(calls[1].Events, rows)
}

func (s *FullDataFlowTestSuite) TestAnalyticsSendsAtMostTwentyEventsPerRequest() {
	rows := givenActivityRowsWithCount(25)
	s.uploadActivity(rows)
	s.runEnrichmentTask()

	for _, row := range rows {
		s.expectActivityStatus(row.identifier(), "enriched")
	}

	s.runAnalyticsTask()

	// The analytics task batch size mirrors the upstream limit of 20 items.
	done := 0
	for _, row := range rows {
		if s.activityStatus(row.identifier()) == "done" {
			done++
		}
	}
	s.Equal(20, done)

	s.runAnalyticsTask()
	for _, row := range rows {
		s.expectActivityStatus(row.identifier(), "done")
	}

	calls := s.analyticsMock.calls()
	s.Require().Len(calls, 2)
	s.Len(calls[0].Events, 20)
	s.Len(calls[1].Events, 5)
}

// buildDependencies builds the production dependency graph against the mock
// servers, using the same HTTP clients as cmd/service does.
func (s *FullDataFlowTestSuite) buildDependencies() app.Dependencies {
	enrichmentConfig := bhttp.NewDefaultConfig("eyesecurity-e2e")
	// No retries at this layer: retries are covered by unit tests, and here we
	// want to observe the task/service retry semantics between ticks.
	enrichmentConfig.Retry.MaxRetries = 0
	enrichmentConfig.Retry.BackoffFactor = 1

	analyticsConfig := bhttp.NewDefaultConfig("eyesecurity-e2e")
	analyticsConfig.Retry.MaxRetries = 0
	analyticsConfig.Retry.BackoffFactor = 1
	// The mock does not enforce the upstream's 1 request / 10 seconds budget.
	// A fast limiter keeps the suite quick; the limiter itself is unit-tested.
	analyticsConfig.RateLimiter.RPS = 1000
	analyticsConfig.RateLimiter.Burst = 100

	cfg := &app.Config{}
	cfg.Tasks.Enrichment.BatchSize = 100
	cfg.Tasks.Analytics.BatchSize = 20

	cfg.Upstreams.Enrichment.BaseURL = s.enrichmentMock.baseURL
	cfg.Upstreams.Enrichment.Authorization = upstreamAuthorization
	cfg.Upstreams.Analytics.BaseURL = s.analyticsMock.baseURL
	cfg.Upstreams.Analytics.Authorization = upstreamAuthorization

	enrichmentClient := bhttp.NewClient(
		s.logger,
		enrichmentConfig,
		bhttp.NewPooledClient(enrichmentConfig),
		bhttp.WithRetry(enrichmentConfig),
	)
	analyticsClient := bhttp.NewClient(
		s.logger,
		analyticsConfig,
		bhttp.NewPooledClient(analyticsConfig),
		bhttp.WithRateLimiting(analyticsConfig),
		bhttp.WithRetry(analyticsConfig),
	)

	return app.BuildDependencies(app.Options{
		Config:                  cfg,
		DB:                      s.DB,
		Logger:                  s.logger,
		EnrichmentServiceClient: enrichmentClient,
		AnalyticsServiceClient:  analyticsClient,
	})
}

func (s *FullDataFlowTestSuite) uploadActivity(rows []activityFixture) {
	identifiers := make([]string, 0, len(rows))
	for _, row := range rows {
		identifiers = append(identifiers, row.identifier())
	}

	// The schema is isolated, but deleting known identifiers first makes the
	// test safe to re-run after a crashed run and keeps the intent explicit.
	s.deleteActivityRows(identifiers...)
	s.T().Cleanup(func() {
		s.deleteActivityRows(identifiers...)
	})

	statusCode, response, err := s.CallEndpoint(
		"/api/activity?file_name=example.csv",
		http.MethodPost,
		server.WithBody(activityCSV(rows)),
	)
	s.Require().NoError(err)
	s.Require().Equal(http.StatusCreated, statusCode, "response: %s", response)

	var body uploadActivityResponse
	s.Require().NoError(json.Unmarshal(response, &body))
	s.NotEmpty(body.ImportID)
	s.Empty(body.RowErrors)
}

func (s *FullDataFlowTestSuite) runEnrichmentTask() {
	task := background.NewEnrichTask(s.logger, s.deps.EnrichmentService)
	s.Require().NoError(task.Run(context.Background()))
}

func (s *FullDataFlowTestSuite) runAnalyticsTask() {
	task := background.NewAnalyticsTask(s.logger, s.deps.AnalyticsService)
	s.Require().NoError(task.Run(context.Background()))
}

func (s *FullDataFlowTestSuite) expectEnrichedRow(row activityFixture) {
	enriched := s.activityEnrichedRow(row.identifier())
	s.Require().True(enriched.Valid, "row %s has no enriched data", row.identifier())

	parsed, err := entities.ParseEnrichedActivityRow(enriched.String)
	s.Require().NoError(err)
	s.Equal(mockASN(row.ID), parsed.ASN)
	s.Equal(mockMitreCategory(row.Category), parsed.Category)
	s.Equal(mockCorrelationID(row.ID), parsed.CorrelationID)
}

func (s *FullDataFlowTestSuite) expectEnrichmentCalls(rows []activityFixture) {
	calls := s.enrichmentMock.calls()
	byID := make(map[int]enrichmentCall, len(calls))
	for _, call := range calls {
		if !call.Succeeded {
			continue
		}
		byID[call.Request.ID] = call
	}
	s.Require().Len(byID, len(rows))

	for _, row := range rows {
		call, ok := byID[row.ID]
		s.Require().True(ok, "missing enrichment call for row %s", row.identifier())
		s.Equal(upstreamAuthorization, call.Authorization)
		s.Equal(row.AssetName, call.Request.Asset)
		s.Equal(row.IP, call.Request.IP)
		s.Equal(row.Category, call.Request.Category)
	}
}

func (s *FullDataFlowTestSuite) expectAnalyticsCalls(rows []activityFixture) {
	calls := s.analyticsMock.calls()
	s.Require().NotEmpty(calls)
	for _, call := range calls {
		s.Equal(upstreamAuthorization, call.Authorization)
	}
	last := calls[len(calls)-1]
	s.True(last.Succeeded)
	s.expectEvents(last.Events, rows)
}

func (s *FullDataFlowTestSuite) expectEvents(events []analyticsEvent, rows []activityFixture) {
	s.Require().Len(events, len(rows))
	byID := make(map[int]analyticsEvent, len(events))
	for _, event := range events {
		byID[event.ID] = event
	}

	for _, row := range rows {
		event, ok := byID[row.ID]
		s.Require().True(ok, "missing analytics event for row %s", row.identifier())
		s.Equal(row.AssetName, event.Asset)
		s.Equal(row.IP, event.IP)
		s.Equal(mockMitreCategory(row.Category), event.Category)
		s.Equal(mockASN(row.ID), event.ASN)
		s.Equal(mockCorrelationID(row.ID), event.CorrelationID)
	}
}

// --- Database helpers -------------------------------------------------------
// The shared HTTPSuite exposes the connection but not the activity-specific
// helpers (those live on test/db.Suite), so the few queries needed here are
// kept local to the suite.

func (s *FullDataFlowTestSuite) deleteActivityRows(identifiers ...string) {
	if len(identifiers) == 0 {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), test.DbTimeout)
	defer cancel()

	query, args, err := sqlx.In(`DELETE FROM activity WHERE row_identifier IN (?)`, identifiers)
	s.Require().NoError(err)
	_, err = s.GetConn().ExecContext(ctx, s.GetConn().Rebind(query), args...)
	s.Require().NoError(err)
}

func (s *FullDataFlowTestSuite) activityStatus(identifier string) string {
	ctx, cancel := context.WithTimeout(context.Background(), test.DbTimeout)
	defer cancel()

	var status string
	err := s.GetConn().GetContext(ctx, &status, `SELECT status::text FROM activity WHERE row_identifier = $1`, identifier)
	s.Require().NoError(err)
	return status
}

func (s *FullDataFlowTestSuite) expectActivityStatus(identifier, expected string) {
	s.Equal(expected, s.activityStatus(identifier))
}

func (s *FullDataFlowTestSuite) activityEnrichedRow(identifier string) sql.NullString {
	ctx, cancel := context.WithTimeout(context.Background(), test.DbTimeout)
	defer cancel()

	var enriched sql.NullString
	err := s.GetConn().GetContext(ctx, &enriched, `SELECT enriched_row FROM activity WHERE row_identifier = $1`, identifier)
	s.Require().NoError(err)
	return enriched
}

// --- Test fixtures ----------------------------------------------------------

type uploadActivityResponse struct {
	ImportID  string   `json:"import_id"`
	RowErrors []string `json:"row_errors"`
}

type activityFixture struct {
	ID         int
	AssetName  string
	IP         string
	CreatedUTC string
	Source     string
	Category   string
}

func (f activityFixture) identifier() string {
	return strconv.Itoa(f.ID)
}

func givenActivityRows() []activityFixture {
	// Randomise the IDs so suites running in parallel never share rows.
	base := rand.Intn(1_000_000_000) + 1
	return []activityFixture{
		{
			ID:         base,
			AssetName:  "server_horizon",
			IP:         "102.145.229.227",
			CreatedUTC: "27/02/2024 00:00",
			Source:     "pxtrpf",
			Category:   "phising",
		},
		{
			ID:         base + 1,
			AssetName:  "address_artichoke",
			IP:         "118.123.166.144",
			CreatedUTC: "06/09/2024 00:00",
			Source:     "defender",
			Category:   "valid_accounts",
		},
		{
			ID:         base + 2,
			AssetName:  "server_spray",
			IP:         "18.147.227.44",
			CreatedUTC: "08/04/2024 00:00",
			Source:     "crowdstrike",
			Category:   "supply chain compromise",
		},
	}
}

func givenActivityRowsWithCount(count int) []activityFixture {
	base := rand.Intn(1_000_000_000) + 1
	rows := make([]activityFixture, 0, count)
	for i := 0; i < count; i++ {
		rows = append(rows, activityFixture{
			ID:         base + i,
			AssetName:  fmt.Sprintf("asset_%d", i),
			IP:         fmt.Sprintf("192.0.2.%d", i%254+1),
			CreatedUTC: "27/02/2024 00:00",
			Source:     "crowdstrike",
			Category:   "phising",
		})
	}
	return rows
}

func activityCSV(rows []activityFixture) string {
	var builder strings.Builder
	builder.WriteString("id\tasset_name\tip\tcreated_utc\tsource\tcategory\n")
	for _, row := range rows {
		fmt.Fprintf(
			&builder,
			"%d\t%s\t%s\t%s\t%s\t%s\n",
			row.ID,
			row.AssetName,
			row.IP,
			row.CreatedUTC,
			row.Source,
			row.Category,
		)
	}
	return builder.String()
}

// mockASN, mockMitreCategory and mockCorrelationID are the deterministic
// enrichment result contract used both by the mock and by the assertions.
func mockASN(id int) string {
	return fmt.Sprintf("ASN%d", id)
}

func mockCorrelationID(id int) int {
	return id%1_000_000 + 1
}

func mockMitreCategory(category string) string {
	switch category {
	case "phising":
		return "T1566"
	case "valid_accounts":
		return "T1078"
	case "supply chain compromise":
		return "T1195"
	default:
		return "T1659"
	}
}

// --- Mock upstream servers --------------------------------------------------

type enrichmentRequest struct {
	ID       int    `json:"id"`
	Asset    string `json:"asset"`
	IP       string `json:"ip"`
	Category string `json:"category"`
}

type enrichmentResponse struct {
	ASN           string `json:"asn"`
	Category      string `json:"category"`
	CorrelationID int    `json:"correlationId"`
}

type enrichmentCall struct {
	Authorization string
	Request       enrichmentRequest
	Succeeded     bool
}

type enrichmentMock struct {
	mu           sync.Mutex
	baseURL      string
	received     []enrichmentCall
	failuresLeft int
}

func newEnrichmentMock() *enrichmentMock {
	return &enrichmentMock{}
}

func (m *enrichmentMock) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/enrichment", m.handle)
	return mux
}

func (m *enrichmentMock) handle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	var req enrichmentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	authorization := r.Header.Get("Authorization")

	m.mu.Lock()
	succeeded := m.failuresLeft == 0
	if !succeeded {
		m.failuresLeft--
	}
	m.received = append(m.received, enrichmentCall{
		Authorization: authorization,
		Request:       req,
		Succeeded:     succeeded,
	})
	m.mu.Unlock()

	if authorization != upstreamAuthorization {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if !succeeded {
		http.Error(w, "enrichment service unavailable", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, enrichmentResponse{
		ASN:           mockASN(req.ID),
		Category:      mockMitreCategory(req.Category),
		CorrelationID: mockCorrelationID(req.ID),
	})
}

func (m *enrichmentMock) calls() []enrichmentCall {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]enrichmentCall(nil), m.received...)
}

func (m *enrichmentMock) failNext(n int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.failuresLeft = n
}

func (m *enrichmentMock) reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.received = nil
	m.failuresLeft = 0
}

type analyticsEvent struct {
	ID            int    `json:"id"`
	Asset         string `json:"asset"`
	IP            string `json:"ip"`
	Category      string `json:"category"`
	ASN           string `json:"asn"`
	CorrelationID int    `json:"correlationId"`
}

type analyticsCall struct {
	Authorization string
	Events        []analyticsEvent
	Succeeded     bool
}

type analyticsMock struct {
	mu           sync.Mutex
	baseURL      string
	received     []analyticsCall
	failuresLeft int
}

func newAnalyticsMock() *analyticsMock {
	return &analyticsMock{}
}

func (m *analyticsMock) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/analytics", m.handle)
	return mux
}

func (m *analyticsMock) handle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	var events []analyticsEvent
	if err := json.NewDecoder(r.Body).Decode(&events); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	authorization := r.Header.Get("Authorization")

	m.mu.Lock()
	succeeded := m.failuresLeft == 0
	if !succeeded {
		m.failuresLeft--
	}
	m.received = append(m.received, analyticsCall{
		Authorization: authorization,
		Events:        events,
		Succeeded:     succeeded,
	})
	m.mu.Unlock()

	if authorization != upstreamAuthorization {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	// OpenAPI constraint: the Analytics Service rejects batches above 20 items.
	if len(events) > 20 {
		http.Error(w, "too many items in batch", http.StatusBadRequest)
		return
	}
	if !succeeded {
		http.Error(w, "analytics service unavailable", http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":        "ok",
		"itemsIngested": len(events),
	})
}

func (m *analyticsMock) calls() []analyticsCall {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]analyticsCall(nil), m.received...)
}

func (m *analyticsMock) failNext(n int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.failuresLeft = n
}

func (m *analyticsMock) reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.received = nil
	m.failuresLeft = 0
}

// --- HTTP helpers -----------------------------------------------------------

func startMockServer(handler http.Handler) (baseURL string, shutdown func()) {
	ready := make(chan int, 1)
	shutdown = server.CreateHTTPServer(func(port int) {
		ready <- port
	}, handler)

	port := <-ready
	return fmt.Sprintf("http://localhost:%d", port), shutdown
}

func writeJSON(w http.ResponseWriter, statusCode int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(payload)
}
