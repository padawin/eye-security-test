package database

import (
	"github.com/jmoiron/sqlx"
)

type DBImpl struct {
	conn *sqlx.DB
}

func (db *DBImpl) Close() error {
	return db.conn.Close()
}
