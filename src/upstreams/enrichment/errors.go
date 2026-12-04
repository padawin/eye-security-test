package enrichment

import "errors"

var (
	ErrParseHost         = errors.New("parse Enrichment service host")
	ErrCallClient        = errors.New("call Enrichment service")
	ErrUnmarshalResponse = errors.New("unmarshal response from Enrichment service")
)
