//go:build !js

package main

// The office module runs in the browser only (see doc.go): on any other platform there is nothing
// to run, build it with GOOS=js GOARCH=wasm. The desktop registers the same services in-process.

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "clarae-office runs as WebAssembly only: build with GOOS=js GOARCH=wasm (task wasm-office)")
	os.Exit(2)
}
