package models

import (
	"eyesecurity/internal/database"
	"eyesecurity/src/models/activity"
)

type activityDB = activity.DB

type DB struct {
	database.DB
	activityDB
}

func New(dbImpl database.DB) *DB {
	return &DB{
		DB:         dbImpl,
		activityDB: activityDB{DB: dbImpl},
	}
}
