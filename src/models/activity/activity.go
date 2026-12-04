package activity

import (
	"context"
	"eyesecurity/internal/database"
	"eyesecurity/src/entities"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

type DB struct {
	database.DB
}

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
