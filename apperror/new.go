package apperror

import (
	"strings"
)

type Error struct {
	HTTPCode  int
	ErrorCode int
	Message   string

	subErrs []error
}

type Option func(*Error)

const (
	seperator = ", "
)

// StatusCode satisfies echo.HTTPStatusCoder so that ErrorHandler can resolve
// the HTTP status for any *apperror.Error via the generic HTTPStatusCoder check,
// without needing a dedicated case in the switch.
func (e *Error) StatusCode() int {
	return e.HTTPCode
}

func (e *Error) Error() string {
	msgs := make([]string, 0)
	msgs = append(msgs, e.Message)

	for _, subErr := range e.subErrs {
		if msg := subErr.Error(); msg != "" {
			msgs = append(msgs, msg)
		}
	}

	return strings.Join(msgs, seperator)
}

func (e *Error) Join(err error) *Error {
	e.subErrs = append(e.subErrs, err)
	return e
}

// overwrite original message with raw message
func Join(err error) Option {
	return func(_err *Error) {
		_err.Join(err)
	}
}

// overwrite original message with raw message
func Message(text string) Option {
	return func(err *Error) {
		err.Message = text
	}
}

// overwrite original message with raw message
func MessageFunc(fn func(message string) string) Option {
	return func(err *Error) {
		err.Message = fn(err.Message)
	}
}

// Add prefix to original message
func Prefix(prefix string) Option {
	return func(err *Error) {
		err.Message = prefix + err.Message
	}
}

// Add sufic to original message
func Suffix(suffix string) Option {
	return func(err *Error) {
		err.Message = err.Message + suffix
	}
}

// Clone returns a shallow copy of err, detached from the package sentinels.
func Clone(err *Error) *Error {
	if err == nil {
		return nil
	}

	nErr := new(Error)
	*nErr = *err
	return nErr
}

/*
this clone original error and apply modification change
by default error will be translated when response

	NewError(err,DisableTranslate()) // to disable translation when response
*/
func NewError(err *Error, opt Option, opts ...Option) *Error {
	nErr := new(Error)
	*nErr = *err
	opt(nErr)

	for _, op := range opts {
		op(nErr)
	}

	return nErr
}
