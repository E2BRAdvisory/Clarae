package bases

import (
	"fmt"
	"path"
	"strings"
)

// KanbanStatus is the property a kanban view groups by when it does not say (groupBy).
const KanbanStatus = "status"

// KanbanOptions are the "kanban" settings of a view of type kanban (ADR-0072): the columns are the
// values of the groupBy property, the cards the notes. Every property is a note property as written
// in the view ("priority", "note.priority").
type KanbanOptions struct {
	// Columns in display order; values found in the notes but not listed come after them, and the
	// notes without a value in a last column.
	Columns []string `json:"columns" yaml:"columns,omitempty"`
	// Priority holds high, medium or low (the chevron of a card).
	Priority string `json:"priority" yaml:"priority,omitempty"`
	// Due is the due date (the rail of a card).
	Due string `json:"due" yaml:"due,omitempty"`
	// StatusChanged is the date of the last move to another column (the aging ring); a move writes it.
	StatusChanged string `json:"statusChanged" yaml:"statusChanged,omitempty"`
	// Order is the position of a card in its column (a number); a move inside a column writes it.
	Order string `json:"order" yaml:"order,omitempty"`
	// Progress is the completion of a task in percent, 0 to 100 (the slider of a card).
	Progress string `json:"progress" yaml:"progress,omitempty"`
	// Meta are extra properties shown as chips.
	Meta []string `json:"meta" yaml:"meta,omitempty"`
	// DueWarnDays is how many days before the due date the rail starts to warn.
	DueWarnDays int `json:"dueWarnDays" yaml:"dueWarnDays,omitempty"`
	// DoneColumns hold finished work: their cards older than DoneCutoffDays are hidden.
	DoneColumns    []string `json:"doneColumns" yaml:"doneColumns,omitempty"`
	DoneCutoffDays int      `json:"doneCutoffDays" yaml:"doneCutoffDays,omitempty"`
}

// DefaultKanban are the options of a kanban view that sets none.
func DefaultKanban() KanbanOptions {
	return KanbanOptions{
		Columns: []string{}, Meta: []string{}, DoneColumns: []string{},
		Priority: "priority", Due: "due", StatusChanged: "status_changed", Order: "order", Progress: "progress",
		DueWarnDays: 7, DoneCutoffDays: 3,
	}
}

// parseKanban reads the "kanban" mapping of a view; what is missing or of the wrong type keeps
// the default.
func parseKanban(raw any) KanbanOptions {
	k := DefaultKanban()
	m, ok := raw.(map[string]any)
	if !ok {
		return k
	}
	str := func(key string, dst *string) {
		if s, ok := m[key].(string); ok && strings.TrimSpace(s) != "" {
			*dst = strings.TrimSpace(s)
		}
	}
	list := func(key string, dst *[]string) {
		if l, ok := m[key].([]any); ok {
			out := []string{}
			for _, x := range l {
				if x != nil {
					out = append(out, fmt.Sprint(x))
				}
			}
			*dst = out
		}
	}
	num := func(key string, dst *int) {
		switch n := m[key].(type) {
		case int:
			*dst = n
		case float64:
			*dst = int(n)
		}
	}
	list("columns", &k.Columns)
	str("priority", &k.Priority)
	str("due", &k.Due)
	str("statusChanged", &k.StatusChanged)
	str("order", &k.Order)
	str("progress", &k.Progress)
	list("meta", &k.Meta)
	num("dueWarnDays", &k.DueWarnDays)
	list("doneColumns", &k.DoneColumns)
	num("doneCutoffDays", &k.DoneCutoffDays)
	if k.DueWarnDays < 0 {
		k.DueWarnDays = 0
	}
	if k.DoneCutoffDays < 0 {
		k.DoneCutoffDays = 0
	}
	return k
}

// properties are the columns of a kanban run: what a card shows, the group property included, each
// once, in a fixed order the UI finds by id.
func (k KanbanOptions) properties(group string) []string {
	out := []string{}
	seen := map[string]bool{}
	add := func(id string) {
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	add("file.name")
	add("file.heading") // the title of a card: the first H1 of the note
	add(group)
	add(k.Priority)
	add(k.Due)
	add(k.StatusChanged)
	add(k.Order)
	add(k.Progress)
	for _, m := range k.Meta {
		add(m)
	}
	add("file.mtime")
	return out
}

// NewKanban returns a new managed kanban (marker and system filters, see system.go) listing the
// notes of folder ("" = the whole vault), the folder the file is created in.
func NewKanban(folder string) []byte {
	var b strings.Builder
	folder = strings.Trim(folder, "/")
	b.WriteString("views:\n  - type: kanban\n    name: Kanban\n    groupBy:\n      property: status\n      direction: ASC\n" +
		"    kanban:\n      columns:\n        - Todo\n        - Doing\n        - Done\n      doneColumns:\n        - Done\n")
	out, _ := EnforceSystem([]byte(b.String()), path.Join(folder, "Kanban.base"))
	return out
}
