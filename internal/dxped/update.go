package dxped

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// Download locations.
const (
	ADXOURL = "https://www.ng3k.com/adxo.xml"
	// JSONURL is the shared list in the repository. Fails (404) while the
	// repository is private; the embedded copy is used then.
	JSONURL = "https://raw.githubusercontent.com/hberkenfeld/octodeck/main/data/dxpeditions.json"
)

const maxSize = 4 << 20

// Fetch downloads url, checks it with valid and writes it to path.
func Fetch(ctx context.Context, client *http.Client, url, path string, valid func([]byte) error) ([]byte, error) {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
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
		return nil, fmt.Errorf("%s: HTTP %d", url, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxSize))
	if err != nil {
		return nil, err
	}
	if err := valid(data); err != nil {
		return nil, fmt.Errorf("%s: %w", url, err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return nil, err
	}
	return data, os.Rename(tmp, path)
}

// Stale reports whether path is missing or older than maxAge.
func Stale(path string, maxAge time.Duration, now time.Time) bool {
	st, err := os.Stat(path)
	return err != nil || now.Sub(st.ModTime()) > maxAge
}
