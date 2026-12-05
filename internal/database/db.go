package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"eyesecurity/assets"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jmoiron/sqlx"

	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/lib/pq"
)

const DefaultTimeout = 3 * time.Second

func New(dsn string, automigrate bool) (*DBImpl, error) {
	db, err := GetPostgresConn(dsn, automigrate)
	if err != nil {
		return nil, err
	}

	return NewWithConn(db), nil
}

type DB interface {
	Close() error
	GetConn() *sqlx.DB
	InTransaction(ctx context.Context, callback func(*sql.Tx) error) error
}

func NewWithConn(conn *sqlx.DB) *DBImpl {
	return &DBImpl{conn: conn}
}

func (db *DBImpl) GetConn() *sqlx.DB {
	return db.conn
}

func (db *DBImpl) InTransaction(ctx context.Context, callback func(*sql.Tx) error) error {
	tx, err := db.GetConn().BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck

	err = callback(tx)
	if err != nil {
		return err
	}

	// Commit the transaction.
	if err = tx.Commit(); err != nil {
		return err
	}

	return nil
}

func GetPostgresConn(dsn string, automigrate bool) (*sqlx.DB, error) {
	ctx, cancel := context.WithTimeout(context.Background(), DefaultTimeout)
	defer cancel()

	db, err := sqlx.ConnectContext(ctx, "postgres", "postgres://"+dsn)
	if err != nil {
		return nil, err
	}

	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(25)
	db.SetConnMaxIdleTime(5 * time.Minute)
	db.SetConnMaxLifetime(2 * time.Hour)

	if automigrate {
		iofsDriver, err := iofs.New(assets.EmbeddedFiles, "migrations")
		if err != nil {
			return nil, err
		}

		migrator, err := migrate.NewWithSourceInstance("iofs", iofsDriver, "postgres://"+dsn)
		if err != nil {
			return nil, err
		}

		err = migrator.Up()
		switch {
		case errors.Is(err, migrate.ErrNoChange):
			break
		case err != nil:
			return nil, err
		}
	}

	return db, nil
}
