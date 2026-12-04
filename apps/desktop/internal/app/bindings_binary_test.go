package app

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	syncpkg "clarae/apps/desktop/internal/sync"
)

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

func TestWriteBinaryCreateOverwriteAndConflict(t *testing.T) {
	a, info, root := newTestApp(t)
	v := NewVaultAPI(a)
	// "PK" + NUL + non-UTF-8 bytes: a binary payload that a string round-trip would corrupt.
	payload := "PK\x03\x04\x00\xff\xfe binary"

	res, err := v.WriteBinary(info.ID, "Docs/Plan.xlsx", b64(payload), "")
	if err != nil {
		t.Fatal(err)
	}
	if res.Path != "Docs/Plan.xlsx" || res.Hash == "" || res.Size != int64(len(payload)) {
		t.Fatalf("result %+v", res)
	}
	if got, _ := os.ReadFile(filepath.Join(root, "Docs", "Plan.xlsx")); string(got) != payload {
		t.Fatalf("on disk %q", got)
	}
	read, err := v.ReadBinary(info.ID, "Docs/Plan.xlsx")
	if err != nil || read.Hash != res.Hash || read.Data != b64(payload) {
		t.Fatalf("ReadBinary %+v %v: the hash must be the one WriteBinary returned", read, err)
	}

	// Creating again fails: an empty hash never overwrites.
	if _, err := v.WriteBinary(info.ID, "Docs/Plan.xlsx", b64("x"), ""); err == nil {
		t.Fatal("create over an existing file must fail")
	}
	// The right hash overwrites.
	res2, err := v.WriteBinary(info.ID, "Docs/Plan.xlsx", b64("second"), read.Hash)
	if err != nil || res2.Hash == res.Hash {
		t.Fatalf("overwrite %+v %v", res2, err)
	}
	// The stale hash conflicts and leaves the file alone.
	_, err = v.WriteBinary(info.ID, "Docs/Plan.xlsx", b64("third"), read.Hash)
	if err == nil || !strings.HasPrefix(err.Error(), ErrCodeConflict+":") {
		t.Fatalf("stale hash: %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(root, "Docs", "Plan.xlsx")); string(got) != "second" {
		t.Fatalf("a conflict overwrote the file: %q", got)
	}
}

func TestWriteBinaryRefusals(t *testing.T) {
	a, info, root := newTestApp(t)
	v := NewVaultAPI(a)

	tooBig := base64.StdEncoding.EncodeToString(make([]byte, MaxBinaryBytes+1))
	if _, err := v.WriteBinary(info.ID, "big.docx", tooBig, ""); err == nil || !strings.HasPrefix(err.Error(), "too-large:") {
		t.Fatalf("too large: %v", err)
	}
	atLimit := base64.StdEncoding.EncodeToString(make([]byte, MaxBinaryBytes))
	if _, err := v.WriteBinary(info.ID, "limit.docx", atLimit, ""); err != nil {
		t.Fatalf("exactly the limit must be accepted: %v", err)
	}
	if _, err := v.WriteBinary(info.ID, "bad.docx", "not*base64!", ""); err == nil || !strings.HasPrefix(err.Error(), "invalid:") {
		t.Fatalf("bad base64: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "bad.docx")); err == nil {
		t.Fatal("a refused write left a file")
	}
	for _, bad := range []string{"../evil.xlsx", "/abs.xlsx", "a/../../evil.xlsx", "CON.xlsx", "a\\b.xlsx"} {
		if _, err := v.WriteBinary(info.ID, bad, b64("x"), ""); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
	// A traversal is refused with a hash too (an overwrite goes through the same vault.FS checks).
	if _, err := v.WriteBinary(info.ID, "../evil.xlsx", b64("x"), "deadbeef"); err == nil {
		t.Error("traversal with a hash must be refused")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(root), "evil.xlsx")); err == nil {
		t.Fatal("wrote outside the vault")
	}
	if _, err := v.WriteBinary("no-such-vault", "a.xlsx", b64("x"), ""); err == nil {
		t.Fatal("unknown vault")
	}
}

func TestWriteBinaryRefusedOnAReadOnlyVault(t *testing.T) {
	a, _, _ := newTestApp(t)
	ctx := context.Background()
	dir := filepath.Join(a.mountsDir(), "share-7")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	mm := syncpkg.MountMeta{ShareID: "share-7", CloudVaultID: "cloud-7", Scope: "share:share-7", Permission: syncpkg.PermViewer, Name: "Docs", OwnerName: "ada", ResourceType: "folder"}
	if err := syncpkg.PrepareMount(ctx, dir, mm, syncpkg.SessionInfo{ServerURL: "http://cloud.test"}); err != nil {
		t.Fatal(err)
	}
	info, err := a.openVault(dir)
	if err != nil {
		t.Fatal(err)
	}
	_, err = NewVaultAPI(a).WriteBinary(info.ID, "a.xlsx", b64("x"), "")
	if err == nil || !strings.HasPrefix(err.Error(), "read-only:") {
		t.Fatalf("write into a viewer mount: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "a.xlsx")); err == nil {
		t.Fatal("wrote into a read-only mount")
	}
}
