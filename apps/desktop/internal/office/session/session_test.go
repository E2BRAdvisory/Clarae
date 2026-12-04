package session

import (
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

type fake struct {
	kind   string
	closed atomic.Int32
	err    error
}

func (f *fake) Kind() string { return f.kind }
func (f *fake) Close() error { f.closed.Add(1); return f.err }

func TestOpenGetClose(t *testing.T) {
	m := NewManager(0)
	s := &fake{kind: "sheet"}
	id, err := m.Open("sheet", s)
	if err != nil || !strings.HasPrefix(id, "sheet-") {
		t.Fatalf("Open = %q, %v", id, err)
	}
	got, err := m.Get(id)
	if err != nil || got != Session(s) {
		t.Fatalf("Get = %v, %v", got, err)
	}
	if err := m.Close(id); err != nil || s.closed.Load() != 1 {
		t.Fatalf("Close: %v, closed %d times", err, s.closed.Load())
	}
	if _, err := m.Get(id); !errors.Is(err, ErrNoSession) {
		t.Fatalf("Get after Close: %v", err)
	}
	if err := m.Close(id); err != nil || s.closed.Load() != 1 {
		t.Fatalf("a second Close must do nothing: %v, %d", err, s.closed.Load())
	}
	if _, err := m.Open("sheet", nil); err == nil {
		t.Fatal("a nil session")
	}
}

func TestCapAndIDs(t *testing.T) {
	m := NewManager(2)
	a, _ := m.Open("cad", &fake{})
	b, err := m.Open("cad", &fake{})
	if err != nil || a == b {
		t.Fatalf("ids %q %q, %v", a, b, err)
	}
	if _, err := m.Open("cad", &fake{}); !errors.Is(err, ErrTooManySessions) || !strings.HasPrefix(err.Error(), "too-many-sessions") {
		t.Fatalf("over the cap: %v", err)
	}
	_ = m.Close(a)
	if _, err := m.Open("cad", &fake{}); err != nil {
		t.Fatalf("a closed session frees its slot: %v", err)
	}
	if NewManager(0).max != MaxSessions || MaxSessions != 32 {
		t.Fatal("default cap")
	}
}

func TestCloseAll(t *testing.T) {
	m := NewManager(4)
	boom := errors.New("boom")
	a, b := &fake{}, &fake{err: boom}
	_, _ = m.Open("sheet", a)
	_, _ = m.Open("cad", b)
	err := m.CloseAll()
	if !errors.Is(err, boom) || a.closed.Load() != 1 || b.closed.Load() != 1 || m.Len() != 0 {
		t.Fatalf("CloseAll = %v, closed %d %d, len %d", err, a.closed.Load(), b.closed.Load(), m.Len())
	}
	if _, err := m.Open("sheet", &fake{}); err == nil {
		t.Fatal("no new session while shut down")
	}
	m.Reopen()
	if _, err := m.Open("sheet", &fake{}); err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentUse(t *testing.T) {
	m := NewManager(8)
	var wg sync.WaitGroup
	var opened, refused atomic.Int32
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s := &fake{}
			id, err := m.Open("sheet", s)
			if err != nil {
				refused.Add(1)
				return
			}
			opened.Add(1)
			if _, err := m.Get(id); err != nil {
				t.Error(err)
			}
			_ = m.Close(id)
			_ = m.Close(id)
			if s.closed.Load() != 1 {
				t.Errorf("closed %d times", s.closed.Load())
			}
		}()
	}
	wg.Wait()
	if m.Len() != 0 || opened.Load()+refused.Load() != 64 {
		t.Fatalf("len %d, opened %d, refused %d", m.Len(), opened.Load(), refused.Load())
	}
}
