package bhttp

import (
	"fmt"
)

type Error struct {
	StatusCode int
	Err        string
	Message    []byte
	URL        string
}

func (e *Error) Error() string {
	return fmt.Sprintf("HTTP %d: %s, %s (URL: %s)", e.StatusCode, e.Err, string(e.Message), e.URL)
}
