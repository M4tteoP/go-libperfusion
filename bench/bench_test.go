// Package bench compares libperfusion with the other libinjection
// implementations available to Go on the same inputs. The implementation is
// chosen with a build tag, so that every run names its benchmarks alike and
// benchstat can set them side by side: see the impl_*.go files.
package bench

import (
	"bufio"
	"encoding/base64"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A workload is a set of inputs, each checked once per benchmark iteration.
type workload struct {
	name   string
	inputs []string
}

// dataDir returns where libinjection's sample corpora are: the files of the
// data directory of its repository, which "go run ./build bench-data"
// downloads.
func dataDir() string {
	if dir := os.Getenv("LIBINJECTION_DATA"); dir != "" {
		return dir
	}
	return filepath.Join("testdata", "libinjection", "data")
}

// samples reads the sample files matching pattern the way libinjection's own
// reader does: one input per line, URL-decoded, skipping empty lines and
// comments. It returns nil if the corpora have not been downloaded.
func samples(tb testing.TB, pattern string) []string {
	tb.Helper()

	files, err := filepath.Glob(filepath.Join(dataDir(), pattern))
	if err != nil {
		tb.Fatal(err)
	}

	var inputs []string
	for _, file := range files {
		f, err := os.Open(file)
		if err != nil {
			tb.Fatal(err)
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 1<<20), 1<<24)
		for sc.Scan() {
			line := sc.Text()
			if line == "" || line[0] == '#' {
				continue
			}
			inputs = append(inputs, urlDecode(line))
		}
		if err := sc.Err(); err != nil {
			tb.Fatal(err)
		}
		_ = f.Close()
	}
	return inputs
}

func urlDecode(s string) string {
	hex := func(c byte) int {
		switch {
		case c >= '0' && c <= '9':
			return int(c - '0')
		case c >= 'a' && c <= 'f':
			return int(c-'a') + 10
		case c >= 'A' && c <= 'F':
			return int(c-'A') + 10
		}
		return -1
	}

	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '+':
			b = append(b, ' ')
		case s[i] == '%' && i+2 < len(s) && hex(s[i+1]) >= 0 && hex(s[i+2]) >= 0:
			b = append(b, byte(hex(s[i+1])<<4|hex(s[i+2])))
			i += 2
		default:
			b = append(b, s[i])
		}
	}
	return string(b)
}

// The long inputs are benign, like most of what a WAF inspects: a search for
// a quote or a '<' can run to their end.

func prose(n int) string {
	const s = "the quick brown fox jumps over the lazy dog and keeps running through fields of barley, "
	return strings.Repeat(s, n/len(s)+1)[:n]
}

func jsonDoc(n int) string {
	const s = `{"id":12345,"name":"Jane Doe","email":"jane@example.com","tags":["a","b"],"active":true},`
	return "[" + strings.Repeat(s, n/len(s)+1)[:n-1]
}

func base64Blob(n int) string {
	raw := make([]byte, n)
	x := uint32(12345)
	for i := range raw {
		x = x*1664525 + 1013904223
		raw[i] = byte(x >> 24)
	}
	return base64.StdEncoding.EncodeToString(raw)[:n]
}

func single(name, input string) workload {
	return workload{name: name, inputs: []string{input}}
}

func longInputs() []workload {
	return []workload{
		single("prose-4KB", prose(4<<10)),
		single("json-4KB", jsonDoc(4<<10)),
		single("base64-4KB", base64Blob(4<<10)),
		single("json-64KB", jsonDoc(64<<10)),
	}
}

func sqliWorkloads(tb testing.TB) []workload {
	tb.Helper()
	return append([]workload{
		{name: "attack-samples", inputs: samples(tb, "sqli-*.txt")},
		{name: "benign-samples", inputs: samples(tb, "false_positives.txt")},
		single("attack-59B", "-1' and 1=1 union/* foo */select load_file('/etc/passwd')--"),
		single("benign-21B", "hello world 123 user1"),
	}, longInputs()...)
}

func xssWorkloads(tb testing.TB) []workload {
	tb.Helper()
	return append([]workload{
		{name: "attack-samples", inputs: samples(tb, "xss-*.txt")},
		{name: "benign-samples", inputs: samples(tb, "false_positives.txt")},
		single("attack-29B", "<script>alert('xss')</script>"),
		single("benign-21B", "hello world 123 user1"),
	}, longInputs()...)
}

func run(b *testing.B, workloads []workload, check func(string)) {
	b.Helper()
	for _, w := range workloads {
		b.Run(w.name, func(b *testing.B) {
			if len(w.inputs) == 0 {
				b.Skip("libinjection's sample corpora are missing: run 'go run ./build bench-data'")
			}
			i := 0
			for b.Loop() {
				check(w.inputs[i])
				if i++; i == len(w.inputs) {
					i = 0
				}
			}
		})
	}
}

func BenchmarkSQLi(b *testing.B) {
	run(b, sqliWorkloads(b), func(s string) { isSQLi(s) })
}

func BenchmarkXSS(b *testing.B) {
	run(b, xssWorkloads(b), func(s string) { isXSS(s) })
}

// TestSmoke checks that the implementation under test works at all, so that a
// benchmark is not timing a broken build.
func TestSmoke(t *testing.T) {
	if res, fp := isSQLi("1' OR '1'='1"); !res || fp != "s&sos" {
		t.Errorf("isSQLi = %v, %q", res, fp)
	}
	if !isXSS("<script>alert(1);</script>") {
		t.Error("isXSS = false")
	}
}

// TestSamples runs every sample through both detections: every input the
// benchmarks time, and a check of the implementation on more than a few
// inputs. Nearly all of the attack samples must be detected.
func TestSamples(t *testing.T) {
	count := func(inputs []string, check func(string) bool) int {
		detected := 0
		for _, input := range inputs {
			if check(input) {
				detected++
			}
		}
		return detected
	}
	sqli := func(s string) bool { res, _ := isSQLi(s); return res }

	attacks := samples(t, "sqli-*.txt")
	if len(attacks) == 0 {
		t.Skip("libinjection's sample corpora are missing: run 'go run ./build bench-data'")
	}
	if detected := count(attacks, sqli); detected < len(attacks)*99/100 {
		t.Errorf("isSQLi detected %d of %d attack samples", detected, len(attacks))
	}
	count(attacks, isXSS)

	attacks = samples(t, "xss-*.txt")
	if detected := count(attacks, isXSS); detected < len(attacks)*99/100 {
		t.Errorf("isXSS detected %d of %d attack samples", detected, len(attacks))
	}
	count(attacks, sqli)
}

// TestDumpInputs writes every workload to BENCH_DUMP_DIR, one file each, as
// inputs prefixed by their length. The native Rust benchmark reads them, so
// that it times the same bytes: buildtools/libperfusion/examples/bench.rs.
func TestDumpInputs(t *testing.T) {
	dir := os.Getenv("BENCH_DUMP_DIR")
	if dir == "" {
		t.Skip("BENCH_DUMP_DIR is not set")
	}

	dump := func(kind string, workloads []workload) {
		for _, w := range workloads {
			if len(w.inputs) == 0 {
				continue
			}
			var buf []byte
			for _, input := range w.inputs {
				buf = binary.LittleEndian.AppendUint32(buf, uint32(len(input)))
				buf = append(buf, input...)
			}
			if err := os.WriteFile(filepath.Join(dir, kind+"."+w.name+".bin"), buf, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	dump("SQLi", sqliWorkloads(t))
	dump("XSS", xssWorkloads(t))
}
