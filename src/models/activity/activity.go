package activity

import (
	"context"
	"database/sql"
	"errors"
	"eyesecurity/internal/berror"
	"eyesecurity/internal/database"
	"eyesecurity/src/entities"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

var (
	ErrInvalidBatchSize     = errors.New("batch size must be greater than zero")
	ErrActivityNotEnriching = errors.New("activity is not in enriching status")
	ErrDecodingActivityRow  = errors.New("decoding activity row")
)

type DB struct {
	database.DB
}

// InsertActivity saves the provided activity rows in the database.
func (db *DB) InsertActivity(ctx context.Context, importId uuid.UUID, fileName string, rows []entities.ActivityRow) error {
	if len(rows) == 0 {
		return fmt.Errorf("no rows to save")
	}

	ctx, cancel := context.WithTimeout(ctx, database.DefaultTimeout)
	defer cancel()

	query := `INSERT INTO
			activity
		(import_id, import_file, row_identifier, original_row)
		VALUES %s
		ON CONFLICT DO NOTHING`

	values := []interface{}{importId, fileName}
	placeholders := []string{}

	for i, row := range rows {
		placeholders = append(
			placeholders,
			fmt.Sprintf("($1, $2, $%d::varchar(32), $%d)", i*2+3, i*2+4),
		)
		values = append(values, row.Identifier(), row.String())
	}

	finalQuery := fmt.Sprintf(query, strings.Join(placeholders, ","))
	_, err := db.GetConn().ExecContext(ctx, finalQuery, values...)
	if err != nil {
		return err
	}

	return nil
}

// GetActivityToEnrich fetches `batchSize` of the oldest `created` rows from the activity table,
// updates their status to `enriching`, and returns them as a slice of entities.ActivityRow.
func (db *DB) GetActivityToEnrich(ctx context.Context, batchSize int) ([]entities.ActivityRow, error) {
	if batchSize <= 0 {
		return nil, berror.New(ErrInvalidBatchSize, fmt.Errorf("received %d", batchSize))
	}

	ctx, cancel := context.WithTimeout(ctx, database.DefaultTimeout)
	defer cancel()

	// Claiming and reading the rows in a single statement prevents two workers
	// from enriching the same activity. SKIP LOCKED lets concurrent workers move
	// on to the next available rows instead of waiting for the current batch.
	query := `
		WITH batch AS (
			SELECT
				row_identifier
			FROM
				activity
			WHERE
				status = 'created'
			ORDER BY
				created_at ASC, row_identifier ASC
			FOR UPDATE SKIP LOCKED
			LIMIT $1
		)
		UPDATE
			activity AS a
		SET
			status = 'enriching',
			updated_at = NOW()
		FROM
			batch AS b
		WHERE
			a.row_identifier = b.row_identifier
		RETURNING a.original_row`

	activityRows := make([]entities.ActivityRow, 0, batchSize)
	err := db.InTransaction(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, query, batchSize)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var originalRow string
			if err := rows.Scan(&originalRow); err != nil {
				return err
			}

			activityRow, err := entities.ParseActivityRow(originalRow)
			if err != nil {
				// Returning the error rolls the transaction back, so the rows are
				// not left stuck in the `enriching` state.
				return berror.New(ErrDecodingActivityRow, err)
			}
			activityRows = append(activityRows, *activityRow)
		}

		return rows.Err()
	})
	if err != nil {
		return nil, err
	}

	return activityRows, nil
}

// SaveEnrichedData updates the row from the activity table matching the provided id (matched against the row_identifier DB column) with the provided data (to be stored in the enriched_row column) and
// the status `enriched`.
// The data must be encoded the same way as the entities.ActivityRow type (using a .String() method, following the same logic).
// The row can be updated ONLY if it has the status `enriching` (an error should otherwise be returned).
func (db *DB) SaveEnrichedData(ctx context.Context, id string, data entities.EnrichedActivityRow) error {
	ctx, cancel := context.WithTimeout(ctx, database.DefaultTimeout)
	defer cancel()

	result, err := db.GetConn().ExecContext(ctx, `
		UPDATE activity
		SET enriched_row = $1, status = 'enriched', updated_at = NOW()
		WHERE row_identifier = $2 AND status = 'enriching'`,
		data.String(), id,
	)
	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return berror.New(ErrActivityNotEnriching, fmt.Errorf("row_identifier %q", id))
	}

	return nil
}

func (db *DB) MarkRowAsErrored(ctx context.Context, id, errorSource, errorMessage string) error {
	ctx, cancel := context.WithTimeout(ctx, database.DefaultTimeout)
	defer cancel()

	_, err := db.GetConn().ExecContext(ctx, `
		UPDATE activity
		SET status = 'error', error_source = $2, error = $3, updated_at = NOW()
		WHERE row_identifier = $1`,
		id, errorSource, errorMessage,
	)
	return err
}

func (db *DB) RevertRowAsCreated(ctx context.Context, id string) error {
	ctx, cancel := context.WithTimeout(ctx, database.DefaultTimeout)
	defer cancel()

	_, err := db.GetConn().ExecContext(ctx, `
		UPDATE activity
		SET status = 'created', error_source = NULL, error = '', updated_at = NOW()
		WHERE row_identifier = $1`,
		id,
	)
	return err
}
