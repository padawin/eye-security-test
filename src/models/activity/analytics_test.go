package activity_test

import (
	"context"
	"eyesecurity/internal/berror"
	"eyesecurity/src/entities"
	"eyesecurity/src/models/activity"
	"eyesecurity/test/db"
	"math/rand"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/suite"
)

type AnalyticsActivityTestSuite struct {
	db.Suite
	model activity.DB
}

func (s *AnalyticsActivityTestSuite) SetupSuite() {
	s.Suite.SetupSuite()
	s.model = activity.DB{
		DB: s.DB,
	}
}

func TestAnalyticsActivityTestSuite(t *testing.T) {
	t.Parallel()
	suite.Run(t, new(AnalyticsActivityTestSuite))
}

func (s *AnalyticsActivityTestSuite) newActivityRow() entities.ActivityRow {
	return entities.ActivityRow{
		ID:         rand.Int(),
		AssetName:  "asset_" + strconv.Itoa(rand.Int()),
		IP:         "192.0.2." + strconv.Itoa(rand.Intn(254)+1),
		CreatedUTC: time.Date(2024, time.March, 4, 5, 6, 7, 0, time.UTC),
		Source:     "source_" + strconv.Itoa(rand.Int()),
		Category:   "category_" + strconv.Itoa(rand.Int()),
	}
}

func (s *AnalyticsActivityTestSuite) insertActivity(row entities.ActivityRow) {
	importID, err := uuid.NewUUID()
	s.Require().NoError(err)

	_, err = s.model.InsertActivity(context.Background(), importID, "file", []entities.ActivityRow{row})
	s.Require().NoError(err)

	s.T().Cleanup(func() {
		s.DeleteActivityRows(row.Identifier())
	})
}

// insertEnrichedActivity drives the row through the real enrichment status
// transition so the enriched_row column is encoded exactly like production.
func (s *AnalyticsActivityTestSuite) insertEnrichedActivity(row entities.ActivityRow, enriched entities.EnrichedActivityRow) {
	s.insertActivity(row)
	s.SetActivityStatus(row.Identifier(), "enriching")
	err := s.model.SaveEnrichedData(context.Background(), row.Identifier(), enriched)
	s.Require().NoError(err)
}

func (s *AnalyticsActivityTestSuite) TestGetActivityToSendToAnalyticsReturnsDecodedEnrichedRows() {
	firstRow := s.newActivityRow()
	firstEnriched := entities.EnrichedActivityRow{
		ASN:           "ASN1337",
		Category:      "T1659",
		CorrelationID: rand.Int(),
	}
	s.insertEnrichedActivity(firstRow, firstEnriched)

	secondRow := s.newActivityRow()
	secondEnriched := entities.EnrichedActivityRow{
		ASN:           "ASN4242",
		Category:      "T1078",
		CorrelationID: rand.Int(),
	}
	s.insertEnrichedActivity(secondRow, secondEnriched)

	notEnrichedRow := s.newActivityRow()
	s.insertActivity(notEnrichedRow)

	// Use a large batch because the test database is shared with parallel
	// suites that may also have enriched rows.
	events, err := s.model.GetActivityToSendToAnalytics(context.Background(), 1000)
	s.Require().NoError(err)

	eventsByIdentifier := make(map[string]entities.AnalyticsEvent, len(events))
	for _, event := range events {
		eventsByIdentifier[event.RowIdentifier] = event
	}

	expected := map[string]struct {
		row      entities.ActivityRow
		enriched entities.EnrichedActivityRow
	}{
		firstRow.Identifier():  {row: firstRow, enriched: firstEnriched},
		secondRow.Identifier(): {row: secondRow, enriched: secondEnriched},
	}
	for identifier, want := range expected {
		event, found := eventsByIdentifier[identifier]
		s.Require().True(found)
		s.Equal(want.row.ID, event.ID)
		s.Equal(want.row.AssetName, event.AssetName)
		s.Equal(want.row.IP, event.IP)
		s.Equal(want.enriched.Category, event.Category)
		s.Equal(want.enriched.ASN, event.ASN)
		s.Equal(want.enriched.CorrelationID, event.CorrelationID)
	}

	_, found := eventsByIdentifier[notEnrichedRow.Identifier()]
	s.False(found)

	// Reading must not change the delivery state: rows are acknowledged by the
	// service after a successful send.
	s.ExpectActivityStatus(firstRow.Identifier(), "enriched")
	s.ExpectActivityStatus(secondRow.Identifier(), "enriched")
}

func (s *AnalyticsActivityTestSuite) TestGetActivityToSendToAnalyticsRejectsANonPositiveBatchSize() {
	result, err := s.model.GetActivityToSendToAnalytics(context.Background(), 0)
	s.Require().Error(err)
	s.True(berror.Is(err, activity.ErrInvalidBatchSize))
	s.Nil(result)
}

func (s *AnalyticsActivityTestSuite) TestMarkRowsAsDoneUpdatesEnrichedRows() {
	firstRow := s.newActivityRow()
	s.insertEnrichedActivity(firstRow, entities.EnrichedActivityRow{ASN: "ASN1", Category: "T1659", CorrelationID: 1})

	secondRow := s.newActivityRow()
	s.insertEnrichedActivity(secondRow, entities.EnrichedActivityRow{ASN: "ASN2", Category: "T1078", CorrelationID: 2})

	err := s.model.MarkRowsAsDone(context.Background(), []string{firstRow.Identifier(), secondRow.Identifier()})
	s.Require().NoError(err)

	s.ExpectActivityStatus(firstRow.Identifier(), "done")
	s.ExpectActivityStatus(secondRow.Identifier(), "done")
}

func (s *AnalyticsActivityTestSuite) TestMarkRowsAsDoneRejectsRowsNotEnriched() {
	row := s.newActivityRow()
	s.insertActivity(row)

	err := s.model.MarkRowsAsDone(context.Background(), []string{row.Identifier()})
	s.Require().Error(err)
	s.True(berror.Is(err, activity.ErrActivityNotEnriched))

	s.ExpectActivityStatus(row.Identifier(), "created")
}

func (s *AnalyticsActivityTestSuite) TestMarkRowsAsErroredUpdatesRows() {
	firstRow := s.newActivityRow()
	s.insertEnrichedActivity(firstRow, entities.EnrichedActivityRow{ASN: "ASN1", Category: "T1659", CorrelationID: 1})

	secondRow := s.newActivityRow()
	s.insertEnrichedActivity(secondRow, entities.EnrichedActivityRow{ASN: "ASN2", Category: "T1078", CorrelationID: 2})

	err := s.model.MarkRowsAsErrored(
		context.Background(),
		[]string{firstRow.Identifier(), secondRow.Identifier()},
		"analytics",
		"server rejected the batch",
	)
	s.Require().NoError(err)

	for _, row := range []entities.ActivityRow{firstRow, secondRow} {
		s.ExpectActivityStatus(row.Identifier(), "error")
		source, message := s.GetActivityErrorDetails(row.Identifier())
		s.Equal("analytics", source)
		s.Equal("server rejected the batch", message)
	}
}
