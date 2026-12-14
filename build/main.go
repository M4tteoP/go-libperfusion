package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/curioswitch/go-build"
	"github.com/goyek/goyek/v3"
	"github.com/goyek/x/boot"
	"github.com/goyek/x/cmd"
)

// crateDir is the Rust crate that gives libperfusion a C ABI.
var crateDir = filepath.Join("buildtools", "libperfusion")

func main() {
	tags := modeTags()

	// Register a mode-aware test task before DefineTasks so it is wired into the
	// test and check aggregates. The mode is selected with LIBPERFUSION_TEST_MODE
	// (wasm2go (default), cgo) to match the CI matrix.
	build.RegisterTestTask(goyek.Define(goyek.Task{
		Name:  "test-go",
		Usage: "Runs Go tests. LIBPERFUSION_TEST_MODE selects the mode (wasm2go, cgo).",
		Action: func(a *goyek.A) {
			if !cmd.Exec(a, fmt.Sprintf(`go test -v -timeout=20m -tags "%s" ./...`, strings.Join(tags, ","))) {
				return
			}
			cmd.Exec(a, fmt.Sprintf(`go test -timeout=20m -tags "%s" ./...`, strings.Join(tags, ",")), cmd.Dir("bench"))
		},
	}))

	goyek.Define(goyek.Task{
		Name:  "wasm",
		Usage: "Builds libperfusion to WebAssembly and translates it to Go. Needs Docker.",
		Action: func(a *goyek.A) {
			buildWasm(a)
		},
	})

	cgoLib := goyek.Define(goyek.Task{
		Name:  "cgo-lib",
		Usage: "Builds the native library that the cgo mode links. Needs a Rust toolchain.",
		Action: func(a *goyek.A) {
			buildCgoLib(a)
		},
	})

	libinjectionLib := goyek.Define(goyek.Task{
		Name:  "libinjection-lib",
		Usage: "Builds the C libinjection that go-libinjection's cgo mode links. Needs a C compiler, autoconf, automake and libtool.",
		Action: func(a *goyek.A) {
			buildLibinjection(a)
		},
	})

	benchData := goyek.Define(goyek.Task{
		Name:  "bench-data",
		Usage: "Downloads libinjection's sample corpora, which the benchmarks run on.",
		Action: func(a *goyek.A) {
			downloadBenchData(a)
		},
	})

	goyek.Define(goyek.Task{
		Name:  "bench",
		Usage: "Runs the benchmarks of libperfusion translated with wasm2go.",
		Deps:  goyek.Deps{benchData},
		Action: func(a *goyek.A) {
			cmd.Exec(a, benchArgs(1, ""), cmd.Dir("bench"))
		},
	})

	goyek.Define(goyek.Task{
		Name:  "bench-all",
		Usage: "Runs the benchmarks of every implementation and compares them. Needs what cgo-lib and libinjection-lib need.",
		Deps:  goyek.Deps{benchData, cgoLib, libinjectionLib},
		Action: func(a *goyek.A) {
			benchAll(a)
		},
	})

	goyek.Define(goyek.Task{
		Name:  "wafbench-all",
		Usage: "Runs the Coraza and CoreRuleSet benchmark with every implementation and compares them.",
		Deps:  goyek.Deps{cgoLib, libinjectionLib},
		Action: func(a *goyek.A) {
			wafbenchAll(a)
		},
	})

	goyek.Define(goyek.Task{
		Name:  "bench-table",
		Usage: "Prints the results of bench-all as the Markdown tables of the README.",
		Action: func(a *goyek.A) {
			tables, err := benchTables("out")
			if err != nil {
				a.Fatal(err)
			}
			fmt.Print(tables)
		},
	})

	goyek.Define(goyek.Task{
		Name:  "wafbench-table",
		Usage: "Prints the results of wafbench-all as the Markdown tables of the README.",
		Action: func(a *goyek.A) {
			tables, err := wafbenchTables("out")
			if err != nil {
				a.Fatal(err)
			}
			fmt.Print(tables)
		},
	})

	build.DefineTasks(
		build.Tags(tags...),
		build.ExcludeTasks("test-go"),
	)

	boot.Main()
}

