package officeapi

import (
	"clarae/apps/desktop/internal/office/session"
)

// sessionAs returns the session id as a T. A session of another kind gives mismatch(s), so each
// service keeps its own error text; an unknown id gives the Manager's error.
func sessionAs[T session.Session](m *session.Manager, id string, mismatch func(session.Session) error) (T, error) {
	var zero T
	s, err := m.Get(id)
	if err != nil {
		return zero, err
	}
	t, ok := s.(T)
	if !ok {
		return zero, mismatch(s)
	}
	return t, nil
}

// withSession looks the session up with get and runs f on it: the get-session, check, return-error
// sequence every method of the services shares. On a failed lookup it returns the zero R.
func withSession[T any, R any](get func(string) (T, error), id string, f func(T) (R, error)) (R, error) {
	t, err := get(id)
	if err != nil {
		var zero R
		return zero, err
	}
	return f(t)
}

// withSessionGuarded is withSession with guard: a panic of the engine becomes an error.
func withSessionGuarded[T any, R any](get func(string) (T, error), id string, f func(T) (R, error)) (res R, err error) {
	defer guard(&err)
	return withSession(get, id, f)
}
