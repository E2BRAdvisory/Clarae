package officeapi

import (
	"encoding/base64"
	"errors"
	"fmt"

	"clarae/apps/desktop/internal/office/session"
	"clarae/apps/desktop/internal/office/sheet"
	"clarae/apps/desktop/internal/office/sheet/numfmt"
	"clarae/apps/desktop/internal/office/sheet/xlsx"
)

// SheetOpened is the answer of SheetAPI.Open and ImportCSV. A workbook that cannot be edited opens
// read-only (ReadOnly and Reason). A file that is not an XLSX the editor can read at all (XLS, XLSB,
// ODS, an encrypted package) comes back with ReadOnly, a Reason that starts with "unsupported-format:"
// and no session: the banner offers to open it with the system application.
type SheetOpened struct {
	SessionID string            `json:"sessionId"`
	Name      string            `json:"name"`
	Sheets    []sheet.SheetInfo `json:"sheets"`
	ReadOnly  bool              `json:"readOnly"`
	Reason    string            `json:"reason,omitempty"`
	Date1904  bool              `json:"date1904,omitempty"`
}

// SheetAPI is the service of the spreadsheet editor (ADR-0075 §3). It holds no file: the frontend
// reads the workbook with VaultAPI.ReadBinary, hands it to Open (base64) and writes what Serialize
// returns with VaultAPI.WriteBinary. Rows and columns are 0-based.
type SheetAPI struct {
	o *Office
}

// NewSheetAPI returns the service.
func NewSheetAPI(o *Office) *SheetAPI { return &SheetAPI{o: o} }

func (a *SheetAPI) session(id string) (*sheet.Session, error) {
	return sessionAs[*sheet.Session](a.o.sessions, id, func(session.Session) error {
		return fmt.Errorf("invalid: session %s is not a spreadsheet", id)
	})
}

func (a *SheetAPI) register(s *sheet.Session) (SheetOpened, error) {
	id, err := a.o.sessions.Open(sheet.Kind, s)
	if err != nil {
		_ = s.Close()
		return SheetOpened{}, err
	}
	info, err := s.Info()
	if err != nil {
		_ = a.o.sessions.Close(id)
		return SheetOpened{}, err
	}
	return SheetOpened{SessionID: id, Name: info.Name, Sheets: info.Sheets, ReadOnly: info.ReadOnly, Reason: info.Reason, Date1904: info.Date1904}, nil
}

// Open opens an XLSX workbook given as base64.
func (a *SheetAPI) Open(dataBase64, name string) (SheetOpened, error) {
	data, err := base64.StdEncoding.DecodeString(dataBase64)
	if err != nil {
		return SheetOpened{}, fmt.Errorf("invalid-document: the data is not base64: %w", err)
	}
	s, err := sheet.Open(data, name, sheet.Options{Locale: numfmt.EN})
	if err != nil {
		var u *xlsx.UnsupportedError
		if errors.As(err, &u) {
			return SheetOpened{Name: name, ReadOnly: true, Reason: "unsupported-format: " + u.Reason}, nil
		}
		return SheetOpened{}, err
	}
	return a.register(s)
}

func delimOf(d string) rune {
	switch d {
	case "":
		return ','
	case "\\t", "tab":
		return '\t'
	}
	return []rune(d)[0]
}

// ImportCSV imports delimited text (UTF-8, RFC 4180) into a new workbook with one sheet. The
// delimiter is one character ("," by default, ";" or "\t" for tab).
func (a *SheetAPI) ImportCSV(text, delimiter, name string) (SheetOpened, error) {
	s, err := sheet.OpenCSV([]byte(text), delimOf(delimiter), name, sheet.Options{Locale: numfmt.EN})
	if err != nil {
		return SheetOpened{}, err
	}
	return a.register(s)
}

// Info describes the open workbook.
func (a *SheetAPI) Info(sessionID string) (sheet.Info, error) {
	return withSession(a.session, sessionID, (*sheet.Session).Info)
}

// SetLocale sets the language ("it", "en") of the formatted text and of the typed input.
func (a *SheetAPI) SetLocale(sessionID, lang string) error {
	_, err := withSession(a.session, sessionID, func(s *sheet.Session) (struct{}, error) {
		s.SetLocale(lang)
		return struct{}{}, nil
	})
	return err
}

// Query returns the cells of a window of a sheet ("" is the first visible sheet) with their formatted
// text, style index and flags.
func (a *SheetAPI) Query(sessionID, sheetName string, r1, c1, r2, c2 int) ([]sheet.RenderCell, error) {
	cells, err := withSession(a.session, sessionID, func(s *sheet.Session) ([]sheet.RenderCell, error) {
		return s.Query(sheetName, sheet.Range{R1: r1, C1: c1, R2: r2, C2: c2})
	})
	if cells == nil && err == nil {
		cells = []sheet.RenderCell{} // an empty range is [], not null, for the UI
	}
	return cells, err
}

