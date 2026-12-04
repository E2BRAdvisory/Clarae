// Package session is the registry of the open editing sessions of the office engines (ADR-0074 §7):
// the spreadsheet and the technical drawing keep their model in Go, one session per tab, and the
// frontend names it by id. The Manager is modelled on internal/terminal's: a cap on the number of
// open sessions, close on demand, close all on shutdown. Sessions hold bytes in memory only, never a
// file handle, so there is no idle eviction: the tab closes its session.
package session

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"sync"
)

// MaxSessions is the default cap on open sessions.
const MaxSessions = 32

// ErrTooManySessions is returned by Open when the cap is reached. Its text is the code the UI
// branches on.
var ErrTooManySessions = errors.New("too-many-sessions: close a document before opening another")

// ErrNoSession is returned for an id that is not open (closed, or never issued).
var ErrNoSession = errors.New("no-session: the document is not open")

// Session is what an engine implements. Close releases the model; it is called once, outside the
// Manager's lock.
type Session interface {
	Kind() string
	Close() error
}

// Manager owns the open sessions. It is safe for concurrent use.
type Manager struct {
	max int

	mu       sync.Mutex
	sessions map[string]Session
	closing  bool
}

// NewManager returns a Manager that holds at most max sessions (MaxSessions if max <= 0).
func NewManager(max int) *Manager {
	if max <= 0 {
		max = MaxSessions
	}
	return &Manager{max: max, sessions: map[string]Session{}}
}

// Open registers s and returns its id (the kind and 16 random bytes, hex), or ErrTooManySessions.
// The Manager now owns s: it closes it on Close or CloseAll.
func (m *Manager) Open(kind string, s Session) (string, error) {
	if s == nil {
		return "", errors.New("invalid: nil session")
	}
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	id := kind + "-" + hex.EncodeToString(b[:])
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closing {
		return "", errors.New("no-session: the application is shutting down")
	}
	if len(m.sessions) >= m.max {
		return "", ErrTooManySessions
	}
	m.sessions[id] = s
	return id, nil
}

// Get returns the session with the id, or ErrNoSession.
func (m *Manager) Get(id string) (Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	if !ok {
		return nil, ErrNoSession
	}
	return s, nil
}

// Close removes the session and closes it. Closing an id that is not open is not an error (a tab
// can close twice).
func (m *Manager) Close(id string) error {
	m.mu.Lock()
	s, ok := m.sessions[id]
	delete(m.sessions, id)
	m.mu.Unlock()
	if !ok {
		return nil
	}
	return s.Close()
}

// CloseAll closes every session and refuses new ones until Reopen: the application's shutdown.
func (m *Manager) CloseAll() error {
	m.mu.Lock()
	m.closing = true
	all := m.sessions
	m.sessions = map[string]Session{}
	m.mu.Unlock()
	var errs []error
	ids := make([]string, 0, len(all))
	for id := range all {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if err := all[id].Close(); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", id, err))
		}
	}
	return errors.Join(errs...)
}

// Reopen lets a Manager that CloseAll stopped accept sessions again (a core that restarts).
func (m *Manager) Reopen() {
	m.mu.Lock()
	m.closing = false
	m.mu.Unlock()
}

// Len is the number of open sessions.
func (m *Manager) Len() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sessions)
}
