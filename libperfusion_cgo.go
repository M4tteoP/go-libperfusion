//go:build libperfusion_cgo

package libperfusion

/*
#cgo LDFLAGS: -L${SRCDIR}/buildtools/libperfusion/target/release -Wl,-rpath,${SRCDIR}/buildtools/libperfusion/target/release -lperfusion
#cgo noescape libperfusion_sqli
#cgo nocallback libperfusion_sqli
#cgo noescape libperfusion_xss
#cgo nocallback libperfusion_xss

#include <stddef.h>

// The C ABI of buildtools/libperfusion.
int libperfusion_sqli(void* s, size_t len, void* fp);
int libperfusion_xss(void* s, size_t len);
*/
import "C"

import (
	"bytes"
	"runtime"
	"unsafe"
)

// IsSQLi reports whether input is a SQL injection, and its fingerprint if so.
func IsSQLi(input string) (bool, string) {
	if len(input) == 0 {
		return false, ""
	}

	var fp [fingerprintSize]byte

	//nolint:gocritic // underef is reported in what cgo generates for &fp[0], not in this code.
	res := C.libperfusion_sqli(unsafe.Pointer(unsafe.StringData(input)), C.size_t(len(input)), unsafe.Pointer(&fp[0]))
	runtime.KeepAlive(input)
	if res == 0 {
		return false, ""
	}

	b := fp[:]
	if nullIdx := bytes.IndexByte(b, 0); nullIdx != -1 {
		b = b[:nullIdx]
	}

	return true, string(b)
}

// IsXSS reports whether input is a cross-site scripting attack.
func IsXSS(input string) bool {
	if len(input) == 0 {
		return false
	}

	res := C.libperfusion_xss(unsafe.Pointer(unsafe.StringData(input)), C.size_t(len(input)))
	runtime.KeepAlive(input)

	return res != 0
}
