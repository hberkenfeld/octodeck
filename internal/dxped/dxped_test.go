package dxped

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/data"
)

func TestParseRange(t *testing.T) {
	cases := []struct{ in, from, to string }{
		{"Dec 6-15, 2026", "2026-12-06", "2026-12-15"},
		{"Dec 28-Jan 8, 2027", "2026-12-28", "2027-01-08"},
		{"Dec 29, 2026-Jan 3, 2027", "2026-12-29", "2027-01-03"},
		{"Dec 12, 2026", "2026-12-12", "2026-12-12"},
		{" Nov 30-Dec 2, 2026", "2026-11-30", "2026-12-02"},
	}
	for _, c := range cases {
		f, to, ok := parseRange(c.in)
		if !ok || f.Format("2006-01-02") != c.from || to.Format("2006-01-02") != c.to {
			t.Errorf("%q: %v %v %v", c.in, f, to, ok)
		}
	}
	for _, bad := range []string{"", "soon", "Dec 2026", "Foo 3-4, 2026"} {
		if _, _, ok := parseRange(bad); ok {
			t.Errorf("%q accepted", bad)
		}
	}
}

const feed = `<?xml version="1.0"?>
<rss version="2.0"><channel><title>ADXO</title>
<item><title>Marianas: Dec 29, 2026-Jan 3, 2027 -- KH0/AJ6VJ -- QSL via: LoTW</title>
<description>Dec 29, 2026-Jan 3, 2027
Marianas
--
--KH0/AJ6VJ
QSL: Club Log OQRS, eQSL
Source: OPDX (Jun 7, 2026)
By AJ6VJ fm Saipan I; 40-10m, possibly 80m; CW FT8</description>
<link>https://www.qrz.com/db/AJ6VJ</link></item>
<item><title>Tonga: Dec 11-31, 2026 -- A33AA -- QSL via: Club Log</title>
<description>Dec 11-31, 2026
Tonga
--
--A33AA
QSL: Club Log OQRS
Source: DX-World (Dec 1, 2026)
Team; 160-6m</description><link>x</link></item>
<item><title>Broken: whenever -- X1X -- QSL</title><description/></item>
</channel></rss>`

func TestParseAndMerge(t *testing.T) {
	got, err := ParseADXO(strings.NewReader(feed))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("%d entries: %+v", len(got), got)
	}
	kh := got[0]
	if kh.Call != "KH0/AJ6VJ" || kh.Name != "Marianas" || kh.From != "2026-12-29" || kh.To != "2027-01-03" ||
		kh.QSL != "Club Log OQRS, eQSL" || !strings.Contains(kh.Info, "Saipan") || !strings.Contains(kh.Source, "OPDX") {
		t.Errorf("KH0/AJ6VJ: %+v", kh)
	}
	own, err := ParseJSON(data.DXpeditions)
	if err != nil {
		t.Fatal(err)
	}
	all := Merge(got, own)
	var a33 *Entry
	for i := range all {
		if all[i].Call == "A33AA" {
			a33 = &all[i]
		}
	}
	if a33 == nil || len(a33.Frequencies) == 0 || a33.QSL == "Club Log OQRS" || a33.Info == "" {
		t.Fatalf("A33AA not merged (JSON freqs + QSL, feed info): %+v", a33)
	}
	act := Active(all, time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC))
	calls := map[string]bool{}
	for _, e := range act {
		calls[e.Call] = true
	}
	if !calls["A33AA"] || !calls["KH0/AJ6VJ"] || calls["C21GD"] {
		t.Errorf("active on 30 Dec: %v", calls)
	}
}

func TestFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bad" {
			w.Write([]byte("<html>"))
			return
		}
		w.Write([]byte(feed))
	}))
	defer srv.Close()
	path := filepath.Join(t.TempDir(), "adxo.xml")
	valid := func(b []byte) error { _, err := ParseADXO(bytes.NewReader(b)); return err }
	if _, err := Fetch(context.Background(), srv.Client(), srv.URL+"/bad", path, valid); err == nil {
		t.Error("bad feed accepted")
	}
	if _, err := Fetch(context.Background(), srv.Client(), srv.URL+"/adxo.xml", path, valid); err != nil {
		t.Fatal(err)
	}
	if Stale(path, time.Hour, time.Now()) {
		t.Error("fresh file stale")
	}
}
