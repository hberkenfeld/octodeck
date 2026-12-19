package ftx

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
)

// normMsg compares messages independent of how a resolved hashed call is
// shown ("<DJ4TM> LZ365BM RR73" vs "DJ4TM LZ365BM RR73").
func normMsg(m string) string {
	if strings.Contains(m, "<...>") {
		return m
	}
	return strings.NewReplacer("<", "", ">", "").Replace(m)
}

// unresolved shows hashed calls as WSJT-X does when it cannot resolve
// them: "<OR18OSB> DL8RCH JN68" → "<...> DL8RCH JN68".
func unresolved(m string) string {
	f := strings.Fields(m)
	for i, w := range f {
		if strings.HasPrefix(w, "<") && strings.HasSuffix(w, ">") {
			f[i] = "<...>"
		}
	}
	return strings.Join(f, " ")
}

// readReference parses a WSJT-X reference file ("HHMMSS snr dt freq ~ msg").
func readReference(t testing.TB, path string) map[string]bool {
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	ref := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		i := strings.Index(line, "~")
		if i < 0 {
			continue
		}
		msg := strings.TrimSpace(line[i+1:])
		// Strip WSJT-X annotations after two or more spaces ("CQ X Y   EU Spain").
		if j := strings.Index(msg, "  "); j >= 0 {
			msg = msg[:j]
		}
		if msg != "" {
			ref[normMsg(msg)] = true
		}
	}
	return ref
}

// BenchResult summarises a decoder run over a set of recordings.
type BenchResult struct {
	Files, Reference, Found, Extra int
	Elapsed                        time.Duration
}

func (r BenchResult) String() string {
	return fmt.Sprintf("%d files: %d/%d WSJT-X decodes found (%.1f %%), %d not in WSJT-X, %.0f ms/file",
		r.Files, r.Found, r.Reference, 100*float64(r.Found)/float64(r.Reference), r.Extra,
		float64(r.Elapsed.Milliseconds())/float64(r.Files))
}

// runBench decodes every *.wav in dir that has a .txt reference.
func runBench(t testing.TB, dir string, d *Decoder) BenchResult {
	wavs, _ := filepath.Glob(filepath.Join(dir, "*.wav"))
	sort.Strings(wavs)
	var r BenchResult
	for _, wav := range wavs {
		txt := strings.TrimSuffix(wav, ".wav") + ".txt"
		if _, err := os.Stat(txt); err != nil {
			continue
		}
		ref := readReference(t, txt)
		samples, rate := loadWAV(t, wav)
		start := time.Now()
		res, err := d.Decode(samples, rate, time.Time{})
		r.Elapsed += time.Since(start)
		if err != nil {
			t.Fatal(err)
		}
		r.Files++
		r.Reference += len(ref)
		seen := map[string]bool{}
		for _, x := range res {
			m := normMsg(x.Message)
			if seen[m] {
				continue
			}
			seen[m] = true
			switch {
			case ref[m]:
				r.Found++
			case ref[unresolved(x.Message)] && !seen[unresolved(x.Message)]:
				// WSJT-X could not resolve the hashed call ("<...>"), we
				// could: the same message.
				seen[unresolved(x.Message)] = true
				r.Found++
			default:
				r.Extra++
			}
		}
	}
	return r
}

// TestBenchRegression decodes the recordings in testdata/bench and fails if
// the share of WSJT-X decodes found drops below the recorded baseline.
func TestBenchRegression(t *testing.T) {
	d, _ := New(decoder.FT8)
	r := runBench(t, "testdata/bench", d)
	t.Log(r)
	if r.Files == 0 {
		t.Fatal("no bench files")
	}
	if pct := 100 * float64(r.Found) / float64(r.Reference); pct < benchBaselinePct {
		t.Errorf("found %.1f %% of WSJT-X decodes, baseline %.1f %%", pct, benchBaselinePct)
	}
}

// TestBenchFull runs the full ft8_lib test set if OCTODECK_BENCH_DIR points
// to it (e.g. ft8_lib/test/wav/20m_busy). Skipped otherwise.
func TestBenchFull(t *testing.T) {
	dir := os.Getenv("OCTODECK_BENCH_DIR")
	if dir == "" {
		t.Skip("OCTODECK_BENCH_DIR not set")
	}
	d, _ := New(decoder.FT8)
	t.Log(runBench(t, dir, d))
}
