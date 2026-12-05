package analytics

import "errors"

var (
	ErrParseHost         = errors.New("parse Analytics service host")
	ErrEncodeRequest     = errors.New("encode request for Analytics service")
	ErrCallClient        = errors.New("call Analytics service")
	ErrUnmarshalResponse = errors.New("unmarshal response from Analytics service")
	ErrAnalyticsStatus   = errors.New("Analytics service reported an error")
)
