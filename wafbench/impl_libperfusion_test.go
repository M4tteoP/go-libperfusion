//go:build !wafbench_libinjection_go && !wafbench_go_libinjection

package wafbench

import "github.com/M4tteoP/go-libperfusion"

// libperfusion: translated from WebAssembly with wasm2go by default, or
// called through cgo with the libperfusion_cgo build tag.
func init() {
	register(libperfusion.IsSQLi, libperfusion.IsXSS)
}
