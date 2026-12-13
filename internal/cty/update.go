package cty

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// UpdateURLs are the download locations of the "big" country file, which
// adds many exact calls for everyday logging. WSJT-X uses the same file.
var UpdateURLs = []string{
	"https://www.country-files.com/bigcty/cty.dat",
	"http://www.country-files.com/bigcty/cty.dat",
}

const maxFileSize = 8 << 20

// Load parses a country file on disk.
func Load(path string, opt Options) (*DB, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return Parse(io.LimitReader(f, maxFileSize), opt)
}

// Stale reports whether the file at path is missing or older than maxAge.
func Stale(path string, maxAge time.Duration, now time.Time) bool {
	st, err := os.Stat(path)
	return err != nil || now.Sub(st.ModTime()) > maxAge
}

// Download fetches the country file, checks that it parses and replaces the
// file at path. The first URL that works wins.
func Download(ctx context.Context, client *http.Client, urls []string, path string, opt Options) (*DB, error) {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	var errs []string
	for _, url := range urls {
		db, data, err := fetch(ctx, client, url, opt)
		if err != nil {
			errs = append(errs, err.Error())
			continue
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
		return db, nil
	}
	return nil, fmt.Errorf("cty: download failed: %s", strings.Join(errs, "; "))
}

func fetch(ctx context.Context, client *http.Client, url string, opt Options) (*DB, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("User-Agent", "OctoDeck")
	resp, err := client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxFileSize))
	if err != nil {
		return nil, nil, err
	}
	db, err := Parse(strings.NewReader(string(data)), opt)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", url, err)
	}
	// A real country file has about 340 entities; anything far below is an
	// error page or a truncated download.
	if db.Entities() < 300 {
		return nil, nil, fmt.Errorf("%s: only %d entities", url, db.Entities())
	}
	return db, data, nil
}
