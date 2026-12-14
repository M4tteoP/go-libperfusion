package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// benchLine matches a result line of "go test -bench", capturing the
// detection, the workload and the nanoseconds per operation.
var benchLine = regexp.MustCompile(`^Benchmark(\w+)/(\S+?)(?:-\d+)?\s+\d+\s+([\d.]+) ns/op`)

// A benchKey names a benchmark: the detection and the workload.
type benchKey struct{ detection, workload string }

// readMedians returns the median time of every benchmark in a results file,
// and the benchmarks in the order they first appear.
func readMedians(file string) (map[benchKey]float64, []benchKey, error) {
	f, err := os.Open(file) //nolint:gosec // fixed in-repo path
	if err != nil {
		return nil, nil, fmt.Errorf("open results: %w", err)
	}
	defer f.Close() //nolint:errcheck

	runs := map[benchKey][]float64{}
	var order []benchKey
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		m := benchLine.FindStringSubmatch(sc.Text())
		if m == nil {
			continue
		}
		ns, err := strconv.ParseFloat(m[3], 64)
		if err != nil {
			return nil, nil, fmt.Errorf("parse %q: %w", sc.Text(), err)
		}
		key := benchKey{m[1], m[2]}
		if _, ok := runs[key]; !ok {
			order = append(order, key)
		}
		runs[key] = append(runs[key], ns)
	}
	if err := sc.Err(); err != nil {
		return nil, nil, fmt.Errorf("read %s: %w", file, err)
	}

	medians := make(map[benchKey]float64, len(runs))
	for key, ns := range runs {
		slices.Sort(ns)
		mid := len(ns) / 2
		if len(ns)%2 == 1 {
			medians[key] = ns[mid]
		} else {
			medians[key] = (ns[mid-1] + ns[mid]) / 2
		}
	}
	return medians, order, nil
}

// formatNs formats a time in nanoseconds: with thousands separators, and a
// decimal only where it carries anything.
func formatNs(ns float64) string {
	if ns < 100 {
		return strconv.FormatFloat(ns, 'f', 1, 64)
	}
	s := strconv.FormatFloat(ns, 'f', 0, 64)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// A tableColumn is an implementation in a table: the mode its results were
// saved under, and its title.
type tableColumn struct{ mode, title string }

// A tableRatio is a column of a table of ratios: the time of one mode over
// that of another, and its title.
type tableRatio struct{ mode, over, title string }

// benchTables returns Markdown tables with, for each detection, the median
// times of every implementation and how libperfusion translated with wasm2go
// compares with the others, from the results that bench-all left in dir.
func benchTables(dir string) (string, error) {
	return tables(dir, "bench", []string{"XSS", "SQLi"}, formatNs,
		[]tableColumn{
			{modeLibinjectionGo, "libinjection-go (pure Go)"},
			{modeGoLibinjection, "go-libinjection (C, wasm2go)"},
			{modeLibperfusionWasm2go, "libperfusion (Rust, wasm2go)"},
			{modeGoLibinjectionCgo, "go-libinjection (C, cgo)"},
			{modeLibperfusionCgo, "libperfusion (Rust, cgo)"},
			{modeNativeRust, "libperfusion (native Rust)"},
		},
		[]tableRatio{
			{modeLibperfusionWasm2go, modeGoLibinjection, "libperfusion (wasm2go) / go-libinjection (C, wasm2go)"},
			{modeLibperfusionWasm2go, modeLibinjectionGo, "libperfusion (wasm2go) / libinjection-go (pure Go)"},
			{modeLibperfusionWasm2go, modeGoLibinjectionCgo, "libperfusion (wasm2go) / go-libinjection (C, cgo)"},
			{modeLibperfusionCgo, modeGoLibinjectionCgo, "libperfusion (cgo) / go-libinjection (C, cgo)"},
			{modeLibperfusionWasm2go, modeNativeRust, "libperfusion (wasm2go) / native Rust"},
		})
}

// wafbenchTables is benchTables for the results of wafbench-all, with times
// in milliseconds.
func wafbenchTables(dir string) (string, error) {
	return tables(dir, "wafbench", []string{"WAF"}, formatMs,
		[]tableColumn{
			{modeLibinjectionGo, "libinjection-go (pure Go)"},
			{modeGoLibinjection, "go-libinjection (C, wasm2go)"},
			{modeLibperfusionWasm2go, "libperfusion (Rust, wasm2go)"},
			{modeGoLibinjectionCgo, "go-libinjection (C, cgo)"},
			{modeLibperfusionCgo, "libperfusion (Rust, cgo)"},
		},
		[]tableRatio{
			{modeLibperfusionWasm2go, modeGoLibinjection, "libperfusion (wasm2go) / go-libinjection (C, wasm2go)"},
			{modeLibperfusionWasm2go, modeLibinjectionGo, "libperfusion (wasm2go) / libinjection-go (pure Go)"},
			{modeLibperfusionWasm2go, modeGoLibinjectionCgo, "libperfusion (wasm2go) / go-libinjection (C, cgo)"},
			{modeLibperfusionCgo, modeGoLibinjectionCgo, "libperfusion (cgo) / go-libinjection (C, cgo)"},
		})
}

// formatMs formats a time in nanoseconds as milliseconds.
func formatMs(ns float64) string {
	ms := ns / 1e6
	if ms < 100 {
		return strconv.FormatFloat(ms, 'f', 2, 64)
	}
	return formatNs(ms)
}

// tables returns, for each group of benchmarks, a table of the median times
// of the columns and one of the ratios, from the results saved in dir under
// prefix.
func tables(dir, prefix string, groups []string, format func(float64) string, columns []tableColumn, ratios []tableRatio) (string, error) {
	results := map[string]map[benchKey]float64{}
	var order []benchKey
	for _, column := range columns {
		medians, keys, err := readMedians(filepath.Join(dir, prefix+"_"+column.mode+".txt"))
		if err != nil {
			return "", err
		}
		results[column.mode] = medians
		if column.mode == modeLibperfusionWasm2go {
			order = keys
		}
	}

	var w strings.Builder
	row := func(cells ...string) {
		w.WriteString("| " + strings.Join(cells, " | ") + " |\n")
	}
	header := func(titles []string) {
		row(append([]string{"Workload"}, titles...)...)
		row(append([]string{"---"}, slices.Repeat([]string{"---:"}, len(titles))...)...)
	}
	columnTitles := make([]string, 0, len(columns))
	for _, column := range columns {
		columnTitles = append(columnTitles, column.title)
	}
	ratioTitles := make([]string, 0, len(ratios))
	for _, ratio := range ratios {
		ratioTitles = append(ratioTitles, ratio.title)
	}

	for _, group := range groups {
		w.WriteString("#### " + group + "\n\n")

		header(columnTitles)
		for _, key := range order {
			if key.detection != group {
				continue
			}
			cells := []string{key.workload}
			for _, column := range columns {
				cells = append(cells, format(results[column.mode][key]))
			}
			row(cells...)
		}
		w.WriteString("\n")

		header(ratioTitles)
		for _, key := range order {
			if key.detection != group {
				continue
			}
			cells := []string{key.workload}
			for _, ratio := range ratios {
				cells = append(cells, fmt.Sprintf("%.2fx", results[ratio.mode][key]/results[ratio.over][key]))
			}
			row(cells...)
		}
		w.WriteString("\n")
	}
	return w.String(), nil
}
