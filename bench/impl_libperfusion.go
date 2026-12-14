//go:build !bench_libinjection_go && !bench_go_libinjection

package bench

import "github.com/M4tteoP/go-libperfusion"

// libperfusion: translated from WebAssembly with wasm2go by default, or
// called through cgo with the libperfusion_cgo build tag.
var (
	isSQLi = libperfusion.IsSQLi
	isXSS  = libperfusion.IsXSS
)
