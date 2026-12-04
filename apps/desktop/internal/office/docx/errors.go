package docx

import (
	"errors"
	"fmt"

	"clarae/apps/desktop/internal/office/opc"
)

// The kinds of error the package returns, for errors.Is. The text of every error starts with the
// code the bindings give the UI: "invalid-document:", "read-only:", "too-large:" or "unsupported:".
var (
	ErrInvalid     = errors.New("invalid document")
	ErrReadOnly    = errors.New("read-only document")
	ErrTooLarge    = errors.New("document too large")
	ErrUnsupported = errors.New("unsupported document")
)

// Error is what Open, Save and the image functions return on bad input.
type Error struct {
	Kind   error
	Reason string
	Err    error
}

func (e *Error) Error() string {
	code := "invalid-document: "
	switch {
	case errors.Is(e.Kind, ErrReadOnly):
		code = "read-only: "
	case errors.Is(e.Kind, ErrTooLarge):
		code = "too-large: "
	case errors.Is(e.Kind, ErrUnsupported):
		code = "unsupported: "
	}
	if e.Err != nil {
		return code + e.Reason + ": " + e.Err.Error()
	}
	return code + e.Reason
}

func (e *Error) Unwrap() []error {
	if e.Err != nil {
		return []error{e.Kind, e.Err}
	}
	return []error{e.Kind}
}

func sprintf(format string, a ...any) string { return fmt.Sprintf(format, a...) }

func invalid(format string, a ...any) error {
	return &Error{Kind: ErrInvalid, Reason: sprintf(format, a...)}
}

func unsupported(format string, a ...any) error {
	return &Error{Kind: ErrUnsupported, Reason: sprintf(format, a...)}
}

func tooLarge(format string, a ...any) error {
	return &Error{Kind: ErrTooLarge, Reason: sprintf(format, a...)}
}

// wrapOPC turns an error of the opc package into this package's error: a limit becomes too-large.
func wrapOPC(err error) error {
	if err == nil {
		return nil
	}
	var e *Error
	if errors.As(err, &e) {
		return err
	}
	var oe *opc.Error
	if errors.As(err, &oe) {
		if errors.Is(err, opc.ErrLimit) {
			return &Error{Kind: ErrTooLarge, Reason: oe.Reason, Err: oe.Err}
		}
		return &Error{Kind: ErrInvalid, Reason: oe.Reason, Err: oe.Err}
	}
	return &Error{Kind: ErrInvalid, Reason: "package", Err: err}
}
