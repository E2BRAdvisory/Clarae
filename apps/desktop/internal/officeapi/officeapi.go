// Package officeapi holds the Go services of the document editors (spreadsheet, document, deck,
// technical drawing; ADR-0074). They live apart from internal/app on purpose: internal/app is linked
// into clarae-core.wasm, whose budget has no room for the engines, while the engines go into their own
// module, clarae-office.wasm (cmd/clarae-office). On the desktop one process registers both lists.
//
// internal/app must never import this package or internal/office/... (a test of this package
// enforces it): a service here is bound by the same generator and dispatcher as the others, but the
// two WebAssembly modules answer disjoint sets of services.
//
// The services take and return bytes and ids: they open no file and know no vault. The frontend
// reads and writes the documents through VaultAPI.ReadBinary and VaultAPI.WriteBinary (ADR-0074 §5).
package officeapi

import (
	"encoding/base64"

	"clarae/apps/desktop/internal/office/blank"
	"clarae/apps/desktop/internal/office/session"
)

// Office is what the services share: the open sessions. Create it once per process (NewOffice) and
// pass it to Services.
type Office struct {
	sessions *session.Manager
}

// NewOffice returns an Office with no open session.
func NewOffice() *Office {
	return &Office{sessions: session.NewManager(session.MaxSessions)}
}

// Sessions is the registry the engines open their sessions in.
func (o *Office) Sessions() *session.Manager { return o.sessions }

// Close closes every open session (the end of the process or of the core).
func (o *Office) Close() error { return o.sessions.CloseAll() }

// Services returns the services of the office module, in the order they are bound. The desktop hands
// them to the dispatcher with App.Services(); clarae-office.wasm hands them to its own.
func Services(o *Office) []any {
	// In name order, as the generated office-services.json lists them.
	return []any{NewCadAPI(o), NewDocxAPI(o), NewOfficeAPI(o), NewPptxAPI(o), NewSheetAPI(o)}
}

// ServiceNames are the names of the services Services returns, as the dispatcher and the generated
// bindings call them. Keep it in step with Services (a test does).
func ServiceNames() []string {
	return []string{"CadAPI", "DocxAPI", "OfficeAPI", "PptxAPI", "SheetAPI"}
}

// BlankDocument is a new empty document: its bytes (base64) and the extension with the dot.
type BlankDocument struct {
	Data string `json:"data"` // base64
	Ext  string `json:"ext"`
}

// OfficeAPI is the service of the document editors.
type OfficeAPI struct {
	o *Office
}

// NewOfficeAPI returns the service.
func NewOfficeAPI(o *Office) *OfficeAPI { return &OfficeAPI{o: o} }

// Blank returns a new empty document of the kind ("sheet", "textdoc", "deck" or "cad"). The
// frontend writes it with VaultAPI.WriteBinary (or WriteNote for the DXF) under a name it chooses.
func (a *OfficeAPI) Blank(kind string) (BlankDocument, error) {
	data, ext, err := blank.Blank(kind)
	if err != nil {
		return BlankDocument{}, err
	}
	return BlankDocument{Data: base64.StdEncoding.EncodeToString(data), Ext: ext}, nil
}

// Kinds lists the kinds of document the module can create. It is the placeholder of the
// capabilities the editors will declare (internal/app/capabilities.go) as their engines arrive.
func (a *OfficeAPI) Kinds() []string { return blank.Kinds() }
