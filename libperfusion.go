// Package libperfusion detects SQL injection and cross-site scripting with
// [libperfusion], a Rust port of [libinjection].
//
// The API is the one of [libinjection-go] and [go-libinjection], so that the
// three can be swapped by changing an import.
//
// By default libperfusion is compiled to WebAssembly and translated to Go
// with [wasm2go], which needs neither cgo nor a WebAssembly runtime. With the
// libperfusion_cgo build tag, the natively built library is called through
// cgo instead.
//
// [libperfusion]: https://github.com/alexsnaps/libperfusion
// [libinjection]: https://github.com/libinjection/libinjection
// [libinjection-go]: https://github.com/corazawaf/libinjection-go
// [go-libinjection]: https://github.com/wasilibs/go-libinjection
// [wasm2go]: https://github.com/ncruces/wasm2go
package libperfusion

// fingerprintSize is the size of the buffer libperfusion_sqli writes a
// NUL-terminated fingerprint to.
const fingerprintSize = 8
