package wwa

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

const page = `<div class="team"><img src="/static/flags/mu.svg"> <a href="https://www.qrz.com/db/3B8WWA">3B8WWA</a> Mauritius
Coordinator: <a href="https://www.qrz.com/db/3B8BAP">3B8BAP</a> <a href="https://www.qrz.com/db/3B8XX">3B8XX</a></div>
<div class="team"><img src="https://hamaward.cloud/static/flags/de.svg"><a href="https://www.qrz.com/db/da0wwa">DA0WWA</a> Germany
<a href="https://www.qrz.com/db/DF1QR">DF1QR</a></div>
<div><img src="/static/flags/cn.svg"><a href="https://www.qrz.com/db/BY1RX">BY1RX</a> China</div>
<img src="/static/flags/xx.svg"> no link here
`

func TestParseTeams(t *testing.T) {
	got := ParseTeams(page)
	if want := []string{"3B8WWA", "BY1RX", "DA0WWA"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
}

func TestFetchSaveLoad(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			w.WriteHeader(400)
		}
		w.Write([]byte(page))
	}))
	defer srv.Close()
	calls, err := Fetch(context.Background(), nil, srv.URL, "OctoDeck test")
	if err != nil || len(calls) != 3 {
		t.Fatalf("%v %v", calls, err)
	}
	p := filepath.Join(t.TempDir(), "t.json")
	if err := Save(p, Teams{Calls: calls, Updated: time.Unix(5, 0)}); err != nil {
		t.Fatal(err)
	}
	if l, err := Load(p); err != nil || len(l.Calls) != 3 || l.Updated.Unix() != 5 {
		t.Fatalf("%+v %v", l, err)
	}
	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("<html></html>")) }))
	defer empty.Close()
	if _, err := Fetch(context.Background(), nil, empty.URL, "x"); err == nil {
		t.Fatal("empty page accepted")
	}
}

func TestWorkedAndWindow(t *testing.T) {
	var w Worked
	d := time.Date(2027, 1, 3, 23, 59, 0, 0, time.UTC)
	w.Add("DA0WWA/P", "20M", d)
	if !w.Has("da0wwa", "20m", d.Add(30*time.Second)) || w.Has("DA0WWA", "20m", d.Add(2*time.Minute)) || w.Has("DA0WWA", "40m", d) {
		t.Fatal("worked per day and band")
	}
	if !InWindow(d) || InWindow(time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)) || !InWindow(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatal("window")
	}
	for _, c := range []struct {
		t    time.Time
		want bool
	}{
		{time.Date(2027, 6, 27, 23, 59, 59, 0, time.UTC), false},
		{time.Date(2027, 6, 28, 0, 0, 0, 0, time.UTC), true},
		{time.Date(2027, 7, 4, 23, 59, 59, 0, time.UTC), true},
		{time.Date(2027, 7, 5, 0, 0, 0, 0, time.UTC), false},
		{time.Date(2027, 6, 28, 1, 0, 0, 0, time.FixedZone("CEST", 2*3600)), false}, // 27.6. 23:00 UTC
	} {
		if InWindow(c.t) != c.want {
			t.Errorf("%v: %v", c.t, !c.want)
		}
	}
	s := NewSet([]string{"DA0WWA"})
	if !s.Has("da0wwa/p") || s.Has("DL1ABC") {
		t.Fatal("set")
	}
}
