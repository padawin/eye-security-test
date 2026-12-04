package entities

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// rowFieldSeparator is the separator used to encode activity rows in the database.
const rowFieldSeparator = ":::"

type ActivityRow struct {
	ID         int       `csv:"id"`
	AssetName  string    `csv:"asset_name"`
	IP         string    `csv:"ip"`
	CreatedUTC time.Time `csv:"created_utc"`
	Source     string    `csv:"source"`
	Category   string    `csv:"category"`
}

// Identifier returns a unique identifier for the current row
// Personal note, for discussion purposes:
// I think that it is important that we ensure idempotency when saving the rows. However, I see multiple possibilities
// regarding the rows' unicity:
// - the ID is an absolute ID, in which case it could be used,
// - the ID is a row ID per customer for example, in which case it could not be used, we would also need a customer ID, or a database sharding per customer
//
// If the ID is potentially not unique, I would then change the implementation of this function to create for example
// a hash of a set of unique data (e.g. ID + customerID).
// For the exercise's sake, I consider the ID as a unique enough value.
// In production, the identifier is probably tenant based.
func (r *ActivityRow) Identifier() string {
	return strconv.Itoa(r.ID)
}

func (r *ActivityRow) String() string {
	return strings.Join([]string{
		strconv.Itoa(r.ID),
		r.AssetName,
		r.IP,
		r.CreatedUTC.Format(time.DateTime),
		r.Source,
		r.Category,
	}, rowFieldSeparator)
}

// ParseActivityRow decodes a row previously encoded with ActivityRow.String().
func ParseActivityRow(row string) (*ActivityRow, error) {
	fields := strings.SplitN(row, rowFieldSeparator, 6)
	if len(fields) != 6 {
		return nil, fmt.Errorf("expected 6 fields, got %d", len(fields))
	}

	id, err := strconv.Atoi(fields[0])
	if err != nil {
		return nil, fmt.Errorf("parse id: %w", err)
	}

	createdUTC, err := time.Parse(time.DateTime, fields[3])
	if err != nil {
		return nil, fmt.Errorf("parse created_utc: %w", err)
	}

	return &ActivityRow{
		ID:         id,
		AssetName:  fields[1],
		IP:         fields[2],
		CreatedUTC: createdUTC,
		Source:     fields[4],
		Category:   fields[5],
	}, nil
}

type EnrichedActivityRow struct {
	ASN           string
	Category      string
	CorrelationID int
}

// String encodes the enriched row so it can be stored in the enriched_row column.
func (r *EnrichedActivityRow) String() string {
	return strings.Join([]string{
		r.ASN,
		r.Category,
		strconv.Itoa(r.CorrelationID),
	}, rowFieldSeparator)
}
