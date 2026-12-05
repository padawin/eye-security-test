package db

import (
	"eyesecurity/internal/database"
	"eyesecurity/test"
	"os"
	"time"

	"math/rand"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/suite"
)

type Suite struct {
	suite.Suite

	DB database.DB
}

func (s *Suite) SetupSuite() {
	rand.Seed(time.Now().UTC().UnixNano())
	var err error
	migrateDB := os.Getenv("MIGRATE") != ""
	s.DB, err = database.New(test.DbDsn, migrateDB)
	s.Require().NoError(err)
}

func (s *Suite) TearDownSuite() {
	s.DB.Close() //nolint:errcheck
}

func (s *Suite) GetConn() *sqlx.DB {
	return s.DB.GetConn()
}

func (s *Suite) GetSuite() *suite.Suite {
	return &s.Suite
}
