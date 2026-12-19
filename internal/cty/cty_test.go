package cty

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLookup(t *testing.T) {
	db := Embedded(Options{})
	if db.Entities() < 340 {
		t.Fatalf("only %d entities", db.Entities())
	}
	if db.Version != "VER20260803" {
		t.Errorf("version %q", db.Version)
	}
	cases := []struct {
		call, prefix string
		cq           int
	}{
		{"DL1T", "DL", 14},
		{"DA2E", "DL", 14},
		{"DA2E/P", "DL", 14},
		{"<DP7D>", "DL", 14},
		{"K1ABC", "K", 5},
		{"VP2V/K1ABC", "VP2V", 8},
		{"KH6/DL1T", "KH6", 31},
		{"DL1T/KH6", "KH6", 31},
		{"F/DL1T", "F", 14},
		{"4U1UN", "4U1U", 5},
		{"UA1ABC", "UA", 16},
		{"UA1ABC/9", "UA9", 17},
		{"R9ABC", "UA9", 17},
		{"3D2AG/P", "3D2/r", 32},
		{"EA8ABC", "EA8", 33},
		{"II0X", "I", 15},
		{"IT9ABC", "I", 15}, // Sicily is WAE only
		{"JA1ABC/QRP", "JA", 25},
	}
	for _, c := range cases {
		e, ok := db.Lookup(c.call)
		if !ok || e.Prefix != c.prefix || e.CQZone != c.cq {
			t.Errorf("%s: got %+v %v, want %s CQ %d", c.call, e, ok, c.prefix, c.cq)
		}
	}
	for _, call := range []string{"DL1T/MM", "", "<...>", "K1ABC/AM"} {
		if e, ok := db.Lookup(call); ok {
			t.Errorf("%q: got %+v, want no entity", call, e)
		}
	}
}

func TestWAE(t *testing.T) {
	db := Embedded(Options{WAE: true})
	if e, ok := db.Lookup("IT9ABC"); !ok || e.Prefix != "IT9" || !e.WAE {
		t.Errorf("IT9ABC with WAE: %+v", e)
	}
}

func TestOverrides(t *testing.T) {
	data := "Testland:                 14:  28:  EU:   50.00:    -8.00:    -1.0:  TT:\n" +
		"    TT,=TT1ABC(15)[29]{AF}<10.0/20.0>~-2.0~,\n    TT2;\n"
	db, err := Parse(strings.NewReader(data), Options{})
	if err != nil {
		t.Fatal(err)
	}
	e, _ := db.Lookup("TT1ABC")
	if e.CQZone != 15 || e.ITUZone != 29 || e.Continent != "AF" || e.Lat != 10 || e.Lon != -20 {
		t.Errorf("overrides: %+v", e)
	}
	e, _ = db.Lookup("TT9XYZ")
	if e.CQZone != 14 || e.Lon != 8 {
		t.Errorf("base: %+v", e)
	}
	if _, err := Parse(strings.NewReader("garbage\n"), Options{}); err == nil {
		t.Error("garbage parsed")
	}
}

func TestDownload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bad" {
			w.Write([]byte("<html>not found</html>"))
			return
		}
		w.Write([]byte(embedded))
	}))
	defer srv.Close()
	path := filepath.Join(t.TempDir(), "sub", "cty.dat")
	if !Stale(path, time.Hour, time.Now()) {
		t.Error("missing file not stale")
	}
	db, err := Download(context.Background(), srv.Client(), []string{srv.URL + "/bad", srv.URL + "/cty.dat"}, path, Options{})
	if err != nil || db.Entities() < 300 {
		t.Fatalf("download: %v", err)
	}
	if Stale(path, time.Hour, time.Now()) {
		t.Error("fresh file stale")
	}
	if db2, err := Load(path, Options{}); err != nil || db2.Version != db.Version {
		t.Errorf("load: %v", err)
	}
	if _, err := Download(context.Background(), srv.Client(), []string{srv.URL + "/bad"}, path, Options{}); err == nil {
		t.Error("bad download accepted")
	}
	if _, err := Load(path, Options{}); err != nil {
		t.Errorf("good file replaced by bad download: %v", err)
	}
}

func TestList(t *testing.T) {
	db := Embedded(Options{})
	l := db.List()
	if len(l) != db.Entities() {
		t.Fatalf("List %d, Entities %d", len(l), db.Entities())
	}
	seen := map[string]bool{}
	for _, e := range l {
		if e.WAE || e.Prefix == "" || seen[e.Prefix] {
			t.Fatalf("entity %+v", e)
		}
		seen[e.Prefix] = true
	}
	if !seen["DL"] || !seen["KL7"] && !seen["KL"] {
		t.Fatal("DL/KL missing")
	}
}
