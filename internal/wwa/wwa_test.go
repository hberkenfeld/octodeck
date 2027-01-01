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

func TestParseTeamsOtherLayouts(t *testing.T) {
	emoji := "<li>🇩🇴 <a href=\"https://www.qrz.com/db/HI5WWA\">HI5 WWA</a> Dominican Rep. <a href=\"https://www.qrz.com/db/HI8ABC\">HI8ABC</a></li>" +
		"<li>🇨🇳 <a href=\"https://qrz.com/lookup?callsign=B7X\">B7X</a></li>"
	if got := ParseTeams(emoji); !reflect.DeepEqual(got, []string{"B7X", "HI5WWA"}) {
		t.Fatalf("emoji flags: %v", got)
	}
	cdn := `<img src="https://flagcdn.com/w40/it.png"><a href="https://www.qrz.com/db/II1WWA">II1WWA</a>`
	if got := ParseTeams(cdn); !reflect.DeepEqual(got, []string{"II1WWA"}) {
		t.Fatalf("flagcdn: %v", got)
	}
	icons := `<span class="fi fi-de"></span><a href="https://www.qrz.com/db/DA0WWA">x</a>`
	if got := ParseTeams(icons); !reflect.DeepEqual(got, []string{"DA0WWA"}) {
		t.Fatalf("flag-icons: %v", got)
	}
	noFlags := `<a href="https://www.qrz.com/db/EA3WWA">EA3WWA</a> <a href="https://www.qrz.com/db/EA3XYZ">EA3XYZ</a>`
	if got := ParseTeams(noFlags); !reflect.DeepEqual(got, []string{"EA3WWA"}) {
		t.Fatalf("no flags: %v", got)
	}
	if !IsWWACall("HI5WWA") || !IsWWACall("da0wwa/p") || IsWWACall("WWA") || IsWWACall("DL1WW") {
		t.Fatal("IsWWACall")
	}
	if !(Set{}).Has("TM1WWA") {
		t.Fatal("suffix fallback")
	}
}

func TestParseTeamsEncodedCall(t *testing.T) {
	page := `<img src="/static/flags/de.svg"> <a href="https://www.qrz.com/db/da0wwa">DA0WWA</a>
<a href="https://www.qrz.com/db/DL1ABC">DL1ABC</a>
<img src="/static/flags/us.svg"><a href="https://www.qrz.com/db/N1%57">N<!--1a2b-->1W</a>
<img src="/static/flags/hr.svg"><a href="https://www.qrz.com/db/9A0WW%41">9A0WWA</a>`
	got := map[string]bool{}
	for _, c := range ParseTeams(page) {
		got[c] = true
	}
	for _, c := range []string{"DA0WWA", "N1W", "9A0WWA"} {
		if !got[c] {
			t.Errorf("%s missing: %v", c, got)
		}
	}
	if got["N1"] || got["9A0WW"] || got["DL1ABC"] || len(got) != 3 {
		t.Errorf("teams = %v", got)
	}
	if !Band("20m") || Band("17m") || Band("30M") || !Band("10M") {
		t.Error("Band")
	}
}
