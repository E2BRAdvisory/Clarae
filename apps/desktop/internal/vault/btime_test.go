package vault

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestBirthTime(t *testing.T) {
	p := filepath.Join(t.TempDir(), "f.txt")
	if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	b := BirthTime(st)
	switch runtime.GOOS {
	case "darwin", "windows":
		if b.IsZero() || b.After(time.Now().Add(time.Minute)) || b.Before(time.Now().Add(-time.Hour)) {
			t.Errorf("birth time %v", b)
		}
	default:
		if !b.IsZero() && b.After(time.Now().Add(time.Minute)) {
			t.Errorf("birth time %v", b)
		}
	}
}
