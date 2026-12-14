# go-libperfusion

go-libperfusion makes [libperfusion][1], a Rust port of [libinjection][2], callable from Go, for
use with [Coraza][6] and eventually [coraza-wasilibs][7]. It has the API of [libinjection-go][3]
and [go-libinjection][4], so any of the three can replace another by changing an import.

By default, libperfusion is compiled to WebAssembly and then translated to Go with [wasm2go][5].
The result is plain Go: it needs no cgo, no WebAssembly runtime and no dependency. With a build
tag, the natively built library is called through cgo instead.

## Results

In short:

* Translated with wasm2go, libperfusion is faster than go-libinjection translated with wasm2go
  on every workload, and faster than libinjection-go on most XSS ones but not on SQLi.
* Through cgo, libperfusion is the fastest of the five on all sixteen workloads. It takes 0.23x
  to 0.78x of the time of the C libinjection through cgo, and 0.23x to 0.62x of
  libinjection-go's.
* In Coraza with the [CoreRuleSet][8], none of it shows: detection is under 1% of the time of a
  request.

The numbers are medians of ten rounds on a Google Cloud `c3-standard-8` (Intel Xeon Platinum 8481C,
8 vCPUs, x86-64, Debian 13) with Go 1.27.4, Rust 1.100.1 and GCC 14.2. The raw results are in
[results](results/README.md).

Six implementations are compared:

| Implementation               | What it is                             | How it runs in a Go program   |
| ---------------------------- | -------------------------------------- | ----------------------------- |
| libinjection-go (pure Go)    | Go port of libinjection, v0.3.7        | Native Go, Coraza's default   |
| go-libinjection (C, wasm2go) | C libinjection 4.0.3, v0.7.1           | C to WebAssembly to Go        |
| libperfusion (Rust, wasm2go) | This package, by default               | Rust to WebAssembly to Go     |
| go-libinjection (C, cgo)     | The same v0.7.1, `libinjection_cgo`    | Native library, through cgo   |
| libperfusion (Rust, cgo)     | This package, `libperfusion_cgo`       | Native library, through cgo   |
| libperfusion (native Rust)   | libperfusion called from Rust          | It does not: a reference only |

The C library behind go-libinjection's cgo mode is built with `--enable-optimize`, which is not
its default: without it or `CFLAGS`, its `./configure` builds at `-O0`.

Times are in nanoseconds per call. In the ratio tables libperfusion is always the numerator:
below 1x it is the faster of the two.

### XSS

| Workload | libinjection-go (pure Go) | go-libinjection (C, wasm2go) | libperfusion (Rust, wasm2go) | go-libinjection (C, cgo) | libperfusion (Rust, cgo) | libperfusion (native Rust) |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| attack-samples | 177 | 400 | 136 | 205 | 90.0 | 61.3 |
| benign-samples | 597 | 790 | 496 | 506 | 263 | 239 |
| attack-29B | 126 | 114 | 71.0 | 93.8 | 60.3 | 35.0 |
| benign-21B | 385 | 397 | 253 | 277 | 139 | 141 |
| prose-4KB | 30,485 | 59,587 | 35,036 | 31,961 | 16,227 | 19,828 |
| json-4KB | 23,754 | 24,353 | 13,708 | 26,912 | 8,030 | 6,405 |
| base64-4KB | 12,011 | 16,308 | 9,918 | 13,775 | 3,160 | 3,427 |
| json-64KB | 369,780 | 392,023 | 220,779 | 425,706 | 123,927 | 101,649 |

| Workload | libperfusion (wasm2go) / go-libinjection (C, wasm2go) | libperfusion (wasm2go) / libinjection-go (pure Go) | libperfusion (wasm2go) / go-libinjection (C, cgo) | libperfusion (cgo) / go-libinjection (C, cgo) | libperfusion (wasm2go) / native Rust |
| --- | ---: | ---: | ---: | ---: | ---: |
| attack-samples | 0.34x | 0.76x | 0.66x | 0.44x | 2.21x |
| benign-samples | 0.63x | 0.83x | 0.98x | 0.52x | 2.08x |
| attack-29B | 0.62x | 0.56x | 0.76x | 0.64x | 2.03x |
| benign-21B | 0.64x | 0.66x | 0.91x | 0.50x | 1.80x |
| prose-4KB | 0.59x | 1.15x | 1.10x | 0.51x | 1.77x |
| json-4KB | 0.56x | 0.58x | 0.51x | 0.30x | 2.14x |
| base64-4KB | 0.61x | 0.83x | 0.72x | 0.23x | 2.89x |
| json-64KB | 0.56x | 0.60x | 0.52x | 0.29x | 2.17x |

* Against go-libinjection translated with wasm2go, libperfusion translated with wasm2go is faster
  on all eight workloads, at 0.34x to 0.64x of its time.
* Against libinjection-go, it is faster on seven, at 0.56x to 0.83x, and slower on 4 KB of prose,
  at 1.15x.
* Against go-libinjection through cgo, it is still faster on seven, at 0.51x to 0.98x, and slower
  on 4 KB of prose, at 1.10x.