// modeTags returns the build tags for the test mode selected with
// LIBPERFUSION_TEST_MODE. The default, wasm2go, needs none.
func modeTags() []string {
	if strings.EqualFold(os.Getenv("LIBPERFUSION_TEST_MODE"), "cgo") {
		return []string{"libperfusion_cgo"}
	}
	return nil
}

func buildWasm(a *goyek.A) {
	if !cmd.Exec(a, fmt.Sprintf("docker build -t go-libperfusion-build -f %s .", filepath.Join(crateDir, "Dockerfile"))) {
		return
	}
	wd, err := os.Getwd()
	if err != nil {
		a.Fatal(err)
	}
	wasmDir := filepath.Join(wd, "internal", "wasm")
	if err := os.MkdirAll(wasmDir, 0o755); err != nil { //nolint:gosec
		a.Fatal(err)
	}
	cmd.Exec(a, fmt.Sprintf("docker run --rm -v %s:/out go-libperfusion-build", wasmDir))
}

// nativeFeatures are the features of the crate that native builds turn on:
// libperfusion's std, for AVX2 in its byte searches on x86-64.
const nativeFeatures = "--features std"

func buildCgoLib(a *goyek.A) {
	cmd.Exec(a, "cargo build --release --locked "+nativeFeatures, cmd.Dir(crateDir))
}

// verLibinjection is the libinjection release whose sample corpora the
// benchmarks run on, and that go-libinjection's cgo mode is linked with. It
// is the one go-libinjection is built from.
const verLibinjection = "v4.0.3"

// libinjectionDir is where libinjection-lib builds the C libinjection: its
// sources in src, installed to prefix. The underscore keeps the go command
// from taking the Go files among those sources for packages of this module.
var libinjectionDir = filepath.Join("out", "_libinjection")

// libinjectionConfigure are the options libinjection is configured with.
// Without --enable-optimize, and with no CFLAGS given, its configure script
// compiles it with -O0; with it, with -O3, as go-libinjection compiles the
// one it translates with wasm2go.
const libinjectionConfigure = "--enable-optimize --disable-static"

// buildLibinjection builds the C libinjection as a shared library and
// installs it under libinjectionDir rather than system-wide.
func buildLibinjection(a *goyek.A) {
	wd, err := os.Getwd()
	if err != nil {
		a.Fatal(err)
	}
	prefix := filepath.Join(wd, libinjectionDir, "prefix")
	marker := filepath.Join(prefix, ".version")
	built := verLibinjection + " " + libinjectionConfigure
	if have, err := os.ReadFile(marker); err == nil && strings.TrimSpace(string(have)) == built { //nolint:gosec // fixed in-repo path
		return
	}

	src := filepath.Join(wd, libinjectionDir, "src")
	for _, dir := range []string{src, prefix} {
		if err := os.RemoveAll(dir); err != nil {
			a.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(src), 0o750); err != nil {
		a.Fatal(err)
	}

	steps := []struct{ dir, cmdLine string }{
		{wd, fmt.Sprintf("git -c advice.detachedHead=false clone --quiet --depth 1 --branch %s https://github.com/libinjection/libinjection %s", verLibinjection, src)},
		{src, "./autogen.sh"},
		{src, fmt.Sprintf("./configure --quiet %s --prefix=%s", libinjectionConfigure, prefix)},
		{src, "make --silent"},
		{src, "make --silent install"},
	}
	for _, step := range steps {
		if !cmd.Exec(a, step.cmdLine, cmd.Dir(step.dir)) {
			return
		}
	}

	if err := os.WriteFile(marker, []byte(built+"\n"), 0o600); err != nil {
		a.Fatal(err)
	}
}

// libinjectionEnv returns the options that let a go command find the library
// that buildLibinjection installed: pkg-config when linking, as
// go-libinjection's cgo mode asks, and the dynamic linker when running.
func libinjectionEnv(a *goyek.A) []cmd.Option {
	wd, err := os.Getwd()
	if err != nil {
		a.Fatal(err)
	}
	lib := filepath.Join(wd, libinjectionDir, "prefix", "lib")
	return []cmd.Option{
		cmd.Env("PKG_CONFIG_PATH", filepath.Join(lib, "pkgconfig")),
		cmd.Env("CGO_LDFLAGS", "-Wl,-rpath,"+lib),
	}
}

// benchDataDir is where the bench module looks for the corpora.
var benchDataDir = filepath.Join("bench", "testdata", "libinjection", "data")

func downloadBenchData(a *goyek.A) {
	marker := filepath.Join(benchDataDir, ".version")
	if have, err := os.ReadFile(marker); err == nil && strings.TrimSpace(string(have)) == verLibinjection { //nolint:gosec // fixed in-repo path
		return
	}

	url := fmt.Sprintf("https://github.com/libinjection/libinjection/archive/refs/tags/%s.tar.gz", verLibinjection)
	a.Log("downloading ", url)
	res, err := http.Get(url) //nolint:gosec,noctx // fixed URL, one-off download
	if err != nil {
		a.Fatal(err)
	}
	defer res.Body.Close() //nolint:errcheck
	if res.StatusCode != http.StatusOK {
		a.Fatalf("download %s: %s", url, res.Status)
	}

	if err := os.RemoveAll(benchDataDir); err != nil {
		a.Fatal(err)
	}
	if err := os.MkdirAll(benchDataDir, 0o750); err != nil {
		a.Fatal(err)
	}

	gz, err := gzip.NewReader(res.Body)
	if err != nil {
		a.Fatal(err)
	}
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			a.Fatal(err)
		}
		// "libinjection-<version>/data/<name>.txt"
		dir, name := path.Split(hdr.Name)
		if hdr.Typeflag != tar.TypeReg || path.Base(dir) != "data" || path.Ext(name) != ".txt" {
			continue
		}
		f, err := os.Create(filepath.Join(benchDataDir, name)) //nolint:gosec // name has no directory
		if err != nil {
			a.Fatal(err)
		}
		if _, err := io.Copy(f, tr); err != nil { //nolint:gosec // trusted archive
			a.Fatal(err)
		}
		if err := f.Close(); err != nil {
			a.Fatal(err)
		}
	}

	if err := os.WriteFile(marker, []byte(verLibinjection+"\n"), 0o600); err != nil {
		a.Fatal(err)
	}
}

