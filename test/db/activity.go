package db

import (
	"context"
	"eyesecurity/test"

	"github.com/jmoiron/sqlx"
)

func (s *Suite) ExpectActivityRowsNotInDB(identifiers ...string) {
	ctx, cancel := context.WithTimeout(context.Background(), test.DbTimeout)
	defer cancel()
	query := `
	SELECT
		COUNT(1) AS count
	FROM
		activity
	WHERE
		row_identifier IN (?)
	`

	var result int
	query, args, err := sqlx.In(query, identifiers)
	s.Require().NoError(err)
	query = s.GetConn().Rebind(query)
	err = s.GetConn().GetContext(ctx, &result, query, args...)
	s.Require().NoError(err)
	s.Equal(0, result)
}

func (s *Suite) ExpectActivityRowsInDB(identifiers ...string) {
	ctx, cancel := context.WithTimeout(context.Background(), test.DbTimeout)
	defer cancel()
	query := `
	SELECT
		COUNT(1) AS count
	FROM
		activity
	WHERE
		row_identifier IN (?)
	`

	var result int
	query, args, err := sqlx.In(query, identifiers)
	s.Require().NoError(err)
	query = s.GetConn().Rebind(query)
	err = s.GetConn().GetContext(ctx, &result, query, args...)
	s.Require().NoError(err)
	s.Equal(len(identifiers), result)
}
