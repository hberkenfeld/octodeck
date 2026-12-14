package wavelog

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestADIF(t *testing.T) {
	q := QSO{
		Call:    "dl1abc",
		Mode:    "FT4",
		FreqHz:  14_081_500,
		TimeOn:  time.Date(2026, 12, 13, 9, 30, 15, 0, time.UTC),
		RSTSent: "-10",
		RSTRcvd: "-12",
	}
	got := q.ADIF()
	for _, want := range []string{
		"<call:6>DL1ABC ",
		"<mode:4>MFSK ",
		"<submode:3>FT4 ",
		"<freq:9>14.081500 ",
		"<band:3>20m ",
		"<qso_date:8>20261213 ",
		"<time_on:6>093015 ",
		"<rst_sent:3>-10 ",
		"<eor>",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("ADIF missing %q in %q", want, got)
		}
	}
	if strings.Contains(got, "gridsquare") {
		t.Errorf("empty field rendered: %q", got)
	}
}

func TestADIFOperator(t *testing.T) {
	q := QSO{Call: "K1ABC", Mode: "FT8", StationCallsign: "dl26wwa", Operator: "df1qr"}
	got := q.ADIF()
	for _, want := range []string{"<station_callsign:7>DL26WWA ", "<operator:5>DF1QR "} {
		if !strings.Contains(got, want) {
			t.Errorf("ADIF missing %q in %q", want, got)
		}
	}
	// Without STATION_CALLSIGN, OPERATOR would mean the call used on the air.
	q.StationCallsign = ""
	if got := q.ADIF(); strings.Contains(got, "operator") {
		t.Errorf("operator without station_callsign: %q", got)
	}
}

func TestBandForHz(t *testing.T) {
	cases := map[int64]string{7_074_000: "40m", 50_313_000: "6m", 144_360_000: "2m", 15_000_000: ""}
	for hz, want := range cases {
		if got := BandForHz(hz); got != want {
			t.Errorf("BandForHz(%d) = %q, want %q", hz, got, want)
		}
	}
}

func TestClient(t *testing.T) {
	var gotQSO map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/index.php/api/version":
			w.Write([]byte(`{"status":"ok","version":"2.1"}`))
		case "/index.php/api/qso":
			json.NewDecoder(r.Body).Decode(&gotQSO)
			if strings.Contains(gotQSO["string"], "<call:4>DUPE") {
				// Wavelog answers import errors with HTTP 400 and "abort".
				w.WriteHeader(http.StatusBadRequest)
				w.Write([]byte(`{"status":"abort","adif_count":1,"adif_errors":1,"messages":["","Duplicate for DUPE"]}`))
				return
			}
			if strings.Contains(gotQSO["string"], "<call:4>NONE") {
				// Created, but no record imported.
				w.WriteHeader(http.StatusCreated)
				w.Write([]byte(`{"status":"created","adif_count":0,"adif_errors":0,"messages":[""]}`))
				return
			}
			w.WriteHeader(http.StatusCreated)
			w.Write([]byte(`{"status":"created","type":"adif","string":"","adif_count":1,"adif_errors":0,"messages":[""]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL + "/", APIKey: "wl123", StationProfileID: "2"}
	ctx := context.Background()

	v, err := c.Version(ctx)
	if err != nil || v != "2.1" {
		t.Fatalf("Version = %q, %v", v, err)
	}
	if err := c.AddQSO(ctx, QSO{Call: "DA2E", Mode: "FT8", TimeOn: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if gotQSO["key"] != "wl123" || gotQSO["station_profile_id"] != "2" || gotQSO["type"] != "adif" ||
		!strings.Contains(gotQSO["string"], "<call:4>DA2E") {
		t.Errorf("QSO request = %v", gotQSO)
	}

	err = c.AddQSO(ctx, QSO{Call: "DUPE", Mode: "FT8", TimeOn: time.Now()})
	if err == nil || !strings.Contains(err.Error(), "Duplicate for DUPE") {
		t.Errorf("import error not reported: %v", err)
	}
	if err := c.AddQSO(ctx, QSO{Call: "NONE", Mode: "FT8", TimeOn: time.Now()}); err == nil {
		t.Error("zero imported records not reported")
	}

	c.BaseURL = srv.URL + "/missing"
	if _, err := c.Version(ctx); err == nil {
		t.Error("expected error for HTTP 404")
	}
}

func TestContactsADIF(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/index.php/api/get_contacts_adif" {
			t.Errorf("path %s", r.URL.Path)
		}
		var body struct {
			Key       string `json:"key"`
			StationID []int  `json:"station_id"`
			From      int    `json:"fetchfromid"`
			Limit     int    `json:"limit"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Key != "k" || len(body.StationID) != 2 || body.Limit != 100 {
			t.Errorf("body %+v", body)
		}
		if body.From >= 42 {
			w.Write([]byte(`{"status":"successful","message":"No new QSOs available.","lastfetchedid":42,"exported_qsos":0,"adif":null}`))
			return
		}
		w.Write([]byte(`{"status":"successful","message":"Export successful","lastfetchedid":42,"exported_qsos":1,"adif":"<call:4>DL1T <eor>"}`))
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, APIKey: "k"}
	p, err := c.ContactsADIF(context.Background(), []int{1, 3}, 0, 100)
	if err != nil || p.LastID != 42 || p.Count != 1 || p.ADIF == "" {
		t.Fatalf("page %+v %v", p, err)
	}
	p, err = c.ContactsADIF(context.Background(), []int{1, 3}, 42, 100)
	if err != nil || p.Count != 0 || p.ADIF != "" || p.LastID != 42 {
		t.Fatalf("empty page %+v %v", p, err)
	}
}
