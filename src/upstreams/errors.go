package upstreams

import "errors"

var (
	// ErrBadRequest marks an upstream response as a permanent client-side/request
	// rejection (4xx except transient 408/429). These rows should not be retried
	// automatically because the same request is unlikely to succeed.
	ErrBadRequest = errors.New("received 400")
)

// IsPermanentStatusCode reports whether an HTTP status code should be treated as
// a permanent request rejection. Transient 408/429 are excluded because they may
// succeed on retry.
func IsPermanentStatusCode(statusCode int) bool {
	if statusCode < 400 || statusCode >= 500 {
		return false
	}
	return statusCode != 408 && statusCode != 429
}
