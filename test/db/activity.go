package db

import (
	"context"
	"database/sql"
	"eyesecurity/test"
	"time"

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

func (s *Suite) SetActivityStatus(identifier string, status string) {
	ctx, cancel := context.WithTimeout(context.Background(), test.DbTimeout)
	defer cancel()

	_, err := s.GetConn().ExecContext(
		ctx,
		`UPDATE activity SET status = $1::activity_status WHERE row_identifier = $2`,
		status,
		identifier,
	)
	s.Require().NoError(err)
}

func (s *Suite) GetActivityStatus(identifier string) string {
	ctx, cancel := context.WithTimeout(context.Background(), test.DbTimeout)
	defer cancel()

	var status string
	err := s.GetConn().GetContext(
		ctx,
		&status,
		`SELECT status::text FROM activity WHERE row_identifier = $1`,
		identifier,
	)
	s.Require().NoError(err)
	return status
}

func (s *Suite) ExpectActivityStatus(identifier string, expected string) {
	s.Equal(expected, s.GetActivityStatus(identifier))
}

func (s *Suite) SetActivityCreatedAt(identifier string, createdAt time.Time) {
	ctx, cancel := context.WithTimeout(context.Background(), test.DbTimeout)
	defer cancel()

	_, err := s.GetConn().ExecContext(
		ctx,
		`UPDATE activity SET created_at = $1 WHERE row_identifier = $2`,
		createdAt,
		identifier,
	)
	s.Require().NoError(err)
}

func (s *Suite) GetActivityErrorDetails(identifier string) (source, message string) {
	ctx, cancel := context.WithTimeout(context.Background(), test.DbTimeout)
	defer cancel()

	var errorSource, errorMessage sql.NullString
	err := s.GetConn().GetContext(
		ctx,
		&errorSource,
		`SELECT error_source::text FROM activity WHERE row_identifier = $1`,
		identifier,
	)
	s.Require().NoError(err)
	err = s.GetConn().GetContext(
		ctx,
		&errorMessage,
		`SELECT error FROM activity WHERE row_identifier = $1`,
		identifier,
	)
	s.Require().NoError(err)
	return errorSource.String, errorMessage.String
}

func (s *Suite) GetActivityEnrichedRow(identifier string) sql.NullString {
	ctx, cancel := context.WithTimeout(context.Background(), test.DbTimeout)
	defer cancel()

	var enriched sql.NullString
	err := s.GetConn().GetContext(
		ctx,
		&enriched,
		`SELECT enriched_row FROM activity WHERE row_identifier = $1`,
		identifier,
	)
	s.Require().NoError(err)
	return enriched
}

func (s *Suite) DeleteActivityRows(identifiers ...string) {
	ctx, cancel := context.WithTimeout(context.Background(), test.DbTimeout)
	defer cancel()

	query, args, err := sqlx.In(`DELETE FROM activity WHERE row_identifier IN (?)`, identifiers)
	s.Require().NoError(err)
	_, err = s.GetConn().ExecContext(ctx, s.GetConn().Rebind(query), args...)
	s.Require().NoError(err)
}