// renovate: github.com/golang/perf
const verBenchstat = "v0.0.0-20230221235046-aebcfb61e84c"

// A benchMode is an implementation that the bench module can be built with.
type benchMode struct {
	// name is the file the results go to, and their column in benchstat.
	name string
	// tag is the build tags that select it, if it needs any.
	tag string
	// libinjection is whether it links the C libinjection, which
	// libinjection-lib builds.
	libinjection bool
}

// benchModes lists libperfusion as translated by wasm2go first, so that
// benchstat compares the others with it.
var benchModes = []benchMode{
	{name: modeLibperfusionWasm2go},
	{name: modeGoLibinjection, tag: "bench_go_libinjection"},
	{name: modeLibinjectionGo, tag: "bench_libinjection_go"},
	{name: modeLibperfusionCgo, tag: "libperfusion_cgo"},
	{name: modeGoLibinjectionCgo, tag: "bench_go_libinjection,libinjection_cgo", libinjection: true},
}

const (
	modeLibperfusionWasm2go = "libperfusion-wasm2go"
	modeGoLibinjection      = "go-libinjection-wasm2go"
	modeLibinjectionGo      = "libinjection-go"
	modeLibperfusionCgo     = "libperfusion-cgo"
	modeGoLibinjectionCgo   = "go-libinjection-cgo"
	modeNativeRust          = "libperfusion-native-rust"
)

func benchArgs(count int, tag string) string {
	args := []string{"go", "test", "-bench=.", "-run=^$", "-timeout=60m", fmt.Sprintf("-count=%d", count)}
	if tag != "" {
		args = append(args, "-tags="+tag)
	}
	args = append(args, ".")
	return strings.Join(args, " ")
}

// benchRounds is how many times bench-all and wafbench-all run each benchmark.
const benchRounds = 10

// saveResults writes the results of a mode to the out directory and returns
// them as a benchstat column.
func saveResults(a *goyek.A, prefix, mode string, results []byte) string {
	out := filepath.Join("out", prefix+"_"+mode+".txt")
	if err := os.WriteFile(out, results, 0o600); err != nil {
		a.Fatalf("write %s: %v", out, err)
	}
	return mode + "=" + out
}

