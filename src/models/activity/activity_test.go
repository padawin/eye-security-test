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

type InsertShelvesTestSuite struct {
	db.Suite
	model activity.DB
}

func (s *InsertShelvesTestSuite) SetupSuite() {
	s.Suite.SetupSuite()
	s.model = activity.DB{
		DB: s.DB,
	}
}

func TestInsertShelvesTestSuite(t *testing.T) {
	t.Parallel()
	suite.Run(t, new(InsertShelvesTestSuite))
}

func (s *InsertShelvesTestSuite) TestInsertingAnEmptyFileNameReturnsAnError() {
	id, _ := uuid.NewUUID()
	rows := []entities.ActivityRow{
		{
			ID:         142280,
			AssetName:  "address_artichoke",
			IP:         "118.123.166.144",
			CreatedUTC: time.Now(),
			Source:     "defender",
			Category:   "valida_accounts",
		},
	}
	_, err := s.model.InsertActivity(context.Background(), id, "", rows)
	s.Require().Error(err)
	s.Contains(err.Error(), "activity_import_file_check")
}

func (s *InsertShelvesTestSuite) TestInsertingWithValidData() {
	id, _ := uuid.NewUUID()
	now1 := time.Now()
	now2 := time.Now().Add(-time.Minute)
	id1 := rand.Int()
	id2 := rand.Int()
	id1Str := strconv.Itoa(id1)
	id2Str := strconv.Itoa(id2)
	rows := []entities.ActivityRow{
		{
			ID:         id1,
			AssetName:  "address_artichoke",
			IP:         "118.123.166.144",
			CreatedUTC: now1,
			Source:     "defender",
			Category:   "valida_accounts",
		},
		{
			ID:         id2,
			AssetName:  "name_vault",
			IP:         "137.127.174.143",
			CreatedUTC: now2,
			Source:     "xpklnr",
			Category:   "supply_chain_compromise",
		},
	}
	s.ExpectActivityRowsNotInDB(id1Str, id2Str)
	duplicated, err := s.model.InsertActivity(context.Background(), id, "file", rows)
	s.Require().NoError(err)
	s.ExpectActivityRowsInDB(id1Str, id2Str)
	s.Empty(duplicated)
}

func (s *InsertShelvesTestSuite) TestInsertingDoesNotFailWithDuplicatedDataButReturnsTheirIDs() {
	id, _ := uuid.NewUUID()
	now1 := time.Now()
	now2 := time.Now().Add(-time.Minute)
	now3 := time.Now().Add(-2 * time.Minute)
	id1 := rand.Int()
	id2 := rand.Int()
	id3 := rand.Int()
	id1Str := strconv.Itoa(id1)
	id2Str := strconv.Itoa(id2)
	id3Str := strconv.Itoa(id3)
	rows := []entities.ActivityRow{
		{
			ID:         id1,
			AssetName:  "address_artichoke",
			IP:         "118.123.166.144",
			CreatedUTC: now1,
			Source:     "defender",
			Category:   "valida_accounts",
		},
		{
			ID:         id2,
			AssetName:  "name_vault",
			IP:         "137.127.174.143",
			CreatedUTC: now2,
			Source:     "xpklnr",
			Category:   "supply_chain_compromise",
		},
	}
	s.ExpectActivityRowsNotInDB(id1Str, id2Str, id3Str)
	duplicated, err := s.model.InsertActivity(context.Background(), id, "file", rows)
	s.Require().NoError(err)
	s.ExpectActivityRowsNotInDB(id3Str)
	s.ExpectActivityRowsInDB(id1Str, id2Str)
	s.Empty(duplicated)
	rows = []entities.ActivityRow{
		{
			ID:         id2,
			AssetName:  "address_artichoke",
			IP:         "118.123.166.144",
			CreatedUTC: now2,
			Source:     "defender",
			Category:   "valida_accounts",
		},
		{
			ID:         id3,
			AssetName:  "name_vault",
			IP:         "137.127.174.143",
			CreatedUTC: now3,
			Source:     "xpklnr",
			Category:   "supply_chain_compromise",
		},
	}
	duplicated, err = s.model.InsertActivity(context.Background(), id, "file", rows)
	s.Require().NoError(err)
	s.Equal([]string{id2Str}, duplicated)
	s.ExpectActivityRowsInDB(id1Str, id2Str, id3Str)
}

