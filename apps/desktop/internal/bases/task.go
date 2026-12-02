package bases

import (
	"math"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// MaxOrder returns the largest value of the order column (orderID, as written in the view) among the
// rows of res, and false when no row has a number there.
func MaxOrder(res *Result, orderID string) (float64, bool) {
	col := -1
	for i, c := range res.Columns {
		if c.ID == orderID {
			col = i
			break
		}
	}
	if col < 0 {
		return 0, false
	}
	best, ok := 0.0, false
	for _, r := range res.Rows {
		if f, isNum := r.Cells[col].V.(float64); isNum && r.Cells[col].K == KindNumber && !math.IsNaN(f) && (!ok || f > best) {
			best, ok = f, true
		}
	}
	return best, ok
}

// NewTaskContent returns the text of a new note for the kanban view v: the frontmatter of a task in
// the first column (status, priority medium, progress 0, an empty due date, the next position in its
// column, today as the date of the status change), then "# title". The keys are the properties the
// view is configured with (English by default); a key that is not a property a note can hold (unset,
// file.* or formula.*; the group-by after "clear grouping" included) is left out, never an error.
// A view that is not a kanban gets just "# title" (the same text the UI falls back to).
// maxOrder/hasOrder describe the cards already shown.
func NewTaskContent(v View, maxOrder float64, hasOrder bool, now time.Time, title string) (string, error) {
	title = strings.Join(strings.Fields(title), " ")
	if title == "" {
		title = "New task"
	}
	if v.Kanban == nil {
		// Not a kanban: there are no task properties to write, only the title.
		return "# " + title + "\n", nil
	}
	// key returns the frontmatter key of a configured property, or false when it is not a property a
	// note can hold (unset, file.*, formula.*): that key is left out of the frontmatter.
	key := func(id string) (string, bool) {
		k := strings.TrimPrefix(strings.TrimSpace(id), "note.")
		if k == "" || strings.HasPrefix(k, "file.") || strings.HasPrefix(k, "formula.") {
			return "", false
		}
		return k, true
	}
	groupProp := ""
	if v.GroupBy != nil {
		groupProp = v.GroupBy.Property
	}
	status := "Todo"
	if len(v.Kanban.Columns) > 0 && strings.TrimSpace(v.Kanban.Columns[0]) != "" {
		status = v.Kanban.Columns[0]
	}
	next := 1
	if hasOrder {
		next = int(math.Floor(maxOrder)) + 1
	}
	date := now.Format("2006-01-02")
	fields := []struct {
		id  string
		val *yaml.Node
	}{
		{groupProp, encode(status)},
		{v.Kanban.Priority, encode("medium")},
		{v.Kanban.Progress, encode(0)},
		{v.Kanban.Due, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: ""}},
		{v.Kanban.Order, encode(next)},
		{v.Kanban.StatusChanged, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!timestamp", Value: date}},
	}
	m := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	seen := map[string]bool{}
	for _, f := range fields {
		k, ok := key(f.id)
		if !ok || seen[k] {
			continue
		}
		seen[k] = true
		m.Content = append(m.Content, encode(k), f.val)
	}
	fm, err := render(m)
	if err != nil {
		return "", err
	}
	if len(m.Content) == 0 {
		return "# " + title + "\n", nil
	}
	return "---\n" + string(fm) + "---\n\n# " + title + "\n", nil
}