* cgo against cgo, libperfusion takes 0.23x to 0.64x of the C library's time.
* go-libinjection through cgo is not ahead of libinjection-go here: it is 5% to 16% slower on
  five workloads and 15% to 28% faster on three.
* The translation to Go costs libperfusion 1.8x to 2.9x over native Rust.
* Through cgo, libperfusion takes 0.26x to 0.53x of libinjection-go's time.

### SQLi

| Workload | libinjection-go (pure Go) | go-libinjection (C, wasm2go) | libperfusion (Rust, wasm2go) | go-libinjection (C, cgo) | libperfusion (Rust, cgo) | libperfusion (native Rust) |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| attack-samples | 1,518 | 2,519 | 1,533 | 1,462 | 733 | 652 |
| benign-samples | 1,050 | 2,266 | 1,180 | 1,501 | 650 | 597 |
| attack-59B | 1,654 | 2,460 | 1,390 | 1,394 | 630 | 561 |
| benign-21B | 499 | 852 | 437 | 548 | 212 | 161 |
| prose-4KB | 1,270 | 3,583 | 2,414 | 978 | 389 | 345 |
| json-4KB | 1,030 | 2,530 | 1,850 | 895 | 489 | 436 |
| base64-4KB | 19,592 | 29,560 | 10,651 | 10,140 | 4,594 | 4,284 |
| json-64KB | 2,080 | 19,357 | 15,922 | 1,604 | 1,247 | 1,170 |

| Workload | libperfusion (wasm2go) / go-libinjection (C, wasm2go) | libperfusion (wasm2go) / libinjection-go (pure Go) | libperfusion (wasm2go) / go-libinjection (C, cgo) | libperfusion (cgo) / go-libinjection (C, cgo) | libperfusion (wasm2go) / native Rust |
| --- | ---: | ---: | ---: | ---: | ---: |
| attack-samples | 0.61x | 1.01x | 1.05x | 0.50x | 2.35x |
| benign-samples | 0.52x | 1.12x | 0.79x | 0.43x | 1.98x |
| attack-59B | 0.56x | 0.84x | 1.00x | 0.45x | 2.48x |
| benign-21B | 0.51x | 0.88x | 0.80x | 0.39x | 2.72x |
| prose-4KB | 0.67x | 1.90x | 2.47x | 0.40x | 7.00x |
| json-4KB | 0.73x | 1.80x | 2.07x | 0.55x | 4.24x |
| base64-4KB | 0.36x | 0.54x | 1.05x | 0.45x | 2.49x |
| json-64KB | 0.82x | 7.66x | 9.92x | 0.78x | 13.61x |

* Against go-libinjection translated with wasm2go, libperfusion translated with wasm2go is faster
  on all eight workloads, at 0.36x to 0.82x of its time.
* Against libinjection-go there is no clear winner. libperfusion is faster on the two short
  inputs and on base64, at 0.54x to 0.88x, level on the attack samples, slower on the benign
  ones, at 1.12x, and much slower on long benign prose and JSON: 1.80x, 1.90x and 7.66x.
* Against go-libinjection through cgo it is faster on the benign samples and the short benign
  input, at 0.79x and 0.80x, level on three, at 1.00x to 1.05x, and slower on long benign prose
  and JSON: 2.07x, 2.47x and 9.92x.
* Those long inputs are mostly a search for a byte. Go's is assembly that uses SIMD, and wasm2go
  has no SIMD, which is also why they are 4x to 14x off native Rust.
* cgo against cgo, libperfusion takes 0.39x to 0.78x of the C library's time.
* go-libinjection through cgo is faster than libinjection-go on six workloads, at 0.52x to 0.96x,
  and slower on the benign samples and the short benign input, at 1.43x and 1.10x.
* Through cgo, libperfusion is faster than libinjection-go on all eight, at 0.23x to 0.62x.

### In Coraza with CRS

Inside Coraza with the CoreRuleSet these differences do not show: detection is under 1% of the
time of a request there, and regular expressions are most of the rest. The `wafbench` module
measures it, and its results are with the [others](results/README.md).

## What it means for coraza-wasilibs

