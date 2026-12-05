package berror

import (
	"errors"
	"fmt"
)

type Error struct {
	err   error
	cause error
}

func New(err error, causes ...error) *Error {
	var cause error
	if len(causes) > 0 {
		cause = causes[len(causes)-1]
		for i := len(causes) - 2; i >= 0; i-- {
			cause = &Error{
				err:   causes[i],
				cause: cause,
			}
		}
	}
	return &Error{
		err:   err,
		cause: cause,
	}
}

func (e *Error) Error() string {
	if e.cause != nil {
		return fmt.Sprintf("%s: %s", e.err.Error(), e.cause.Error())
	}
	return e.err.Error()
}

func Is(err1, err2 error) bool {
	berr, ok := err1.(*Error)
	if ok {
		if errors.Is(berr.err, err2) {
			return true
		} else if cause, isBerr := berr.err.(*Error); isBerr && errors.Is(cause.err, err2) {
			return true
		}
		return Is(berr.cause, err2)
	}
	return errors.Is(err1, err2)
}

func Cause(err error) error {
	berr, ok := err.(*Error)
	if !ok {
		return err
	}

	if berr.cause == nil {
		return berr.err
	}

	return Cause(berr.cause)
}