func (s *InsertShelvesTestSuite) TestExistingDataAreIgnored() {
	id, _ := uuid.NewUUID()
	now1 := time.Now()
	now2 := time.Now().Add(-time.Minute)
	id1 := rand.Int()
	id2 := rand.Int()
	id3 := rand.Int()
	id1Str := strconv.Itoa(id1)
	id2Str := strconv.Itoa(id2)
	id3Str := strconv.Itoa(id3)
	rows := []entities.ActivityRow{
		{
			ID:         id1,
			AssetName:  "address_artichoke",
			IP:         "118.123.166.144",
			CreatedUTC: now1,
			Source:     "defender",
			Category:   "valida_accounts",
		},
		{
			ID:         id2,
			AssetName:  "name_vault",
			IP:         "137.127.174.143",
			CreatedUTC: now2,
			Source:     "xpklnr",
			Category:   "supply_chain_compromise",
		},
	}
	s.ExpectActivityRowsNotInDB(id1Str, id2Str, id3Str)
	_, err := s.model.InsertActivity(context.Background(), id, "file", rows)
	s.Require().NoError(err)
	s.ExpectActivityRowsInDB(id1Str, id2Str)
	rows = []entities.ActivityRow{
		{
			ID:         id1, // existing
			AssetName:  "address_artichoke",
			IP:         "118.123.166.144",
			CreatedUTC: now1,
			Source:     "defender",
			Category:   "valida_accounts",
		},
		{
			ID:         id3, // New
			AssetName:  "name_vault",
			IP:         "137.127.174.143",
			CreatedUTC: now2,
			Source:     "xpklnr",
			Category:   "supply_chain_compromise",
		},
	}
	_, err = s.model.InsertActivity(context.Background(), id, "file", rows)
	s.Require().NoError(err)
	s.ExpectActivityRowsInDB(id1Str, id2Str, id3Str)
}

type EnrichActivityTestSuite struct {
	db.Suite
	model activity.DB
}

func (s *EnrichActivityTestSuite) SetupSuite() {
	s.Suite.SetupSuite()
	s.model = activity.DB{
		DB: s.DB,
	}
}

func TestEnrichActivityTestSuite(t *testing.T) {
	t.Parallel()
	suite.Run(t, new(EnrichActivityTestSuite))
}

func (s *EnrichActivityTestSuite) insertActivity(row entities.ActivityRow, createdAt time.Time) {
	importId, err := uuid.NewUUID()
	s.Require().NoError(err)

	_, err = s.model.InsertActivity(context.Background(), importId, "file", []entities.ActivityRow{row})
	s.Require().NoError(err)

	s.SetActivityCreatedAt(row.Identifier(), createdAt)
	s.T().Cleanup(func() {
		s.DeleteActivityRows(row.Identifier())
	})
}

func (s *EnrichActivityTestSuite) newActivityRow() entities.ActivityRow {
	return entities.ActivityRow{
		ID:         rand.Int(),
		AssetName:  "asset_" + strconv.Itoa(rand.Int()),
		IP:         "192.0.2." + strconv.Itoa(rand.Intn(254)+1),
		CreatedUTC: time.Date(2024, time.March, 4, 5, 6, 7, 0, time.UTC),
		Source:     "source_" + strconv.Itoa(rand.Int()),
		Category:   "category_" + strconv.Itoa(rand.Int()),
	}
}

func (s *EnrichActivityTestSuite) TestGetActivityToEnrichClaimsTheOldestRowsAndReturnsThemDecoded() {
	base := time.Date(1900, time.January, 1, 0, 0, 0, 0, time.UTC)
	rows := []entities.ActivityRow{
		s.newActivityRow(),
		s.newActivityRow(),
		s.newActivityRow(),
	}
	for i, row := range rows {
		s.insertActivity(row, base.Add(time.Duration(i)*time.Second))
	}

	result, err := s.model.GetActivityToEnrich(context.Background(), 2)
	s.Require().NoError(err)
	s.Require().Len(result, 2)

	resultByID := make(map[int]entities.ActivityRow, len(result))
	for _, row := range result {
		resultByID[row.ID] = row
	}

	for _, expected := range rows[:2] {
		actual, found := resultByID[expected.ID]
		s.Require().True(found)
		s.Equal(expected.AssetName, actual.AssetName)
		s.Equal(expected.IP, actual.IP)
		s.Equal(expected.Source, actual.Source)
		s.Equal(expected.Category, actual.Category)
		s.True(expected.CreatedUTC.Equal(actual.CreatedUTC))
		s.ExpectActivityStatus(expected.Identifier(), "enriching")
	}

	s.ExpectActivityStatus(rows[2].Identifier(), "created")
}