// QueryFormulas is Query with the "show formulas" view: with formulas set, the cells that have a formula
// carry its text with the leading "=" (kind "s") instead of their value. Apply, Undo and Redo give the same
// view when their window has formulas set.
func (a *SheetAPI) QueryFormulas(sessionID, sheetName string, r1, c1, r2, c2 int, formulas bool) ([]sheet.RenderCell, error) {
	cells, err := withSession(a.session, sessionID, func(s *sheet.Session) ([]sheet.RenderCell, error) {
		return s.QueryFormulas(sheetName, sheet.Range{R1: r1, C1: c1, R2: r2, C2: c2}, formulas)
	})
	if cells == nil && err == nil {
		cells = []sheet.RenderCell{}
	}
	return cells, err
}

// Names lists the defined names of the workbook (scope, definition, comment, kind). The commands
// defineName, deleteName and renameName of Apply change them and answer with the new list in Patch.Names.
func (a *SheetAPI) Names(sessionID string) ([]sheet.NameInfo, error) {
	return withSession(a.session, sessionID, (*sheet.Session).Names)
}

// ValidationList returns the items of the drop-down list of a cell that has a list validation (empty for
// a cell with another rule or none).
func (a *SheetAPI) ValidationList(sessionID, sheetName string, row, col int) (sheet.ValidationChoices, error) {
	return withSession(a.session, sessionID, func(s *sheet.Session) (sheet.ValidationChoices, error) {
		return s.ValidationList(sheetName, row, col)
	})
}

// CheckValue tells whether the text a user typed in a cell satisfies its data validation; when it does
// not, the answer says which alert to show.
func (a *SheetAPI) CheckValue(sessionID, sheetName string, row, col int, input string) (sheet.CheckResult, error) {
	return withSession(a.session, sessionID, func(s *sheet.Session) (sheet.CheckResult, error) {
		return s.CheckValue(sheetName, row, col, input)
	})
}

// InvalidCells lists the cells of a sheet (or of the range, if given) whose content breaks their data
// validation: the cells to circle.
func (a *SheetAPI) InvalidCells(sessionID, sheetName string, r *sheet.Range) ([]sheet.CellPos, error) {
	return withSession(a.session, sessionID, func(s *sheet.Session) ([]sheet.CellPos, error) {
		return s.InvalidCells(sheetName, r)
	})
}

// CfRules lists the conditional formatting rules of a sheet that apply to the range (all of them if it is
// nil), strongest first; Unsupported counts the rules of the extension list that are kept and not evaluated.
func (a *SheetAPI) CfRules(sessionID, sheetName string, r *sheet.Range) (sheet.CfRuleSet, error) {
	return withSession(a.session, sessionID, func(s *sheet.Session) (sheet.CfRuleSet, error) {
		return s.CfRules(sheetName, r)
	})
}

// Notes lists the notes and the threaded comments of a sheet with their cells.
func (a *SheetAPI) Notes(sessionID, sheetName string) ([]sheet.NoteInfo, error) {
	return withSession(a.session, sessionID, func(s *sheet.Session) ([]sheet.NoteInfo, error) {
		return s.Notes(sheetName)
	})
}

// Cell returns what the formula bar shows for a cell.
func (a *SheetAPI) Cell(sessionID, sheetName string, row, col int) (sheet.CellDetail, error) {
	return withSession(a.session, sessionID, func(s *sheet.Session) (sheet.CellDetail, error) {
		return s.Cell(sheetName, row, col)
	})
}

// Apply runs the commands as one undoable step; if one fails none is applied. The patch holds the
// cells of the window that changed.
func (a *SheetAPI) Apply(sessionID string, ops []sheet.Op, window *sheet.Window) (sheet.Patch, error) {
	return withSession(a.session, sessionID, func(s *sheet.Session) (sheet.Patch, error) {
		return s.Apply(ops, window)
	})
}

// Undo reverts the last step.
func (a *SheetAPI) Undo(sessionID string, window *sheet.Window) (sheet.Patch, error) {
	return withSession(a.session, sessionID, func(s *sheet.Session) (sheet.Patch, error) {
		return s.Undo(window)
	})
}

// Redo repeats the last undone step.
func (a *SheetAPI) Redo(sessionID string, window *sheet.Window) (sheet.Patch, error) {
	return withSession(a.session, sessionID, func(s *sheet.Session) (sheet.Patch, error) {
		return s.Redo(window)
	})
}

