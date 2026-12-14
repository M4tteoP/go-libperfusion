# Results

Raw results of the benchmarks, by machine. The tables of the [README](../README.md) are their
medians.

In `gcp-c3-standard-8`, a Google Cloud `c3-standard-8`:

* `machine.txt`: the processor and the versions of the toolchains.
* `bench_*.txt`: the output of `go run ./build bench-all`, one file per implementation, and
  `benchstat_bench.txt`, their comparison by benchstat.
* `wafbench_*.txt` and `benchstat_wafbench.txt`: the same for `go run ./build wafbench-all`.
* `libinjection-optimize`: go-libinjection's cgo mode linked with the C libinjection as
  `./configure --enable-optimize` builds it and as a plain `./configure` does, with the compiler
  flags of each and their comparison by benchstat.
* `pool-experiment`: three builds of the wasm2go mode next to libinjection-go. `A` has 1.25 MB
  instances in a `sync.Pool`, `B` 320 kB instances in a `sync.Pool`, and `D` 320 kB instances
  that are kept when the pool drops them, which is what the package now does.
* `std-feature`: the cgo and native Rust builds with and without libperfusion's `std` feature.

`pool-experiment` and `std-feature` were measured the day before the rest, on another instance of
the same machine type.
