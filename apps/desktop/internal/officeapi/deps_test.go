//go:build !js

package officeapi

import (
	"os/exec"
	"strings"
	"testing"
)

// internal/app is linked into clarae-core.wasm: it must not pull in the engines (ADR-0074 §6).
// internal/officetext, the light text extraction for the index, belongs to the core by design.
func TestAppDoesNotImportTheOfficeModule(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go tool")
	}
	out, err := exec.Command("go", "list", "-deps", "clarae/apps/desktop/internal/app").CombinedOutput()
	if err != nil {
		t.Skipf("go list: %v\n%s", err, out)
	}
	for _, pkg := range strings.Fields(string(out)) {
		const office = "clarae/apps/desktop/internal/office"
		if pkg == office || strings.HasPrefix(pkg, office+"/") || pkg == office+"api" {
			t.Errorf("internal/app depends on %s", pkg)
		}
	}
}
