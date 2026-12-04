// Command clarae-office is the second WebAssembly module of the vault workbench (ADR-0074 §6): the
// document engines (spreadsheet, document, deck, technical drawing) of internal/office, exposed
// through internal/officeapi with the same dispatcher (internal/rpc) and the same call protocol as
// clarae-core. Build it with GOOS=js GOARCH=wasm (task wasm-office); on any other platform the
// binary only prints how to build it (main_other.go).
//
// # Two modules, one API
//
// clarae-core.wasm answers the services of App.Services(), clarae-office.wasm those of
// officeapi.Services(): disjoint sets (a test of internal/officeapi checks it, and that together they
// are exactly the generated bindings). The generated bindings do not tell them apart: the frontend
// calls window.go.app.OfficeAPI.Blank like any other binding. The web host knows where a call goes
// from the list of the office services that the bindings generator writes
// (packages/workbench/wailsjs/go/office-services.json, and OFFICE_SERVICES in the generated core client,
// web/src/workbench/core.gen.ts). On the desktop one process registers both lists (main.go).
//
// The page loads this module in a Web Worker of its own, lazily, on the first open of a document of one
// of these types, so a user who never opens one never downloads it. The module touches no file and
// no network and needs no host (it has no __claraeHost): documents come in and go out as bytes
// through the calls, and the core (VaultAPI.ReadBinary and WriteBinary) reads and writes them.
//
// # JavaScript globals
//
// The same shape as the core's, under distinct names so that both can live in one realm in tests:
//
//   - __claraeOfficeReady, an optional function set by the worker; the module calls it once
//     __claraeOffice is installed.
//   - __claraeOffice, installed by the module (office_js.go, install), with the methods below.
//
// The methods of __claraeOffice:
//
//	call(service, method, argsJSON) -> Promise<string>  one binding call
//	shutdown() -> Promise<void>   closes every open session
//	methods()  -> string          JSON {service: [method, ...]}
//
// There is no start or domReady: the module has no state to restore and emits no event.
//
// # Calls and errors
//
// As in clarae-core: a call names the service struct and the method as Wails does ("OfficeAPI",
// "Blank") and passes the arguments as a JSON array; the result is the JSON of the method's first
// return value. Every call runs in its own goroutine and returns a Promise; an error, an unknown
// service or method, bad arguments or a panic reject it with a JavaScript Error whose message is
// err.Error().
package main