* If coraza-wasilibs keeps a libinjection built through WebAssembly, libperfusion is the faster
  one, on all sixteen workloads. It is not a replacement yet: see [Status](#status).
* Against Coraza's default, libinjection-go, the picture is the one coraza-wasilibs already has
  with go-libinjection: ahead on XSS, not on SQLi. It would be registered for `detectXSS` at
  most.
* go-libinjection translated with wasm2go, which coraza-wasilibs registers for `detectXSS`, is
  not ahead of libinjection-go v0.3.7 on XSS any more. It is faster on one of the eight
  workloads, at 0.90x, and takes 1.03x to 2.26x on the other seven.
* The C library through cgo is not the fastest way to run this detection from Go. On XSS it is
  slower than libinjection-go on five of eight workloads. libperfusion through cgo takes about
  half its time, and is the fastest of all on every workload.
* Whoever links the C library through cgo should check how it was configured. Without
  `--enable-optimize` or `CFLAGS` it is an `-O0` build, about half as fast.
* A user of Coraza would see none of this, since detection is under 1% of a request. Speed
  alone is no reason to change what coraza-wasilibs registers.

## Status

This is an experiment, not something to protect an application with yet.

* libperfusion has no release. It is pinned to commit `3fa32bd`, which follows libinjection 4.0.0
  (`d88a8f8`) and so lacks the fixes of libinjection 4.0.1 to 4.0.3.
* Only speed is compared here, not what each implementation detects.

## Usage

```shell
go get github.com/M4tteoP/go-libperfusion
```

```go
package main

import (
	"fmt"

	"github.com/M4tteoP/go-libperfusion"
)

func main() {
	detected, fingerprint := libperfusion.IsSQLi("1' OR '1'='1")
	fmt.Println(detected, fingerprint) // true s&sos

	fmt.Println(libperfusion.IsXSS("<script>alert(1)</script>")) // true
}
```

### cgo

The `libperfusion_cgo` build tag calls the native library through cgo instead. That takes a Rust
toolchain and a checkout of this repository, because the package links the library from where it
is built:

```shell
go run ./build cgo-lib
go test -tags libperfusion_cgo ./...
```

The library is a shared one, `buildtools/libperfusion/target/release/libperfusion.so`
(`libperfusion.dylib` on macOS). An application reaches the checkout with a `replace` directive in
its `go.mod`.

The native build turns on libperfusion's `std` feature, which searches for bytes with AVX2 where
an x86-64 processor has it. In the cgo build on a machine of the same type, that made SQLi on
long benign prose and JSON faster, at 0.78x to 0.93x of the time without it, and changed nothing
else by more than 4%.

## How it is measured

Each detection, SQLi and XSS, goes through these workloads:

* `attack-samples`: libinjection's sample corpora of attacks, 85,802 inputs for SQLi and 81,431
  for XSS.
* `benign-samples`: the 423 inputs libinjection keeps as false positives to avoid.
* `attack-59B` (SQLi), `attack-29B` (XSS) and `benign-21B`: single short inputs.
* `prose-4KB`, `json-4KB`, `base64-4KB` and `json-64KB`: long benign inputs, where a search for a
  quote or a `<` can run to the end.

A benchmark iteration checks one input, so a time is that of one call.

```shell
go run ./build bench-all
go run ./build bench-table
go run ./build wafbench-all
go run ./build wafbench-table
```

`bench-all` downloads the corpora, runs every implementation ten times, taking turns so that
whatever else the machine is doing weighs on all of them alike, and compares them with benchstat.
It needs a Rust toolchain, and a C compiler with autoconf, automake and libtool to build the C
libinjection. `bench-table` prints the medians as the Markdown tables above.

`wafbench-all` does the same inside Coraza v3.8.1, with libinjection-go raised to v0.3.7 and
CoreRuleSet v4.25.0, replacing the `detectSQLi` and `detectXSS` operators the way
coraza-wasilibs does.

## Development

Everything goes through `go run ./build <task>`:

| Task             | What it does                                                            |
| ---------------- | ----------------------------------------------------------------------- |
| `wasm`           | Builds libperfusion to WebAssembly and translates it to Go, with Docker |
| `cgo-lib`        | Builds the native library that the cgo mode links                       |
| `libinjection-lib` | Builds the C libinjection that go-libinjection's cgo mode links       |
| `test`           | Runs the tests, in the mode `LIBPERFUSION_TEST_MODE` names              |
| `check`          | Runs the linters and the tests                                          |
| `bench-all`      | Benchmarks every implementation                                         |
| `bench-table`    | Prints the results of `bench-all` as Markdown tables                    |
| `wafbench-all`   | Benchmarks Coraza with every implementation                             |
| `wafbench-table` | Prints the results of `wafbench-all` as Markdown tables                 |

`LIBPERFUSION_TEST_MODE` is `wasm2go`, the default, or `cgo`.

The Rust side is `buildtools/libperfusion`, a small crate that gives libperfusion a C ABI
mirroring libinjection's. Built for WebAssembly it has no imports, so the Go translation in
`internal/wasm` stands alone. To follow a newer libperfusion, change the commit in its
`Cargo.toml`, run `cargo update` there and then `go run ./build wasm`.

## License

BSD 3-Clause, the same as libperfusion and libinjection: see [LICENSE](LICENSE).

The `wafbench` module is adapted from [coraza-wasilibs][7] and its `coraza.conf-recommended`
comes from [Coraza][6]. Both are under the Apache License 2.0, and so is the module: see
[wafbench/LICENSE](wafbench/LICENSE).

[1]: https://github.com/alexsnaps/libperfusion
[2]: https://github.com/libinjection/libinjection
[3]: https://github.com/corazawaf/libinjection-go
[4]: https://github.com/wasilibs/go-libinjection
[5]: https://github.com/ncruces/wasm2go
[6]: https://github.com/corazawaf/coraza
[7]: https://github.com/corazawaf/coraza-wasilibs
[8]: https://github.com/coreruleset/coreruleset
