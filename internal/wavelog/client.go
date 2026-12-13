package wavelog

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Client talks to one Wavelog instance.
type Client struct {
	// BaseURL is the Wavelog root, e.g. "https://log.example.org".
	// A trailing "/index.php" is accepted.
	BaseURL string
	// APIKey is a read/write API key created in Wavelog.
	APIKey string
	// StationProfileID is the ID of the station location to log to.
	StationProfileID string
	// HTTP is the client to use; nil means a client with a 15 s timeout.
	HTTP *http.Client
}

func (c *Client) endpoint(path string) string {
	base := strings.TrimRight(c.BaseURL, "/")
	if !strings.HasSuffix(base, "/index.php") {
		base += "/index.php"
	}
	return base + "/api/" + path
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func (c *Client) post(ctx context.Context, path string, body any) ([]byte, error) {
	if c.BaseURL == "" || c.APIKey == "" {
		return nil, errors.New("wavelog: URL and API key are required")
	}
	buf, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint(path), bytes.NewReader(buf))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return data, fmt.Errorf("wavelog: %s: HTTP %d: %s", path, resp.StatusCode, strings.TrimSpace(string(data)))
	}
	return data, nil
}

// Version checks the API key and returns the Wavelog version.
func (c *Client) Version(ctx context.Context) (string, error) {
	data, err := c.post(ctx, "version", map[string]string{"key": c.APIKey})
	if err != nil {
		return "", err
	}
	var r struct {
		Status  string `json:"status"`
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return "", fmt.Errorf("wavelog: version: %w", err)
	}
	if r.Version == "" {
		return "", fmt.Errorf("wavelog: version: unexpected answer %q", strings.TrimSpace(string(data)))
	}
	return r.Version, nil
}

// AddQSO logs one QSO.
func (c *Client) AddQSO(ctx context.Context, q QSO) error {
	if c.StationProfileID == "" {
		return errors.New("wavelog: station profile ID is required")
	}
	_, err := c.post(ctx, "qso", map[string]string{
		"key":                c.APIKey,
		"station_profile_id": c.StationProfileID,
		"type":               "adif",
		"string":             q.ADIF(),
	})
	return err
}
