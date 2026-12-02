package bases

import (
	"errors"
	"strings"
	"testing"
)

// The system pair is protected where it is, also when a user filter sits above it.
func TestRemoveBaseFilterSystemPair(t *testing.T) {
	src := []byte("clarae:\n  kind: kanban\nfilters:\n  and:\n    - status != \"x\"\n    - file.ext == 'md'\n    - file.path.contains(\"T\")\n    - priority == \"high\"\nviews:\n  - type: kanban\n    name: K\n")
	for _, i := range []int{1, 2} {
		if _, err := ApplyViewPatch(src, 0, ViewPatch{RemoveBaseFilter: &i}); !errors.Is(err, ErrSystemFilter) {
			t.Fatalf("index %d: err = %v, want ErrSystemFilter", i, err)
		}
	}
	for _, tc := range []struct {
		i    int
		gone string
	}{{0, `status != "x"`}, {3, `priority == "high"`}} {
		i := tc.i
		out, err := ApplyViewPatch(src, 0, ViewPatch{RemoveBaseFilter: &i})
		if err != nil {
			t.Fatalf("index %d: %v", i, err)
		}
		if strings.Contains(string(out), tc.gone) || !strings.Contains(string(out), "file.path.contains") {
			t.Fatalf("index %d: unexpected result\n%s", i, out)
		}
	}
}
