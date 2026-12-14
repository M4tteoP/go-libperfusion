//go:build wafbench_go_libinjection

package wafbench

import "github.com/wasilibs/go-libinjection"

// go-libinjection: the C libinjection, translated from WebAssembly with
// wasm2go.
func init() {
	register(libinjection.IsSQLi, libinjection.IsXSS)
}
