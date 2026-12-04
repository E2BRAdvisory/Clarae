package opc

import (
	"errors"
	"fmt"
)

// ErrInvalid marks a package that is malformed or hostile; ErrLimit one that exceeds a Limits value.
// Use errors.Is.
var (
	ErrInvalid = errors.New("invalid package")
	ErrLimit   = errors.New("package limit exceeded")
)

// Error is what every function of the package returns on bad input.
type Error struct {
	Kind   error // ErrInvalid or ErrLimit
	Reason string
	Err    error // the underlying error, if any
}

func (e *Error) Error() string {
	if e.Err != nil {
		return "invalid-document: " + e.Reason + ": " + e.Err.Error()
	}
	return "invalid-document: " + e.Reason
}

// Unwrap lets errors.Is match both the kind and the cause.
func (e *Error) Unwrap() []error {
	if e.Err != nil {
		return []error{e.Kind, e.Err}
	}
	return []error{e.Kind}
}

func invalid(format string, a ...any) error {
	return &Error{Kind: ErrInvalid, Reason: fmt.Sprintf(format, a...)}
}

func invalidWrap(err error, format string, a ...any) error {
	return &Error{Kind: ErrInvalid, Reason: fmt.Sprintf(format, a...), Err: err}
}

func limit(format string, a ...any) error {
	return &Error{Kind: ErrLimit, Reason: fmt.Sprintf(format, a...)}
}
