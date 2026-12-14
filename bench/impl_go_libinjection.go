//go:build bench_go_libinjection

package bench

import "github.com/wasilibs/go-libinjection"

// go-libinjection: the C libinjection, translated from WebAssembly with
// wasm2go.
var (
	isSQLi = libinjection.IsSQLi
	isXSS  = libinjection.IsXSS
)
