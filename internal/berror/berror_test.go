package berror_test

import (
	"errors"
	"eyesecurity/internal/berror"
	"fmt"
	"testing"

	"github.com/stretchr/testify/suite"
)

type BerrorTestSuite struct {
	suite.Suite
}

func TestBerrorTestSuite(t *testing.T) {
	t.Parallel()
	suite.Run(t, new(BerrorTestSuite))
}

func (s *BerrorTestSuite) TestErrorWithoutCauseIsAnError() {
	err := berror.New(errors.New("some error"))
	s.Equal("some error", err.Error())
}

func (s *BerrorTestSuite) TestErrorWithCauseIsAnError() {
	cause := errors.New("cause")
	base := errors.New("base")
	err := berror.New(base, cause)
	s.Equal("base: cause", err.Error())
}

func (s *BerrorTestSuite) TestIsWorksWithNormalErrorsButWithoutNesting() {
	cause := errors.New("some error")
	base := fmt.Errorf("base error: %w", cause)
	s.True(berror.Is(base, base))
	s.True(berror.Is(cause, cause))
	s.True(berror.Is(base, cause))
	s.False(berror.Is(cause, base))

	bbase := errors.New("base error")
	nested := berror.New(bbase, cause)
	s.True(berror.Is(nested, bbase))
	s.True(berror.Is(nested, cause))
	s.False(berror.Is(bbase, nested))
	s.False(berror.Is(cause, nested))
}

func (s *BerrorTestSuite) TestIsWorksIfCauseIsABerror() {
	cause := errors.New("cause")
	outer := errors.New("outer")
	sub := berror.New(cause)
	err1 := berror.New(outer, sub)
	err2 := berror.New(outer, cause)
	s.True(berror.Is(err1, cause))
	s.True(berror.Is(err2, cause))
}

func (s *BerrorTestSuite) TestCanCreateChainOfErrors() {
	cause := errors.New("cause")
	base := errors.New("base")
	root := errors.New("root")
	err := berror.New(root, base, cause)
	s.Equal("root: base: cause", err.Error())
}

func (s *BerrorTestSuite) TestCauseReturnsTheLastError() {
	cause := errors.New("cause")
	base := errors.New("base")
	root := errors.New("root")
	err := berror.New(root, base, cause)
	s.Equal(cause, berror.Cause(err))
}

func (s *BerrorTestSuite) TestCauseOfNestedBerrorReturnsTheLastError() {
	cause := errors.New("cause")
	base := errors.New("base")
	suberr := berror.New(base, cause)
	root := errors.New("root")
	err := berror.New(root, suberr)
	s.Equal(cause, berror.Cause(err))
}

func (s *BerrorTestSuite) TestCauseReturnsTheLastErrorIfThereIsOnlyOneCause() {
	cause := errors.New("cause")
	root := errors.New("root")
	err := berror.New(root, cause)
	s.Equal(cause, berror.Cause(err))
}

func (s *BerrorTestSuite) TestCauseReturnsTheErrorIfNotBerror() {
	err := errors.New("cause")
	s.Equal(err, berror.Cause(err))
}