// benchModules runs the benchmarks of the module in dir with every mode, and
// then whatever extra runs, benchRounds times over. The modes take turns
// rather than each running all of its rounds in a row, so that whatever else
// the machine is doing meanwhile weighs on all of them alike. It returns the
// results of each, by name, or nil if a run failed.
func benchModules(a *goyek.A, dir string, modes []benchMode, extra map[string]func(stdout io.Writer) bool) map[string][]byte {
	if err := os.MkdirAll("out", 0o750); err != nil {
		a.Fatal(err)
	}

	results := map[string]*bytes.Buffer{}
	result := func(name string) *bytes.Buffer {
		if results[name] == nil {
			results[name] = &bytes.Buffer{}
		}
		return results[name]
	}

	for round := range benchRounds {
		a.Logf("round %d of %d", round+1, benchRounds)
		for _, mode := range modes {
			opts := []cmd.Option{cmd.Dir(dir), cmd.Stdout(result(mode.name))}
			if mode.libinjection {
				opts = append(opts, libinjectionEnv(a)...)
			}
			if !cmd.Exec(a, benchArgs(1, mode.tag), opts...) {
				return nil
			}
		}
		for name, run := range extra {
			if !run(result(name)) {
				return nil
			}
		}
	}

	out := make(map[string][]byte, len(results))
	for name, buf := range results {
		out[name] = buf.Bytes()
	}
	return out
}

// columns saves the results of benchModules and returns them as benchstat
// columns, in the order of names.
func columns(a *goyek.A, prefix string, results map[string][]byte, names ...string) []string {
	cols := make([]string, 0, len(names))
	for _, name := range names {
		cols = append(cols, saveResults(a, prefix, name, results[name]))
	}
	return cols
}

func modeNames(modes []benchMode) []string {
	names := make([]string, len(modes))
	for i, mode := range modes {
		names[i] = mode.name
	}
	return names
}

func benchstat(a *goyek.A, columns []string) {
	cmd.Exec(a, fmt.Sprintf("go run golang.org/x/perf/cmd/benchstat@%s %s", verBenchstat, strings.Join(columns, " ")))
}

// wafbenchModes are the modes of the wafbench module: the same
// implementations as benchModes, behind its own build tags.
var wafbenchModes = []benchMode{
	{name: modeLibperfusionWasm2go},
	{name: modeGoLibinjection, tag: "wafbench_go_libinjection"},
	{name: modeLibinjectionGo, tag: "wafbench_libinjection_go"},
	{name: modeLibperfusionCgo, tag: "libperfusion_cgo"},
	{name: modeGoLibinjectionCgo, tag: "wafbench_go_libinjection,libinjection_cgo", libinjection: true},
}

func wafbenchAll(a *goyek.A) {
	results := benchModules(a, "wafbench", wafbenchModes, nil)
	if results == nil {
		return
	}
	benchstat(a, columns(a, "wafbench", results, modeNames(wafbenchModes)...))
}

func benchAll(a *goyek.A) {
	wd, err := os.Getwd()
	if err != nil {
		a.Fatal(err)
	}
	inputsDir := filepath.Join(wd, "out", "bench-inputs")
	if err := os.MkdirAll(inputsDir, 0o750); err != nil {
		a.Fatal(err)
	}

	// libperfusion with no Go involved, on the same inputs.
	if !cmd.Exec(a, "go test -run=^TestDumpInputs$ -count=1 .", cmd.Dir("bench"), cmd.Env("BENCH_DUMP_DIR", inputsDir)) {
		return
	}
	if !cmd.Exec(a, "cargo build --release --locked --quiet --example bench "+nativeFeatures, cmd.Dir(crateDir)) {
		return
	}
	nativeRust := func(stdout io.Writer) bool {
		return cmd.Exec(a,
			fmt.Sprintf("cargo run --release --locked --quiet --example bench %s -- %s 1 %d", nativeFeatures, inputsDir, runtime.GOMAXPROCS(0)),
			cmd.Dir(crateDir), cmd.Stdout(stdout))
	}

	results := benchModules(a, "bench", benchModes, map[string]func(io.Writer) bool{modeNativeRust: nativeRust})
	if results == nil {
		return
	}
	benchstat(a, columns(a, "bench", results, append(modeNames(benchModes), modeNativeRust)...))
}
