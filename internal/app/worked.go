package app

import (
	"regexp"
	"strconv"
	"strings"
)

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

// adifRecordMode returns OctoDeck's mode name for an ADIF record.
func adifRecordMode(f map[string]string) string {
	if strings.EqualFold(f["submode"], "FT4") {
		return "FT4"
	}
	return strings.ToUpper(f["mode"])
}
