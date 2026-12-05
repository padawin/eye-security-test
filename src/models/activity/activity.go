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
	"github.com/lib/pq"
)

var (
	ErrInvalidBatchSize     = errors.New("batch size must be greater than zero")
	ErrActivityNotEnriching = errors.New("activity is not in enriching status")
	ErrActivityNotEnriched  = errors.New("activity is not in enriched status")
	ErrDecodingActivityRow  = errors.New("decoding activity row")
	ErrDecodingEnrichedRow  = errors.New("decoding enriched activity row")
)

type DB struct {
	database.DB
}

// InsertActivity saves the provided activity rows in the database.
func (db *DB) InsertActivity(ctx context.Context, importId uuid.UUID, fileName string, rows []entities.ActivityRow) ([]string, error) {
	if len(rows) == 0 {
		return nil, fmt.Errorf("no rows to save")
	}

	ctx, cancel := context.WithTimeout(ctx, database.DefaultTimeout)
	defer cancel()

	query := `INSERT INTO
			activity
		(import_id, import_file, row_identifier, original_row)
		VALUES %s
		ON CONFLICT (row_identifier) DO NOTHING
		RETURNING row_identifier`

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
	result, err := db.GetConn().QueryContext(ctx, finalQuery, values...)
	if err != nil {
		return nil, err
	}
	defer result.Close()

	return findConflictingRows(rows, result)
}

func findConflictingRows(originalRows []entities.ActivityRow, result *sql.Rows) ([]string, error) {
	inserted := make(map[string]struct{}, len(originalRows))
	for result.Next() {
		var identifier string
		if err := result.Scan(&identifier); err != nil {
			return nil, err
		}
		inserted[identifier] = struct{}{}
	}
	if err := result.Err(); err != nil {
		return nil, err
	}

	var conflicts []string
	for _, row := range originalRows {
		if _, ok := inserted[row.Identifier()]; !ok {
			conflicts = append(conflicts, row.Identifier())
		}
	}

	return conflicts, nil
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

// GetActivityToSendToAnalytics returns up to `batchSize` activity rows that
// were successfully enriched, decoded into the payload expected by the
// Analytics Service.
//
// There is no intermediate "sending" status in the schema, so rows remain
// `enriched` until the caller acknowledges the batch. Delivery is therefore
// at-least-once: if the process crashes after sending but before marking the
// rows `done`, the same batch is sent again on the next run. The analytics `id`
// is expected to make ingestion idempotent.
func (db *DB) GetActivityToSendToAnalytics(ctx context.Context, batchSize int) ([]entities.AnalyticsEvent, error) {
	if batchSize <= 0 {
		return nil, berror.New(ErrInvalidBatchSize, fmt.Errorf("received %d", batchSize))
	}

	ctx, cancel := context.WithTimeout(ctx, database.DefaultTimeout)
	defer cancel()

	rows, err := db.GetConn().QueryContext(ctx, `
		SELECT
			row_identifier, original_row, enriched_row
		FROM
			activity
		WHERE
			status = 'enriched'
			AND enriched_row IS NOT NULL
		ORDER BY
			updated_at ASC, row_identifier ASC
		LIMIT $1`,
		batchSize,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	events := make([]entities.AnalyticsEvent, 0, batchSize)
	for rows.Next() {
		var identifier, originalRow, enrichedRow string
		if err := rows.Scan(&identifier, &originalRow, &enrichedRow); err != nil {
			return nil, err
		}

		activityRow, err := entities.ParseActivityRow(originalRow)
		if err != nil {
			return nil, berror.New(ErrDecodingActivityRow, err)
		}
		enriched, err := entities.ParseEnrichedActivityRow(enrichedRow)
		if err != nil {
			return nil, berror.New(ErrDecodingEnrichedRow, err)
		}

		events = append(events, entities.AnalyticsEvent{
			ID:            activityRow.ID,
			AssetName:     activityRow.AssetName,
			IP:            activityRow.IP,
			Category:      enriched.Category,
			ASN:           enriched.ASN,
			CorrelationID: enriched.CorrelationID,
			RowIdentifier: identifier,
		})
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return events, nil
}

// MarkRowsAsDone marks the provided activity rows as delivered to the
// Analytics Service. Only rows still in the `enriched` state are updated.
func (db *DB) MarkRowsAsDone(ctx context.Context, identifiers []string) error {
	if len(identifiers) == 0 {
		return nil
	}

	ctx, cancel := context.WithTimeout(ctx, database.DefaultTimeout)
	defer cancel()

	result, err := db.GetConn().ExecContext(ctx, `
		UPDATE activity
		SET status = 'done', error_source = NULL, error = '', updated_at = NOW()
		WHERE row_identifier = ANY($1) AND status = 'enriched'`,
		pq.Array(identifiers),
	)
	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != int64(len(identifiers)) {
		return berror.New(ErrActivityNotEnriched, fmt.Errorf("expected %d rows to be marked done, got %d", len(identifiers), affected))
	}

	return nil
}

// MarkRowsAsErrored marks the provided activity rows as failed to deliver to
// the Analytics Service.
func (db *DB) MarkRowsAsErrored(ctx context.Context, identifiers []string, errorSource, errorMessage string) error {
	if len(identifiers) == 0 {
		return nil
	}

	ctx, cancel := context.WithTimeout(ctx, database.DefaultTimeout)
	defer cancel()

	_, err := db.GetConn().ExecContext(ctx, `
		UPDATE activity
		SET status = 'error', error_source = $2, error = $3, updated_at = NOW()
		WHERE row_identifier = ANY($1)`,
		pq.Array(identifiers), errorSource, errorMessage,
	)
	return err
}

func (db *DB) MarkRowAsErrored(ctx context.Context, id, errorSource, errorMessage string) error {
	return db.MarkRowsAsErrored(ctx, []string{id}, errorSource, errorMessage)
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
