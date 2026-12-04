//go:build js

package main

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"syscall/js"
	"testing"
	"time"

	"clarae/apps/desktop/internal/officeapi"
)

// await waits for a JavaScript promise from a Go test.
func await(t *testing.T, p js.Value) (js.Value, error) {
	t.Helper()
	type outcome struct {
		val js.Value
		err error
	}
	ch := make(chan outcome, 1)
	ok := js.FuncOf(func(_ js.Value, args []js.Value) any { ch <- outcome{val: args[0]}; return nil })
	fail := js.FuncOf(func(_ js.Value, args []js.Value) any {
		ch <- outcome{err: jsError(args[0].Get("message").String())}
		return nil
	})
	defer ok.Release()
	defer fail.Release()
	p.Call("then", ok, fail)
	select {
	case o := <-ch:
		return o.val, o.err
	case <-time.After(30 * time.Second):
		t.Fatal("the promise never settled")
		return js.Value{}, nil
	}
}

type jsError string

func (e jsError) Error() string { return string(e) }

func TestOfficeModuleAnswersBindingCallsThroughThePage(t *testing.T) {
	ready := false
	js.Global().Set(readyHook, js.FuncOf(func(js.Value, []js.Value) any { ready = true; return nil }))
	defer js.Global().Delete(readyHook)

	o := officeapi.NewOffice()
	d, err := newDispatcher(o)
	if err != nil {
		t.Fatal(err)
	}
	install(o, d)
	m := js.Global().Get(officeName)
	defer js.Global().Delete(officeName)
	if !ready {
		t.Error("the ready hook was not called")
	}

	res, err := await(t, m.Call("call", "OfficeAPI", "Blank", `["deck"]`))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct{ Data, Ext string }
	if err := json.Unmarshal([]byte(res.String()), &doc); err != nil || doc.Ext != ".pptx" {
		t.Fatalf("Blank returned %q: %v", res.String(), err)
	}
	if raw, err := base64.StdEncoding.DecodeString(doc.Data); err != nil || len(raw) < 100 || string(raw[:2]) != "PK" {
		t.Fatalf("not a package: %v", err)
	}

	// Errors reject with the binding's message; a service of the core is unknown here.
	if _, err := await(t, m.Call("call", "OfficeAPI", "Blank", `["nope"]`)); err == nil || !strings.HasPrefix(err.Error(), "invalid:") {
		t.Fatalf("an unknown kind must reject, got %v", err)
	}
	if _, err := await(t, m.Call("call", "VaultAPI", "ReadNote", `["v","a.md"]`)); err == nil {
		t.Fatal("a service of the core must not be answered by the office module")
	}
	if _, err := await(t, m.Call("call", "OfficeAPI")); err == nil {
		t.Fatal("a call with missing arguments must reject")
	}

	var methods map[string][]string
	if err := json.Unmarshal([]byte(m.Call("methods").String()), &methods); err != nil || len(methods) != len(officeapi.ServiceNames()) || len(methods["OfficeAPI"]) != 2 {
		t.Fatalf("methods() = %v, %v", methods, err)
	}
	for _, name := range officeapi.ServiceNames() {
		if len(methods[name]) == 0 {
			t.Errorf("methods() has no %s", name)
		}
	}
	if _, err := await(t, m.Call("shutdown")); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
}
