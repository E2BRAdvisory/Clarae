//go:build js

package main

import (
	"encoding/json"
	"errors"
	"syscall/js"

	"clarae/apps/desktop/internal/officeapi"
	"clarae/apps/desktop/internal/rpc"
)

const (
	officeName = "__claraeOffice" // what the page calls
	readyHook  = "__claraeOfficeReady"
)

// promise runs fn in its own goroutine (a blocking call inside a JavaScript callback would stall the
// event loop) and settles a Promise with its outcome.
func promise(fn func() (any, error)) js.Value {
	var executor js.Func
	executor = js.FuncOf(func(_ js.Value, args []js.Value) any {
		resolve, reject := args[0], args[1]
		go func() {
			defer executor.Release()
			res, err := fn()
			if err != nil {
				reject.Invoke(js.Global().Get("Error").New(err.Error()))
				return
			}
			resolve.Invoke(res)
		}()
		return nil
	})
	return js.Global().Get("Promise").New(executor)
}

// install publishes the module's entry points on globalThis.__claraeOffice (see doc.go).
func install(o *officeapi.Office, d *rpc.Dispatcher) {
	m := js.Global().Get("Object").New()
	m.Set("call", js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) < 3 {
			return promise(func() (any, error) { return nil, errors.New("call(service, method, argsJSON) takes three arguments") })
		}
		service, method, argsJSON := args[0].String(), args[1].String(), args[2].String()
		return promise(func() (any, error) {
			out, err := d.Call(service, method, argsJSON)
			if err != nil {
				return nil, err
			}
			return out, nil
		})
	}))
	m.Set("shutdown", js.FuncOf(func(js.Value, []js.Value) any {
		return promise(func() (any, error) { _ = o.Close(); return js.Undefined(), nil })
	}))
	m.Set("methods", js.FuncOf(func(js.Value, []js.Value) any {
		out, err := json.Marshal(d.Methods())
		if err != nil {
			return "{}"
		}
		return string(out)
	}))
	js.Global().Set(officeName, m)
	if hook := js.Global().Get(readyHook); hook.Type() == js.TypeFunction {
		hook.Invoke()
	}
}

func main() {
	o := officeapi.NewOffice()
	d, err := newDispatcher(o)
	if err != nil {
		panic("expose the office bindings: " + err.Error())
	}
	install(o, d)
	select {} // the module answers calls from JavaScript until the worker is terminated
}
