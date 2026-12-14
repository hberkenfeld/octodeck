// Package lotw reads the ARRL Logbook of The World user activity list
// (https://lotw.arrl.org/lotw-user-activity.csv): one line per call with
// the date and time (UTC) of its last upload, e.g. "1A0C,2016-04-23,20:15:52".
package lotw

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// URL is the ARRL web service with the user activity list.
const URL = "https://lotw.arrl.org/lotw-user-activity.csv"

const maxFileSize = 64 << 20

// Users maps a call to the date of its last LoTW upload.
type Users map[string]time.Time

// Parse reads the CSV list. Lines that do not parse are skipped.
func Parse(r io.Reader) (Users, error) {
	u := Users{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		f := strings.Split(strings.TrimSpace(sc.Text()), ",")
		if len(f) < 2 || f[0] == "" {
			continue
		}
		d, err := time.Parse("2006-01-02", strings.TrimSpace(f[1]))
		if err != nil {
			continue
		}
		u[strings.ToUpper(strings.TrimSpace(f[0]))] = d
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return u, nil
}

// Active reports whether call uploaded to LoTW within maxAge before now.
// A portable call ("DL1AB/P", "EA8/DL1AB") also matches its base call.
func (u Users) Active(call string, maxAge time.Duration, now time.Time) bool {
	if u == nil {
		return false
	}
	call = strings.ToUpper(strings.Trim(call, "<>"))
	cands := []string{call}
	if strings.Contains(call, "/") {
		best := ""
		for _, p := range strings.Split(call, "/") {
			if len(p) > len(best) {
				best = p
			}
		}
		cands = append(cands, best)
	}
	for _, c := range cands {
		if d, ok := u[c]; ok && now.Sub(d) <= maxAge {
			return true
		}
	}
	return false
}

// Load reads the list from a file.
func Load(path string) (Users, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return Parse(io.LimitReader(f, maxFileSize))
}

// Stale reports whether the file at path is missing or older than maxAge.
func Stale(path string, maxAge time.Duration, now time.Time) bool {
	st, err := os.Stat(path)
	return err != nil || now.Sub(st.ModTime()) > maxAge
}

// Download fetches the list, checks that it parses and replaces path.
func Download(ctx context.Context, client *http.Client, url, path string) (Users, error) {
	if client == nil {
		client = &http.Client{Timeout: 2 * time.Minute}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "OctoDeck")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxFileSize))
	if err != nil {
		return nil, err
	}
	u, err := Parse(strings.NewReader(string(data)))
	if err != nil {
		return nil, err
	}
	if len(u) < 1000 {
		return nil, fmt.Errorf("%s: only %d users, not a LoTW list", url, len(u))
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return nil, err
	}
	return u, nil
}