// Styles returns the resolved cell formats from the index on (the table only grows).
func (a *SheetAPI) Styles(sessionID string, from int) ([]sheet.StyleDTO, error) {
	styles, err := withSession(a.session, sessionID, func(s *sheet.Session) ([]sheet.StyleDTO, error) {
		return s.Styles(from)
	})
	if styles == nil && err == nil {
		styles = []sheet.StyleDTO{} // nothing new is [], not null, for the UI
	}
	return styles, err
}

// Layout returns the column widths, row heights, merges and frozen panes of a sheet.
func (a *SheetAPI) Layout(sessionID, sheetName string) (sheet.Layout, error) {
	return withSession(a.session, sessionID, func(s *sheet.Session) (sheet.Layout, error) {
		return s.Layout(sheetName)
	})
}

// Find lists the cells that match the query, in reading order (sheets in workbook order, rows, then
// columns). See sheet.FindQuery for what is compared; the replace command (Apply) takes the same query.
func (a *SheetAPI) Find(sessionID string, query sheet.FindQuery) ([]sheet.CellRef, error) {
	return withSession(a.session, sessionID, func(s *sheet.Session) ([]sheet.CellRef, error) {
		return s.Find(query)
	})
}

// Functions lists the functions the engine evaluates: name, category, signature and the number of
// arguments the signature documents, sorted by name. The descriptions are the interface's.
func (a *SheetAPI) Functions() []sheet.FuncInfo { return sheet.Functions() }

// FilterValues lists the distinct values of a column of the auto filter of a sheet with their counts,
// for the drop-down list of its button.
func (a *SheetAPI) FilterValues(sessionID, sheetName string, col int) (sheet.FilterValueList, error) {
	return withSession(a.session, sessionID, func(s *sheet.Session) (sheet.FilterValueList, error) {
		return s.FilterValues(sheetName, col)
	})
}

// Charts lists the charts of the workbook (ADR-0081): id, sheet, anchor and model, with the values of the
// series calculated from the cells. The commands addChart, setChart, moveChart and deleteChart of Apply
// change them and answer with Patch.chartsChanged; read the list again then.
func (a *SheetAPI) Charts(sessionID string) ([]sheet.ChartInfo, error) {
	return withSession(a.session, sessionID, (*sheet.Session).Charts)
}

// ChartData reads one chart again with the values its ranges hold now (call it after the cells it plots
// changed).
func (a *SheetAPI) ChartData(sessionID, chartID string) (sheet.ChartInfo, error) {
	return withSession(a.session, sessionID, func(s *sheet.Session) (sheet.ChartInfo, error) {
		return s.ChartData(chartID)
	})
}

// Sparklines lists the sparkline groups of a sheet ("" is the first visible sheet) with their style and,
// for each sparkline, the cell it is drawn in and the values of its range. They are read-only: the engine
// shows them and moves them with their cells.
func (a *SheetAPI) Sparklines(sessionID, sheetName string) (sheet.SparklineSet, error) {
	return withSession(a.session, sessionID, func(s *sheet.Session) (sheet.SparklineSet, error) {
		return s.Sparklines(sheetName)
	})
}

// Pivots lists the pivot tables of a sheet (all those of the workbook for ""): the model with its fields,
// areas, value functions and filters, the source and Stale (the source changed after the last refresh). A
// pivot the engine does not recompute carries readOnlyReason; its cells are shown as the file has them.
// The commands addPivot, setPivot, refreshPivot and deletePivot of Apply change them and answer with
// Patch.pivotsChanged.
func (a *SheetAPI) Pivots(sessionID, sheetName string) ([]sheet.PivotInfo, error) {
	return withSession(a.session, sessionID, func(s *sheet.Session) ([]sheet.PivotInfo, error) {
		return s.Pivots(sheetName)
	})
}

// Serialize returns the workbook as XLSX bytes (base64) for VaultAPI.WriteBinary. A read-only
// workbook gives a "read-only:" error.
func (a *SheetAPI) Serialize(sessionID string) (string, error) {
	return withSession(a.session, sessionID, func(s *sheet.Session) (string, error) {
		data, err := s.Serialize()
		if err != nil {
			return "", err
		}
		return base64.StdEncoding.EncodeToString(data), nil
	})
}

// ExportCSV returns a sheet as CSV text, the way it is displayed.
func (a *SheetAPI) ExportCSV(sessionID, sheetName, delimiter string) (string, error) {
	return withSession(a.session, sessionID, func(s *sheet.Session) (string, error) {
		return s.ExportCSV(sheetName, delimOf(delimiter))
	})
}

// Close closes the session (closing twice is not an error).
func (a *SheetAPI) Close(sessionID string) error { return a.o.sessions.Close(sessionID) }
