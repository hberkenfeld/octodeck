package app

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/hberkenfeld/octodeck/internal/decoder"
	"github.com/hberkenfeld/octodeck/internal/qso"
	"github.com/hberkenfeld/octodeck/internal/wavelog"
)

// workedSet holds calls worked per band and mode ("CALL|20m|FT8"), from
// OctoDeck's local ADIF log. A first step towards the Wavelog worked-before
// check (issue #4).
type workedSet struct {
	mu sync.Mutex
	m  map[string]bool
}

func workedKey(call, band, mode string) string {
	return strings.ToUpper(call) + "|" + band + "|" + strings.ToUpper(mode)
}

func (w *workedSet) add(call, band, mode string) {
	w.mu.Lock()
	if w.m == nil {
		w.m = map[string]bool{}
	}
	w.m[workedKey(call, band, mode)] = true
	w.mu.Unlock()
}

func (w *workedSet) has(call, band, mode string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.m[workedKey(call, band, mode)]
}

var adifField = regexp.MustCompile(`(?i)<([a-z_]+):(\d+)(?::[a-z])?>`)

// parseADIFRecords returns the fields of each record (lower-case names).
func parseADIFRecords(data string) []map[string]string {
	if i := strings.Index(strings.ToLower(data), "<eoh>"); i >= 0 {
		data = data[i+5:]
	}
	var out []map[string]string
	for _, rec := range regexp.MustCompile(`(?i)<eor>`).Split(data, -1) {
		f := map[string]string{}
		for _, m := range adifField.FindAllStringSubmatchIndex(rec, -1) {
			name := strings.ToLower(rec[m[2]:m[3]])
			n, _ := strconv.Atoi(rec[m[4]:m[5]])
			start := m[1]
			if start+n <= len(rec) {
				f[name] = rec[start : start+n]
			}
		}
		if f["call"] != "" {
			out = append(out, f)
		}
	}
	return out
}

// adifMode returns OctoDeck's mode name for an ADIF record.
func adifRecordMode(f map[string]string) string {
	if strings.EqualFold(f["submode"], "FT4") {
		return "FT4"
	}
	return strings.ToUpper(f["mode"])
}

// loadWorked reads the local ADIF log.
func (w *workedSet) load(path string) error {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, f := range parseADIFRecords(string(data)) {
		band := f["band"]
		if band == "" {
			if mhz, err := strconv.ParseFloat(f["freq"], 64); err == nil {
				band = wavelog.BandForHz(int64(mhz * 1e6))
			}
		}
		w.add(f["call"], strings.ToLower(band), adifRecordMode(f))
	}
	return nil
}

// markWorked sets Worked on CQ decodes from stations already worked on the
// slice's band in that mode.
func (s *Service) markWorked(res []decoder.Decode, dialMHz float64) {
	band := wavelog.BandForHz(int64(dialMHz*1e6) + 1500)
	if band == "" {
		return
	}
	for i := range res {
		p, ok := qso.Parse(res[i].Message)
		if ok && p.CQ && s.worked.has(p.From, band, string(res[i].Mode)) {
			res[i].Worked = true
		}
	}
}
