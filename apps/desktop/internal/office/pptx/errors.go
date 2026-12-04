package pptx

import (
	"errors"
	"fmt"

	"clarae/apps/desktop/internal/office/opc"
)

// The error classes of the package. Every error the exported API returns wraps exactly one of them
// (errors.Is) and starts with its stable prefix, which is what the bindings hand to the UI.
var (
	ErrInvalid     = errors.New("invalid document")
	ErrReadOnly    = errors.New("read only")
	ErrTooLarge    = errors.New("too large")
	ErrUnsupported = errors.New("unsupported")
)

// Error is the error type of the package.
type Error struct {
	Kind error
	Msg  string // with the stable prefix
}

func (e *Error) Error() string { return e.Msg }

// Is matches the class of the error.
func (e *Error) Is(target error) bool { return target == e.Kind }

func invalidf(format string, a ...any) error {
	return &Error{Kind: ErrInvalid, Msg: "invalid-document: " + fmt.Sprintf(format, a...)}
}

func readOnlyf(format string, a ...any) error {
	return &Error{Kind: ErrReadOnly, Msg: "read-only: " + fmt.Sprintf(format, a...)}
}

func tooLargef(format string, a ...any) error {
	return &Error{Kind: ErrTooLarge, Msg: "too-large: " + fmt.Sprintf(format, a...)}
}

func unsupportedf(format string, a ...any) error {
	return &Error{Kind: ErrUnsupported, Msg: "unsupported: " + fmt.Sprintf(format, a...)}
}

// fromOPC maps an error of the opc package to the classes above.
func fromOPC(err error) error {
	if err == nil {
		return nil
	}
	var oe *opc.Error
	if errors.As(err, &oe) {
		if errors.Is(err, opc.ErrLimit) {
			return tooLargef("%s", oe.Reason)
		}
		return &Error{Kind: ErrInvalid, Msg: oe.Error()}
	}
	return invalidf("%v", err)
}
