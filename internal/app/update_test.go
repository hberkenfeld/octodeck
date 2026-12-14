package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewerVersion(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"0.1.4", "0.1.3", true}, {"v1.0.0", "0.9.9", true}, {"0.1.3", "0.1.3", false},
		{"0.1.2", "0.1.3", false}, {"0.10.0", "0.9.0", true}, {"0.1.4-dev", "0.1.3", true}, {"x", "0.1.0", false},
	} {
		if got := newerVersion(c.a, c.b); got != c.want {
			t.Errorf("newerVersion(%q,%q) = %v", c.a, c.b, got)
		}
	}
}

func TestFetchLatest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"tag_name":"v0.2.0","html_url":"https://github.com/hberkenfeld/octodeck/releases/tag/v0.2.0"}`))
	}))
	defer srv.Close()
	tag, page, err := fetchLatest(context.Background(), srv.Client(), srv.URL)
	if err != nil || tag != "v0.2.0" || page == "" {
		t.Fatalf("%q %q %v", tag, page, err)
	}
}
