package lotw

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseActive(t *testing.T) {
	u, err := Parse(strings.NewReader("1A0C,2016-04-23,20:15:52\nDL1ABC,2026-12-01,10:00:00\nbad line\nK1XYZ,2026-06-01,00:00:00\n"))
	if err != nil || len(u) != 3 {
		t.Fatalf("%v %v", u, err)
	}
	now := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	year := 365 * 24 * time.Hour
	for _, c := range []struct {
		call string
		want bool
	}{{"DL1ABC", true}, {"dl1abc/p", true}, {"EA8/DL1ABC", true}, {"1A0C", false}, {"K1XYZ", true}, {"W9ZZZ", false}} {
		if got := u.Active(c.call, year, now); got != c.want {
			t.Errorf("%s: %v", c.call, got)
		}
	}
	if u.Active("K1XYZ", 90*24*time.Hour, now) {
		t.Error("K1XYZ active within 90 days")
	}
}

func TestDownload(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 1500; i++ {
		fmt.Fprintf(&sb, "K%dAB,2026-12-01,10:00:00\n", i)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(sb.String())) }))
	defer srv.Close()
	path := filepath.Join(t.TempDir(), "lotw.csv")
	u, err := Download(context.Background(), nil, srv.URL, path)
	if err != nil || len(u) != 1500 {
		t.Fatalf("%d %v", len(u), err)
	}
	if l, err := Load(path); err != nil || len(l) != 1500 {
		t.Fatalf("load %d %v", len(l), err)
	}
}
