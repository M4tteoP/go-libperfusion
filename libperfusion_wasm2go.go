//go:build !libperfusion_cgo

package libperfusion

import (
	"bytes"
	"runtime"
	"sync"

	wasm2go "github.com/M4tteoP/go-libperfusion/internal/wasm"
)

// IsSQLi reports whether input is a SQL injection, and its fingerprint if so.
func IsSQLi(input string) (bool, string) {
	if len(input) == 0 {
		return false, ""
	}
	pooled, _ := abiPool.Get().(*pooledABI)
	defer abiPool.Put(pooled)
	abi := pooled.abi

	sPtr := abi.write(input, fingerprintSize)
	fpPtr := sPtr + uint32(len(input))

	if abi.mod.Xlibperfusion_sqli(int32(sPtr), int32(len(input)), int32(fpPtr)) == 0 {
		return false, ""
	}

	fp := abi.memory()[fpPtr : fpPtr+fingerprintSize]
	if nullIdx := bytes.IndexByte(fp, 0); nullIdx != -1 {
		fp = fp[:nullIdx]
	}

	return true, string(fp)
}

// IsXSS reports whether input is a cross-site scripting attack.
func IsXSS(input string) bool {
	if len(input) == 0 {
		return false
	}
	pooled, _ := abiPool.Get().(*pooledABI)
	defer abiPool.Put(pooled)
	abi := pooled.abi

	sPtr := abi.write(input, 0)

	return abi.mod.Xlibperfusion_xss(int32(sPtr), int32(len(input))) != 0
}

// abiPool hands out module instances. A sync.Pool lets go of what it holds
// when the garbage collector runs, and an instance is costly to make anew:
// its memory is allocated, cleared and initialized each time. Under a load
// that collects often, as a WAF's does, that would be paid over and over. So
// the pool holds handles, and when it drops one, the instance behind it goes
// to idle, where the next handle finds it.
var abiPool = sync.Pool{
	New: func() any {
		abi := takeIdle()
		if abi == nil {
			mod := wasm2go.New()
			abi = &libperfusionABI{
				mod:    mod,
				bufPtr: uint32(len(*mod.Xmemory().Slice())),
			}
		}
		pooled := &pooledABI{abi: abi}
		runtime.AddCleanup(pooled, keepIdle, abi)
		return pooled
	},
}

// pooledABI is a handle to a module instance, for abiPool.
type pooledABI struct {
	abi *libperfusionABI
}

// idle holds the instances whose handles abiPool has dropped.
var idle struct {
	sync.Mutex

	abis []*libperfusionABI
}

// maxIdleMemory is the most memory an instance kept in idle can have. One
// that grew past it, for a large input, is left to the garbage collector.
const maxIdleMemory = 4 << 20

func takeIdle() *libperfusionABI {
	idle.Lock()
	defer idle.Unlock()

	n := len(idle.abis)
	if n == 0 {
		return nil
	}
	abi := idle.abis[n-1]
	idle.abis[n-1] = nil
	idle.abis = idle.abis[:n-1]
	return abi
}

func keepIdle(abi *libperfusionABI) {
	if len(abi.memory()) > maxIdleMemory {
		return
	}

	idle.Lock()
	defer idle.Unlock()

	// As many as can be in use at once, and as many again that the pool may
	// be holding.
	if len(idle.abis) < 2*runtime.GOMAXPROCS(0) {
		idle.abis = append(idle.abis, abi)
	}
}

// wasmPageSize is the size of a WebAssembly memory page.
const wasmPageSize = 1 << 16

// maxPages is the most pages a 32-bit WebAssembly memory can have.
const maxPages = 1 << 16

// libperfusionABI is a module instance along with a buffer in its memory that
// is reused across calls to pass input. Each instance has its own memory, so
// an instance must only be used by one goroutine at a time.
//
// The module needs no allocator and so has none: it never uses memory past
// its initial size. The buffer is whatever the memory has been grown by, from
// bufPtr to its end, which lets it be extended in place.
type libperfusionABI struct {
	mod *wasm2go.Module

	bufPtr uint32
}

// memory returns the current module memory. It must be fetched again after
// growing it, which reallocates it.
func (abi *libperfusionABI) memory() []byte {
	return *abi.mod.Xmemory().Slice()
}

// write copies s to the buffer, growing it to hold s and extra more bytes
// after it, and returns the address of the copy.
func (abi *libperfusionABI) write(s string, extra int) uint32 {
	mem := abi.memory()
	if need := int(abi.bufPtr) + len(s) + extra; need > len(mem) {
		pages := (need - len(mem) + wasmPageSize - 1) / wasmPageSize
		if abi.mod.Xmemory().Grow(int64(pages), maxPages) == -1 {
			panic("libperfusion: input too large for wasm memory")
		}
		mem = abi.memory()
	}
	copy(mem[abi.bufPtr:], s)
	return abi.bufPtr
}
