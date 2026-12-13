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
	return c.postLimit(ctx, path, body, 1<<20)
}

func (c *Client) postLimit(ctx context.Context, path string, body any, maxBytes int64) ([]byte, error) {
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
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes))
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

// qsoResponse is Wavelog's answer to api/qso (see Api.php: status
// "created" with HTTP 201, or "abort"/"failed" with reasons).
type qsoResponse struct {
	Status     string   `json:"status"`
	Reason     string   `json:"reason"`
	AdifCount  int      `json:"adif_count"`
	AdifErrors int      `json:"adif_errors"`
	Messages   []string `json:"messages"`
}

// AddQSO logs one QSO. It fails unless Wavelog reports the record as
// created.
func (c *Client) AddQSO(ctx context.Context, q QSO) error {
	if c.StationProfileID == "" {
		return errors.New("wavelog: station profile ID is required")
	}
	data, err := c.post(ctx, "qso", map[string]string{
		"key":                c.APIKey,
		"station_profile_id": c.StationProfileID,
		"type":               "adif",
		"string":             q.ADIF(),
	})
	var r qsoResponse
	if jerr := json.Unmarshal(data, &r); jerr == nil && (r.Reason != "" || len(r.Messages) > 0) {
		detail := strings.TrimSpace(r.Reason + " " + strings.Join(r.Messages, " "))
		if err != nil {
			return fmt.Errorf("wavelog: %s (%v)", detail, err)
		}
		if r.Status != "created" || r.AdifErrors > 0 || r.AdifCount == 0 {
			return fmt.Errorf("wavelog: QSO not created: status=%q count=%d errors=%d %s",
				r.Status, r.AdifCount, r.AdifErrors, detail)
		}
		return nil
	}
	if err != nil {
		return err
	}
	if r.Status != "created" || r.AdifCount == 0 {
		return fmt.Errorf("wavelog: QSO not created: %s", strings.TrimSpace(string(data)))
	}
	return nil
}

// ExportPage is one answer of api/get_contacts_adif.
type ExportPage struct {
	ADIF   string // ADIF records, empty when there are no new QSOs
	LastID int    // highest QSO ID returned; pass it as fetchFrom next time
	Count  int    // number of QSOs returned
}

// ContactsADIF exports the QSOs of the given station locations with an ID
// above fetchFrom (api/get_contacts_adif), at most limit QSOs.
func (c *Client) ContactsADIF(ctx context.Context, stationIDs []int, fetchFrom, limit int) (ExportPage, error) {
	if len(stationIDs) == 0 {
		return ExportPage{}, errors.New("wavelog: station ID is required")
	}
	data, err := c.postLimit(ctx, "get_contacts_adif", map[string]any{
		"key":         c.APIKey,
		"station_id":  stationIDs,
		"fetchfromid": fetchFrom,
		"limit":       limit,
	}, 64<<20)
	if err != nil {
		return ExportPage{}, err
	}
	var r struct {
		Status       string          `json:"status"`
		Reason       string          `json:"reason"`
		LastID       json.RawMessage `json:"lastfetchedid"`
		ExportedQSOs int             `json:"exported_qsos"`
		ADIF         *string         `json:"adif"`
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return ExportPage{}, fmt.Errorf("wavelog: get_contacts_adif: %w", err)
	}
	if r.Status != "successful" {
		return ExportPage{}, fmt.Errorf("wavelog: get_contacts_adif: %s %s", r.Status, r.Reason)
	}
	// lastfetchedid is a number, or the request's value echoed back.
	var last int
	if err := json.Unmarshal(r.LastID, &last); err != nil {
		var str string
		if json.Unmarshal(r.LastID, &str) == nil {
			fmt.Sscan(str, &last)
		}
	}
	p := ExportPage{LastID: last, Count: r.ExportedQSOs}
	if r.ADIF != nil {
		p.ADIF = *r.ADIF
	}
	return p, nil
}
