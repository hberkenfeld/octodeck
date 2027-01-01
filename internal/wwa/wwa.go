// Package wwa supports the World Wide Award (hamaward.cloud/wwa): the list
// of team stations, the January window and which team stations were
// worked on a UTC day and band. Events: January and a week around July 1.
//
// Hunters may work each team station once per UTC day, band and mode
// (FT8 and FT4 are both DIGI). The team list is published on
// https://hamaward.cloud/wwa/teams: per team a flag image, then the team
// call as a link to QRZ, then country, coordinator and members (also QRZ
// links). The list changes during the event, so OctoDeck reads it at
// every start and keeps a copy for offline use.
package wwa

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// TeamsURL is the published team list.
const TeamsURL = "https://hamaward.cloud/wwa/teams"

// InWindow reports whether t lies in a WWA event (UTC): all of January,
// or the July week from June 28 00:00 to July 4 23:59 (dates of the 2027
// edition, hamaward.cloud/wwa).
func InWindow(t time.Time) bool {
	t = t.UTC()
	switch {
	case t.Month() == time.January:
		return true
	case t.Month() == time.June && t.Day() >= 28:
		return true
	case t.Month() == time.July && t.Day() <= 4:
		return true
	}
	return false
}

var (
	// A flag: an image or icon with "flag" in its path or class
	// (static/flags/de.svg, flagcdn.com/w40/de.png, class="fi fi-de"), or
	// an emoji flag (two regional indicator symbols).
	reFlag = regexp.MustCompile(`(?i)(?:flags?[/_-][a-z0-9_-]*\.(?:svg|png|webp|gif)|flagcdn\.com/[^"'\s>]+|\bfi fi-[a-z]{2}\b|[\x{1F1E6}-\x{1F1FF}]{2})`)
	// A QRZ link to a call: qrz.com/db/CALL or qrz.com/lookup?callsign=CALL.
	reQRZ  = regexp.MustCompile(`(?i)qrz\.com/(?:db/|lookup[^"'\s>]*?callsign=)([A-Z0-9%/]+)`)
	reCall = regexp.MustCompile(`^[A-Z0-9]+(?:/[A-Z0-9]+)*$`)
	// Team calls mostly end in WWA (e.g. HI5WWA, DA0WWA).
	reWWA = regexp.MustCompile(`^[A-Z0-9]{1,3}[0-9][A-Z0-9]*WWA$`)
)

// Band reports whether a band counts in the WWA (since 2027 without the
// WARC bands 30, 17 and 12 m).
func Band(band string) bool {
	switch strings.ToLower(band) {
	case "80m", "40m", "20m", "15m", "10m":
		return true
	}
	return false
}

// IsWWACall reports whether call looks like a team call (…WWA).
func IsWWACall(call string) bool { return reWWA.MatchString(baseCall(call)) }

// linkCall decodes the call of a QRZ link. The page writes some letters
// of it percent-encoded (N1%57 = N1W), so the call would lose its last
// character when only letters and digits were read.
func linkCall(s string) string {
	if u, err := url.PathUnescape(s); err == nil {
		s = u
	}
	s = strings.ToUpper(s)
	if !reCall.MatchString(s) {
		return ""
	}
	return s
}

// ParseTeams returns the team calls of the team page: for every flag, the
// first QRZ link after it (before the next flag). Without any flag, it
// takes the QRZ-linked calls that end in WWA. Calls ending in WWA anywhere
// in a QRZ link are always taken.
func ParseTeams(html string) []string {
	flags := reFlag.FindAllStringIndex(html, -1)
	links := reQRZ.FindAllStringSubmatchIndex(html, -1)
	seen := map[string]bool{}
	var out []string
	for _, l := range links {
		if c := linkCall(html[l[2]:l[3]]); IsWWACall(c) && !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	for i, f := range flags {
		end := len(html)
		if i+1 < len(flags) {
			end = flags[i+1][0]
		}
		for _, l := range links {
			if l[0] < f[1] {
				continue
			}
			if l[0] >= end {
				break
			}
			c := linkCall(html[l[2]:l[3]])
			if c != "" && !seen[c] {
				seen[c] = true
				out = append(out, c)
			}
			break
		}
	}
	sort.Strings(out)
	return out
}

// Teams is the stored team list.
type Teams struct {
	Calls   []string  `json:"calls"`
	Updated time.Time `json:"updated"`
}

// Load reads a stored list.
func Load(path string) (Teams, error) {
	var t Teams
	data, err := os.ReadFile(path)
	if err != nil {
		return t, err
	}
	err = json.Unmarshal(data, &t)
	return t, err
}

// Save writes the list.
func Save(path string, t Teams) error {
	data, err := json.MarshalIndent(t, "", " ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Fetch reads the team page and returns the team calls.
func Fetch(ctx context.Context, c *http.Client, url, userAgent string) ([]string, error) {
	if c == nil {
		c = &http.Client{Timeout: 20 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	calls := ParseTeams(string(body))
	if len(calls) == 0 {
		return nil, errors.New("no team calls found on the page (layout changed?)")
	}
	return calls, nil
}

// Worked records the stations worked per UTC day and band (DIGI only:
// OctoDeck works FT8/FT4, one WWA mode).
type Worked struct {
	mu sync.Mutex
	m  map[string]bool
}

func dayKey(call, band string, t time.Time) string {
	return t.UTC().Format("2006-01-02") + "|" + strings.ToLower(band) + "|" + baseCall(call)
}

func baseCall(call string) string {
	c := strings.ToUpper(strings.TrimSpace(call))
	if i := strings.LastIndexByte(c, '/'); i > 0 && len(c)-i-1 <= 2 {
		c = c[:i]
	}
	return c
}

// Add records a QSO.
func (w *Worked) Add(call, band string, t time.Time) {
	w.mu.Lock()
	if w.m == nil {
		w.m = map[string]bool{}
	}
	w.m[dayKey(call, band, t)] = true
	w.mu.Unlock()
}

// Has reports whether call was worked on band on the UTC day of t.
func (w *Worked) Has(call, band string, t time.Time) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.m[dayKey(call, band, t)]
}

// Set is a set of team calls.
type Set map[string]bool

// NewSet builds a set.
func NewSet(calls []string) Set {
	s := Set{}
	for _, c := range calls {
		s[strings.ToUpper(c)] = true
	}
	return s
}

// Has reports whether call (or the call without a portable suffix) is a
// team station: in the list, or a call ending in WWA (so hunting works
// also before the list could be read).
func (s Set) Has(call string) bool {
	c := strings.ToUpper(strings.TrimSpace(call))
	return s[c] || s[baseCall(c)] || IsWWACall(c)
}
