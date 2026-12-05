package request

import (
	"encoding/csv"
	"errors"
	"io"
	"net/http"
)

const (
	DefaultMaxBodyBytes = 5 << 20 // 5 MiB
	DefaultMaxRows      = 10000
)

var (
	ErrRequestBodyTooLarge = errors.New("request body is too large")
	ErrTooManyRows         = errors.New("csv file contains too many rows")
)

// DecodeCSV reads and parses a CSV request body.
// The caller is responsible for enforcing body size limits (e.g. http.MaxBytesReader).
func DecodeCSV(r *http.Request, delimiter rune) ([][]string, error) {
	return DecodeCSVWithLimits(r, delimiter, DefaultMaxRows)
}

func DecodeCSVWithLimits(r *http.Request, delimiter rune, maxRows int) ([][]string, error) {
	reader := csv.NewReader(r.Body)
	reader.Comma = delimiter
	reader.ReuseRecord = true

	results := make([][]string, 0)
	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			var maxBytesErr *http.MaxBytesError
			if errors.As(err, &maxBytesErr) || err.Error() == "http: request body too large" {
				return nil, ErrRequestBodyTooLarge
			}
			return nil, err
		}
		if len(results) >= maxRows {
			return nil, ErrTooManyRows
		}
		row := make([]string, len(record))
		copy(row, record)
		results = append(results, row)
	}

	return results, nil
}
