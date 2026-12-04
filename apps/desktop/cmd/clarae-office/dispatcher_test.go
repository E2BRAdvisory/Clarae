package main

import (
	"reflect"
	"sort"
	"testing"

	"github.com/rs/zerolog"

	"clarae/apps/desktop/internal/app"
	"clarae/apps/desktop/internal/officeapi"
)

// The module answers the services of the office module and nothing of the core's: the two
// WebAssembly modules are disjoint (ADR-0074 §6).
func TestDispatcherExposesOnlyTheOfficeServices(t *testing.T) {
	d, err := newDispatcher(officeapi.NewOffice())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for name := range d.Methods() {
		got = append(got, name)
	}
	sort.Strings(got)
	want := append([]string(nil), officeapi.ServiceNames()...)
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("services %v, want %v", got, officeapi.ServiceNames())
	}
	for _, s := range app.New(app.Options{Logger: zerolog.Nop(), Version: "test"}).Services() {
		name := reflect.TypeOf(s).Elem().Name()
		if _, ok := d.Methods()[name]; ok {
			t.Errorf("%s of the core is exposed by the office module", name)
		}
	}
	out, err := d.Call("OfficeAPI", "Kinds", "[]")
	if err != nil || out != `["cad","deck","sheet","textdoc"]` {
		t.Fatalf("Kinds = %s, %v", out, err)
	}
}