func (s *EnrichActivityTestSuite) TestGetActivityToEnrichOnlyClaimsCreatedRows() {
	base := time.Date(1899, time.January, 1, 0, 0, 0, 0, time.UTC)

	alreadyEnriching := s.newActivityRow()
	s.insertActivity(alreadyEnriching, base)
	s.SetActivityStatus(alreadyEnriching.Identifier(), "enriching")

	alreadyEnriched := s.newActivityRow()
	s.insertActivity(alreadyEnriched, base.Add(time.Second))
	s.SetActivityStatus(alreadyEnriched.Identifier(), "enriched")

	created := s.newActivityRow()
	s.insertActivity(created, base.Add(2*time.Second))

	result, err := s.model.GetActivityToEnrich(context.Background(), 1)
	s.Require().NoError(err)
	s.Require().Len(result, 1)
	s.Equal(created.ID, result[0].ID)

	s.ExpectActivityStatus(created.Identifier(), "enriching")
	s.ExpectActivityStatus(alreadyEnriching.Identifier(), "enriching")
	s.ExpectActivityStatus(alreadyEnriched.Identifier(), "enriched")
}

func (s *EnrichActivityTestSuite) TestGetActivityToEnrichRejectsANonPositiveBatchSize() {
	result, err := s.model.GetActivityToEnrich(context.Background(), 0)
	s.Require().Error(err)
	s.True(berror.Is(err, activity.ErrInvalidBatchSize))
	s.Nil(result)
}

func (s *EnrichActivityTestSuite) TestSaveEnrichedDataUpdatesAnEnrichingRow() {
	row := s.newActivityRow()
	s.insertActivity(row, time.Now())
	s.SetActivityStatus(row.Identifier(), "enriching")

	data := entities.EnrichedActivityRow{
		ASN:           "AS1337",
		Category:      "T1659",
		CorrelationID: rand.Int(),
	}

	err := s.model.SaveEnrichedData(context.Background(), row.Identifier(), data)
	s.Require().NoError(err)

	s.ExpectActivityStatus(row.Identifier(), "enriched")
	enriched := s.GetActivityEnrichedRow(row.Identifier())
	s.Require().True(enriched.Valid)
	s.Equal(
		"AS1337:::T1659:::"+strconv.Itoa(data.CorrelationID),
		enriched.String,
	)
	s.Equal(data.String(), enriched.String)
}

func (s *EnrichActivityTestSuite) TestSaveEnrichedDataRejectsARowThatIsNotEnriching() {
	row := s.newActivityRow()
	s.insertActivity(row, time.Now())

	data := entities.EnrichedActivityRow{
		ASN:           "AS1337",
		Category:      "T1659",
		CorrelationID: rand.Int(),
	}

	err := s.model.SaveEnrichedData(context.Background(), row.Identifier(), data)
	s.Require().Error(err)
	s.True(berror.Is(err, activity.ErrActivityNotEnriching))

	s.ExpectActivityStatus(row.Identifier(), "created")
	s.False(s.GetActivityEnrichedRow(row.Identifier()).Valid)
}

func (s *EnrichActivityTestSuite) TestSaveEnrichedDataRejectsAnUnknownRow() {
	data := entities.EnrichedActivityRow{
		ASN:           "AS1337",
		Category:      "T1659",
		CorrelationID: rand.Int(),
	}

	err := s.model.SaveEnrichedData(context.Background(), uuid.NewString()[:32], data)
	s.Require().Error(err)
	s.True(berror.Is(err, activity.ErrActivityNotEnriching))
}
