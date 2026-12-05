package sheet

import (
	"fmt"
	"sort"
	"strings"

	"clarae/apps/desktop/internal/office/sheet/formula"
	"clarae/apps/desktop/internal/office/sheet/xlsx"
)

// NameInfo is a defined name as the name manager shows it.
type NameInfo struct {
	Name string `json:"name"`
	// Scope is the sheet the name belongs to; "" for the whole workbook.
	Scope string `json:"scope,omitempty"`
	// Formula is what the name refers to, without the leading "=" ("Sheet1!$A$1:$B$2", "0.2", "LAMBDA(x,x*2)").
	Formula string `json:"formula"`
	Comment string `json:"comment,omitempty"`
	Hidden  bool   `json:"hidden,omitempty"`
	// Builtin marks the names the application keeps (_xlnm.Print_Area, _xlnm._FilterDatabase...): the
	// interface lists them but does not offer to change them.
	Builtin bool `json:"builtin,omitempty"`
	// Kind is "range" (one reference), "constant", "formula", "lambda" or "error" (#REF!).
	Kind string `json:"kind"`
	// RefSheet and Range describe a name of kind "range" (RefSheet is "" for a reference with no sheet).
	RefSheet string `json:"refSheet,omitempty"`
	Range    *Range `json:"range,omitempty"`
}

// MaxNames caps the defined names of a workbook that commands can create.
const MaxNames = 10_000

func (s *Session) nameInfo(n *xlsx.DefinedName) NameInfo {
	ni := NameInfo{Name: n.Name, Formula: n.Text, Comment: n.Comment, Hidden: n.Hidden, Builtin: strings.HasPrefix(n.Name, "_xlnm."), Kind: "formula"}
	if n.LocalSheet >= 0 {
		if sh := s.byID[n.LocalSheet]; sh != nil {
			ni.Scope = sh.Name
		}
	}
	if n.Node != nil {
		ni.Formula = formula.Print(n.Node, formula.PrintOptions{})
		node := n.Node
		for {
			p, ok := node.(*formula.Paren)
			if !ok {
				break
			}
			node = p.X
		}
		switch t := node.(type) {
		case *formula.Ref:
			if t.Book == "" && t.Sheet2 == "" {
				ni.Kind = "range"
				ni.Range = &Range{t.R1, t.C1, t.R2, t.C2}
				if t.HasSheet {
					ni.RefSheet = t.Sheet
				}
			}
		case *formula.Number, *formula.String, *formula.Bool, *formula.Array:
			ni.Kind = "constant"
		case *formula.ErrorLit:
			ni.Kind = "error"
		case *formula.Call:
			if t.Name == "LAMBDA" {
				ni.Kind = "lambda"
			}
		}
	}
	return ni
}

func (s *Session) namesInfo() []NameInfo {
	out := make([]NameInfo, 0, len(s.wb.Names))
	for _, n := range s.wb.Names {
		out = append(out, s.nameInfo(n))
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Builtin != out[j].Builtin {
			return !out[i].Builtin
		}
		if !strings.EqualFold(out[i].Name, out[j].Name) {
			return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
		}
		return out[i].Scope < out[j].Scope
	})
	return out
}

// Names lists the defined names of the workbook.
func (s *Session) Names() ([]NameInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.check(); err != nil {
		return nil, err
	}
	return s.namesInfo(), nil
}

// scopeOf resolves the scope of a name command: "" is the workbook, otherwise a sheet that must exist.
func (s *Session) scopeOf(name string) (int, error) {
	if name == "" {
		return -1, nil
	}
	sh := s.wb.SheetByName(name)
	if sh == nil {
		return 0, fmt.Errorf("invalid-document: there is no sheet named %q", name)
	}
	return sh.ID, nil
}

func (s *Session) findName(name string, scope int) (int, *xlsx.DefinedName) {
	for i, n := range s.wb.Names {
		if strings.EqualFold(n.Name, name) && n.LocalSheet == scope {
			return i, n
		}
	}
	return -1, nil
}

// reevaluateNames makes the formulas that read names see the change: the graph is rebuilt (it follows
// the names) and every formula that uses a name, or calls a function that is not built in, is calculated
// again.
func (s *Session) reevaluateNames(pend *pending) {
	s.rebuildGraph()
	for _, sh := range s.wb.Sheets {
		for k, c := range sh.Cells {
			if c.F == nil || c.F.Node == nil {
				continue
			}
			uses := false
			formula.Walk(c.F.Node, func(x formula.Node) {
				switch t := x.(type) {
				case *formula.Name:
					uses = true
				case *formula.Call:
					if t.Spelling == "" && !isBuiltin(t.Name) {
						uses = true
					}
				}
			})
			if uses {
				pend.roots = append(pend.roots, s.cellID(sh, k))
			}
		}
	}
}

func (s *Session) checkNameCommand(op Op) (scope int, err error) {
	if s.wb.Strict {
		return 0, fmt.Errorf("unsupported: names of a Strict Open XML workbook")
	}
	return s.scopeOf(op.Sheet)
}

func parseNameValue(value string) (formula.Node, string, error) {
	text := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(value), "="))
	if text == "" {
		return nil, "", fmt.Errorf("invalid-document: a name needs what it refers to")
	}
	node, err := formula.Parse(text)
	if err != nil {
		return nil, "", fmt.Errorf("invalid-document: the definition of the name: %w", err)
	}
	return node, formula.Print(node, formula.PrintOptions{File: true}), nil
}

