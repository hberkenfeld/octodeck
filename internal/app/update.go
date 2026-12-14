package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Update check: compares the program version with the latest release on
// GitHub (unauthenticated API, at most a few calls a day).

const latestReleaseURL = "https://api.github.com/repos/hberkenfeld/octodeck/releases/latest"

// UpdateInfo tells the UI whether a newer release exists.
type UpdateInfo struct {
	Current string `json:"current"`
	Latest  string `json:"latest"`
	URL     string `json:"url"`   // release page
	Newer   bool   `json:"newer"` // Latest is newer than Current
}

// parseVersion reads "v1.2.3" or "1.2.3" (suffixes like "-dev" ignored).
func parseVersion(v string) ([3]int, bool) {
	var out [3]int
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+ "); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// newerVersion reports whether a is newer than b.
func newerVersion(a, b string) bool {
	va, ok1 := parseVersion(a)
	vb, ok2 := parseVersion(b)
	if !ok1 || !ok2 {
		return false
	}
	for i := 0; i < 3; i++ {
		if va[i] != vb[i] {
			return va[i] > vb[i]
		}
	}
	return false
}

func fetchLatest(ctx context.Context, client *http.Client, url string) (tag, page string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "OctoDeck/"+Version)
	resp, err := client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("GitHub: %s", resp.Status)
	}
	var r struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&r); err != nil {
		return "", "", err
	}
	return r.TagName, r.HTMLURL, nil
}

// CheckUpdate asks GitHub for the latest release. With the check switched
// off in the settings it only returns the current version.
func (s *Service) CheckUpdate() (UpdateInfo, error) {
	info := UpdateInfo{Current: Version}
	if !s.GetConfig().Display.UpdateCheck {
		return info, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	tag, page, err := fetchLatest(ctx, &http.Client{Timeout: 15 * time.Second}, latestReleaseURL)
	if err != nil {
		return info, err
	}
	info.Latest = strings.TrimPrefix(tag, "v")
	info.URL = page
	info.Newer = newerVersion(info.Latest, Version)
	return info, nil
}
