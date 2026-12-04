package officeapi

import (
	"encoding/base64"
	"errors"
	"fmt"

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
	s, err := a.o.sessions.Get(id)
	if err != nil {
		return nil, err
	}
	ss, ok := s.(*sheet.Session)
	if !ok {
		return nil, fmt.Errorf("invalid: session %s is not a spreadsheet", id)
	}
	return ss, nil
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
	s, err := a.session(sessionID)
	if err != nil {
		return sheet.Info{}, err
	}
	return s.Info()
}

// SetLocale sets the language ("it", "en") of the formatted text and of the typed input.
func (a *SheetAPI) SetLocale(sessionID, lang string) error {
	s, err := a.session(sessionID)
	if err != nil {
		return err
	}
	s.SetLocale(lang)
	return nil
}

// Query returns the cells of a window of a sheet ("" is the first visible sheet) with their formatted
// text, style index and flags.
func (a *SheetAPI) Query(sessionID, sheetName string, r1, c1, r2, c2 int) ([]sheet.RenderCell, error) {
	s, err := a.session(sessionID)
	if err != nil {
		return nil, err
	}
	cells, err := s.Query(sheetName, sheet.Range{R1: r1, C1: c1, R2: r2, C2: c2})
	if cells == nil && err == nil {
		cells = []sheet.RenderCell{} // an empty range is [], not null, for the UI
	}
	return cells, err
}

// Cell returns what the formula bar shows for a cell.
func (a *SheetAPI) Cell(sessionID, sheetName string, row, col int) (sheet.CellDetail, error) {
	s, err := a.session(sessionID)
	if err != nil {
		return sheet.CellDetail{}, err
	}
	return s.Cell(sheetName, row, col)
}

// Apply runs the commands as one undoable step; if one fails none is applied. The patch holds the
// cells of the window that changed.
func (a *SheetAPI) Apply(sessionID string, ops []sheet.Op, window *sheet.Window) (sheet.Patch, error) {
	s, err := a.session(sessionID)
	if err != nil {
		return sheet.Patch{}, err
	}
	return s.Apply(ops, window)
}

// Undo reverts the last step.
func (a *SheetAPI) Undo(sessionID string, window *sheet.Window) (sheet.Patch, error) {
	s, err := a.session(sessionID)
	if err != nil {
		return sheet.Patch{}, err
	}
	return s.Undo(window)
}

// Redo repeats the last undone step.
func (a *SheetAPI) Redo(sessionID string, window *sheet.Window) (sheet.Patch, error) {
	s, err := a.session(sessionID)
	if err != nil {
		return sheet.Patch{}, err
	}
	return s.Redo(window)
}

// Styles returns the resolved cell formats from the index on (the table only grows).
func (a *SheetAPI) Styles(sessionID string, from int) ([]sheet.StyleDTO, error) {
	s, err := a.session(sessionID)
	if err != nil {
		return nil, err
	}
	styles, err := s.Styles(from)
	if styles == nil && err == nil {
		styles = []sheet.StyleDTO{} // nothing new is [], not null, for the UI
	}
	return styles, err
}

// Layout returns the column widths, row heights, merges and frozen panes of a sheet.
func (a *SheetAPI) Layout(sessionID, sheetName string) (sheet.Layout, error) {
	s, err := a.session(sessionID)
	if err != nil {
		return sheet.Layout{}, err
	}
	return s.Layout(sheetName)
}

// Serialize returns the workbook as XLSX bytes (base64) for VaultAPI.WriteBinary. A read-only
// workbook gives a "read-only:" error.
func (a *SheetAPI) Serialize(sessionID string) (string, error) {
	s, err := a.session(sessionID)
	if err != nil {
		return "", err
	}
	data, err := s.Serialize()
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(data), nil
}

// ExportCSV returns a sheet as CSV text, the way it is displayed.
func (a *SheetAPI) ExportCSV(sessionID, sheetName, delimiter string) (string, error) {
	s, err := a.session(sessionID)
	if err != nil {
		return "", err
	}
	return s.ExportCSV(sheetName, delimOf(delimiter))
}

// Close closes the session (closing twice is not an error).
func (a *SheetAPI) Close(sessionID string) error { return a.o.sessions.Close(sessionID) }
