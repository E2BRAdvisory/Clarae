package indexer

import (
	"testing"
	"time"

	"clarae/apps/desktop/internal/vault"
)

func TestCtimeNs(t *testing.T) {
	m := time.Unix(100, 0)
	cases := []struct {
		name string
		e    vault.Entry
		want int64
	}{
		{"no birth time: mtime", vault.Entry{Mtime: m}, m.UnixNano()},
		{"birth before mtime", vault.Entry{Mtime: m, Btime: time.Unix(40, 0)}, time.Unix(40, 0).UnixNano()},
		{"birth after mtime (a copy): mtime", vault.Entry{Mtime: m, Btime: time.Unix(500, 0)}, m.UnixNano()},
	}
	for _, c := range cases {
		if got := ctimeNs(c.e); got != c.want {
			t.Errorf("%s: %d want %d", c.name, got, c.want)
		}
	}
}

// The creation time is stored with the row, kept at the smallest value seen (an atomic save gives
// the file a new birth time) and filled in for a row that predates the column.
func TestCtimeStoredAndKept(t *testing.T) {
	v := newTestVault(t)
	v.write("a.md", "# A\n")
	if err := v.ix.Update(v.ctx, []string{"a.md"}); err != nil {
		t.Fatal(err)
	}
	get := func() (ct, mt int64) {
		t.Helper()
		var ctn *int64
		if err := v.ix.db.QueryRowContext(v.ctx, `SELECT ctime_ns, mtime_ns FROM files WHERE path='a.md'`).Scan(&ctn, &mt); err != nil {
			t.Fatal(err)
		}
		if ctn == nil {
			t.Fatal("ctime_ns is NULL")
		}
		return *ctn, mt
	}
	ct, mt := get()
	if ct <= 0 || ct > mt {
		t.Fatalf("ctime %d mtime %d", ct, mt)
	}
	// An older creation time (the first one seen) survives a rewrite.
	const old = int64(1_000_000_000)
	if _, err := v.ix.db.ExecContext(v.ctx, `UPDATE files SET ctime_ns = ? WHERE path='a.md'`, old); err != nil {
		t.Fatal(err)
	}
	v.write("a.md", "# A changed\n")
	if err := v.ix.Update(v.ctx, []string{"a.md"}); err != nil {
		t.Fatal(err)
	}
	if ct, _ := get(); ct != old {
		t.Errorf("the creation time moved: %d", ct)
	}
	// A row without one (indexed before the column) gets it when the file is seen again, also as a touch.
	if _, err := v.ix.db.ExecContext(v.ctx, `UPDATE files SET ctime_ns = NULL, mtime_ns = 1 WHERE path='a.md'`); err != nil {
		t.Fatal(err)
	}
	if err := v.ix.Update(v.ctx, []string{"a.md"}); err != nil {
		t.Fatal(err)
	}
	if ct, _ := get(); ct <= 0 {
		t.Errorf("not filled: %d", ct)
	}
}
