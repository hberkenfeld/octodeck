package pskreporter

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// QueryURL is the PSK Reporter retrieval service. It should be asked no
// more often than once every five minutes.
const QueryURL = "https://retrieve.pskreporter.info/query"

// Report is one reception of our signal.
type Report struct {
	Receiver string    `json:"receiver"`
	Locator  string    `json:"locator"`
	FreqHz   int64     `json:"freqHz"`
	Mode     string    `json:"mode"`
	SNR      *int      `json:"snr,omitempty"`
	Time     time.Time `json:"time"`
	Software string    `json:"software,omitempty"`
}

type xmlReports struct {
	Reports []struct {
		ReceiverCallsign string `xml:"receiverCallsign,attr"`
		ReceiverLocator  string `xml:"receiverLocator,attr"`
		Frequency        string `xml:"frequency,attr"`
		FlowStartSeconds string `xml:"flowStartSeconds,attr"`
		Mode             string `xml:"mode,attr"`
		SNR              string `xml:"sNR,attr"`
		DecoderSoftware  string `xml:"receiverDecoderSoftware,attr"`
	} `xml:"receptionReport"`
}

// ParseReports reads the XML answer of the retrieval service.
func ParseReports(r io.Reader) ([]Report, error) {
	var x xmlReports
	if err := xml.NewDecoder(r).Decode(&x); err != nil {
		return nil, err
	}
	out := make([]Report, 0, len(x.Reports))
	for _, e := range x.Reports {
		rep := Report{Receiver: e.ReceiverCallsign, Locator: e.ReceiverLocator, Mode: e.Mode, Software: e.DecoderSoftware}
		rep.FreqHz, _ = strconv.ParseInt(e.Frequency, 10, 64)
		if t, err := strconv.ParseInt(e.FlowStartSeconds, 10, 64); err == nil {
			rep.Time = time.Unix(t, 0).UTC()
		}
		if v, err := strconv.Atoi(e.SNR); err == nil {
			rep.SNR = &v
		}
		out = append(out, rep)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time.After(out[j].Time) })
	return out, nil
}

// Heard asks where call was heard within the last period (at most 24 h).
func Heard(ctx context.Context, client *http.Client, base, call string, period time.Duration) ([]Report, error) {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	if base == "" {
		base = QueryURL
	}
	if period <= 0 || period > 24*time.Hour {
		period = time.Hour
	}
	q := url.Values{}
	q.Set("senderCallsign", strings.ToUpper(call))
	q.Set("flowStartSeconds", strconv.Itoa(-int(period.Seconds())))
	q.Set("rronly", "1")
	q.Set("noactive", "1")
	q.Set("rptlimit", "500")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"?"+q.Encode(), nil)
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
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return nil, fmt.Errorf("PSK Reporter: %s %s", resp.Status, strings.TrimSpace(string(b)))
	}
	return ParseReports(io.LimitReader(resp.Body, 16<<20))
}
