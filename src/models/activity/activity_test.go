package activity_test

import (
	"context"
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
	err := s.model.InsertActivity(context.Background(), id, "", rows)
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
	err := s.model.InsertActivity(context.Background(), id, "file", rows)
	s.Require().NoError(err)
	s.ExpectActivityRowsInDB(id1Str, id2Str)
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
	err := s.model.InsertActivity(context.Background(), id, "file", rows)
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
	err = s.model.InsertActivity(context.Background(), id, "file", rows)
	s.Require().NoError(err)
	s.ExpectActivityRowsInDB(id1Str, id2Str, id3Str)
}