func (s *Session) opDefineName(op Op, rep *report, pend *pending) error {
	scope, err := s.checkNameCommand(op)
	if err != nil {
		return err
	}
	if err := formula.ValidName(op.Name); err != nil {
		return fmt.Errorf("invalid-document: the name %q: %w", op.Name, err)
	}
	if strings.HasPrefix(strings.ToLower(op.Name), "_xlnm.") {
		return fmt.Errorf("invalid-document: names that start with _xlnm. belong to the application")
	}
	node, text, err := parseNameValue(op.Value)
	if err != nil {
		return err
	}
	if len(op.Comment) > 255 {
		return fmt.Errorf("too-large: a name comment has at most 255 characters")
	}
	// A name that is defined by itself would never end.
	selfRef := false
	formula.Walk(node, func(x formula.Node) {
		if nm, ok := x.(*formula.Name); ok && !nm.HasSheet && strings.EqualFold(nm.Name, op.Name) {
			selfRef = true
		}
	})
	if selfRef {
		if call, isCall := node.(*formula.Call); !isCall || call.Name != "LAMBDA" {
			return fmt.Errorf("invalid-document: a name cannot be defined in terms of itself")
		}
	}
	s.touchNames()
	i, old := s.findName(op.Name, scope)
	if old != nil && !op.Force {
		return fmt.Errorf("invalid-document: a name %q exists (repeat with force to replace it)", op.Name)
	}
	if old == nil && len(s.wb.Names) >= MaxNames {
		return fmt.Errorf("too-large: a workbook has at most %d names here", MaxNames)
	}
	if old != nil && strings.HasPrefix(old.Name, "_xlnm.") {
		return fmt.Errorf("invalid-document: this name belongs to the application")
	}
	nn := &xlsx.DefinedName{Name: op.Name, LocalSheet: scope, Text: text, Node: node, Comment: op.Comment}
	if old != nil {
		nn.Hidden, nn.Extra = old.Hidden, old.Extra
		s.wb.Names[i] = nn
	} else {
		s.wb.Names = append(s.wb.Names, nn)
	}
	s.wb.MarkDirty()
	s.reevaluateNames(pend)
	rep.reload = true
	rep.names = true
	return nil
}

func (s *Session) opDeleteName(op Op, rep *report, pend *pending) error {
	scope, err := s.checkNameCommand(op)
	if err != nil {
		return err
	}
	i, n := s.findName(op.Name, scope)
	if n == nil {
		return fmt.Errorf("invalid-document: there is no name %q", op.Name)
	}
	if strings.HasPrefix(n.Name, "_xlnm.") {
		return fmt.Errorf("invalid-document: this name belongs to the application")
	}
	s.touchNames()
	s.wb.Names = append(s.wb.Names[:i:i], s.wb.Names[i+1:]...)
	s.wb.MarkDirty()
	s.reevaluateNames(pend)
	rep.reload = true
	rep.names = true
	return nil
}

func (s *Session) opRenameName(op Op, rep *report, pend *pending) error {
	scope, err := s.checkNameCommand(op)
	if err != nil {
		return err
	}
	_, n := s.findName(op.Name, scope)
	if n == nil {
		return fmt.Errorf("invalid-document: there is no name %q", op.Name)
	}
	if strings.HasPrefix(n.Name, "_xlnm.") || strings.HasPrefix(strings.ToLower(op.NewName), "_xlnm.") {
		return fmt.Errorf("invalid-document: names that start with _xlnm. belong to the application")
	}
	if err := formula.ValidName(op.NewName); err != nil {
		return fmt.Errorf("invalid-document: the name %q: %w", op.NewName, err)
	}
	if n.Node != nil && s.nameInfo(n).Kind == "lambda" && isBuiltin(strings.ToUpper(op.NewName)) {
		return fmt.Errorf("invalid-document: a lambda cannot be named like the function %s", strings.ToUpper(op.NewName))
	}
	if _, other := s.findName(op.NewName, scope); other != nil && other != n {
		return fmt.Errorf("invalid-document: a name %q exists", op.NewName)
	}
	if strings.EqualFold(op.Name, op.NewName) && op.Name == op.NewName {
		return nil
	}
	s.touchNames()
	scopeName := op.Sheet
	oldName, newName := n.Name, op.NewName
	// Which formulas see the name: those of the sheet for a local name; for a global one, those of the
	// sheets that do not have a local name of the same name.
	localOn := map[int]bool{}
	for _, x := range s.wb.Names {
		if strings.EqualFold(x.Name, oldName) && x.LocalSheet >= 0 {
			localOn[x.LocalSheet] = true
		}
	}
	sees := func(sheetID int) bool {
		if scope >= 0 {
			return sheetID == scope
		}
		return !localOn[sheetID]
	}
	rewrite := func(sheetID int, node formula.Node) formula.Node {
		out := node
		if sees(sheetID) {
			out = formula.RenameName(out, oldName, newName, "", isBuiltin)
		}
		if scope >= 0 {
			out = formula.RenameName(out, oldName, newName, scopeName, isBuiltin)
		}
		return out
	}
	s.rewriteAll(func(host *xlsx.Sheet, node formula.Node) formula.Node { return rewrite(host.ID, node) }, pend)
	for _, x := range s.wb.Names {
		if x.Node == nil || x == n {
			continue
		}
		host := x.LocalSheet
		if nn := rewrite(host, x.Node); nn != x.Node {
			x.Node, x.Text = nn, formula.Print(nn, formula.PrintOptions{File: true})
		}
	}
	for _, sh := range s.wb.Sheets {
		s.touchMeta(sh)
		fFn := func(text string) string {
			node, err := formula.Parse(text)
			if err != nil {
				return text
			}
			nn := rewrite(sh.ID, node)
			if nn == node {
				return text
			}
			return formula.Print(nn, formula.PrintOptions{File: true})
		}
		sh.RewriteRawFormulas(fFn)
	}
	n.Name = newName
	s.wb.MarkDirty()
	s.rebuildGraph()
	rep.reload = true
	rep.names = true
	return nil
}
