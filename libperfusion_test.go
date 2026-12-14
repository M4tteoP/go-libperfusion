package libperfusion

import (
	"runtime"
	"strings"
	"sync"
	"testing"
)

var sqliTests = []struct {
	input       string
	fingerprint string
}{
	{"1' OR '1'='1", "s&sos"},
	{"-1' and 1=1 union/* foo */select load_file('/etc/passwd')--", "s&1UE"},
	{"1 UNION SELECT password FROM users", "1UEnk"},
	{"x' AND 1=(SELECT COUNT(*) FROM tabname); --", "s&1o("},
	// An input that cannot be tokenized reliably.
	{"1 /*! /* nested */ */ union select 1", "X"},
	{"hello world 123", ""},
	{"O'Brien", ""},
	{"", ""},
}

func TestIsSQLi(t *testing.T) {
	for _, tt := range sqliTests {
		t.Run(tt.input, func(t *testing.T) {
			res, fp := IsSQLi(tt.input)
			if want := tt.fingerprint != ""; res != want {
				t.Errorf("IsSQLi(%q) = %v, want %v", tt.input, res, want)
			}
			if fp != tt.fingerprint {
				t.Errorf("IsSQLi(%q) fingerprint = %q, want %q", tt.input, fp, tt.fingerprint)
			}
		})
	}
}

var xssTests = []struct {
	input string
	isXSS bool
}{
	{"<script>alert(1);</script>", true},
	{"\"><script>alert(1);</script>", true},
	{"red;</style><script>alert(1);</script>", true},
	{"x onerror=alert(1);>", true},
	{"x' onerror=alert(1);>", true},
	{"<a href=\"javascript:alert(1)\">", true},
	{"<a href=\"  javascript:alert(1);\" >", true},
	{"<a href=\"JAVASCRIPT:alert(1);\" >", true},
	// A 0xFF byte does not end the tag.
	{"<img \xff onerror=alert(1)>", true},
	{"<p>Hello World</p>", false},
	{"href=http://example.com/", false},
	{"hello world 123", false},
	{"", false},
}

func TestIsXSS(t *testing.T) {
	for _, tt := range xssTests {
		t.Run(tt.input, func(t *testing.T) {
			if res := IsXSS(tt.input); res != tt.isXSS {
				t.Errorf("IsXSS(%q) = %v, want %v", tt.input, res, tt.isXSS)
			}
		})
	}
}

// TestLargeInput checks inputs past the size the buffer starts with, and that
// a short input still works after one.
func TestLargeInput(t *testing.T) {
	for _, size := range []int{1 << 10, 1 << 16, 1<<16 + 1, 1 << 20, 3 << 20} {
		benign := strings.Repeat("a", size)
		if res, fp := IsSQLi(benign); res {
			t.Errorf("IsSQLi(%d benign bytes) = true, %q", size, fp)
		}
		if IsXSS(benign) {
			t.Errorf("IsXSS(%d benign bytes) = true", size)
		}

		// The attack is at the very end, so the whole input has to be there.
		if !IsXSS(benign[:size-30] + " <script>alert(1);</script>") {
			t.Errorf("IsXSS(%d bytes ending in an attack) = false", size)
		}
		if res, fp := IsSQLi("1' OR '1'='1" + benign[:size-12]); !res || fp != "s&sos" {
			t.Errorf("IsSQLi(attack and %d bytes) = %v, %q", size, res, fp)
		}
	}

	if res, fp := IsSQLi("1' OR '1'='1"); !res || fp != "s&sos" {
		t.Errorf("IsSQLi after large inputs = %v, %q", res, fp)
	}
}

// TestDeepInputs checks inputs that nest or repeat a construct many times
// over, which would overflow the stack of an implementation that recursed.
func TestDeepInputs(_ *testing.T) {
	for _, unit := range []string{"<", "<a ", "<!--", "(", "/*", "/*!", "'", "\"", "`", "--", "1 or ", "<svg><"} {
		input := strings.Repeat(unit, (1<<20)/len(unit))
		IsSQLi(input)
		IsXSS(input)
	}
}

// TestSurvivesGC checks that detection goes on working when the garbage
// collector runs between calls, which empties the pool of module instances.
func TestSurvivesGC(t *testing.T) {
	for range 20 {
		if res, fp := IsSQLi("1' OR '1'='1"); !res || fp != "s&sos" {
			t.Fatalf("IsSQLi = %v, %q", res, fp)
		}
		if !IsXSS("<script>alert(1);</script>") {
			t.Fatal("IsXSS = false")
		}
		runtime.GC()
	}
}

func TestConcurrent(t *testing.T) {
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			for range 200 {
				for _, tt := range sqliTests {
					if _, fp := IsSQLi(tt.input); fp != tt.fingerprint {
						t.Errorf("IsSQLi(%q) fingerprint = %q, want %q", tt.input, fp, tt.fingerprint)
					}
				}
				for _, tt := range xssTests {
					if res := IsXSS(tt.input); res != tt.isXSS {
						t.Errorf("IsXSS(%q) = %v, want %v", tt.input, res, tt.isXSS)
					}
				}
			}
		})
	}
	wg.Wait()
}
