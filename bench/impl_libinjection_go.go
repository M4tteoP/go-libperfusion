//go:build bench_libinjection_go

package bench

import "github.com/corazawaf/libinjection-go"

// libinjection-go: the pure Go port of libinjection, Coraza's default.
var (
	isSQLi = libinjection.IsSQLi
	isXSS  = libinjection.IsXSS
)
