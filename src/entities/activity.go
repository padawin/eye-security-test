package entities

import (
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
