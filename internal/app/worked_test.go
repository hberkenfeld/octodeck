package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/config"
	"github.com/hberkenfeld/octodeck/internal/decoder"
	"github.com/hberkenfeld/octodeck/internal/wavelog"
	"github.com/hberkenfeld/octodeck/internal/worked"
)

func TestWorkedFromADIF(t *testing.T) {
	dir := t.TempDir()
	q1 := wavelog.QSO{Call: "TA2ANK", Mode: "FT8", FreqHz: 21_075_872, TimeOn: time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)}
	q2 := wavelog.QSO{Call: "DL1ABC", Mode: "FT4", FreqHz: 14_081_000, TimeOn: time.Date(2025, 5, 1, 12, 0, 0, 0, time.UTC)}
	data := "OctoDeck ADIF log\n<adif_ver:5>3.1.4 <programid:8>OctoDeck <eoh>\n" + q1.ADIF() + "\n" + q2.ADIF() + "\n"
	if err := os.WriteFile(filepath.Join(dir, "octodeck.adi"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Display.WorkedYear = 2026
	if err := config.Save(filepath.Join(dir, "config.json"), cfg); err != nil {
		t.Fatal(err)
	}
	s, err := New(filepath.Join(dir, "config.json"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer Close(s)

	res := []decoder.Decode{
		{Message: "CQ TA2ANK KM69", Mode: decoder.FT8},
		{Message: "CQ RC7LL KN97", Mode: decoder.FT8},
		{Message: "DF1QR TA2ANK RR73", Mode: decoder.FT8},
		{Message: "CQ DL2XYZ JO31", Mode: decoder.FT8},
		{Message: "DF1QR TA2ANK -10", Mode: decoder.FT8},
	}
	s.markWorked(res, 21.074)
	if !res[0].Worked || res[1].Worked || !res[2].Worked {
		t.Errorf("worked marks = %v %v %v", res[0].Worked, res[1].Worked, res[2].Worked)
	}
	if res[0].New != nil {
		t.Errorf("TA2ANK: new %v", res[0].New)
	}
	if !reflect.DeepEqual(res[1].New, []string{worked.NewDXCC, worked.NewZone, worked.NewCall}) {
		t.Errorf("RC7LL: new %v", res[1].New)
	}
	// DL worked in 2025 on 20 m FT4 only.
	want := []string{worked.NewDXCCYear, worked.NewZoneYear, worked.NewDXCCBand, worked.NewDXCCMode, worked.NewCall}
	if !reflect.DeepEqual(res[3].New, want) {
		t.Errorf("DL2XYZ: new %v, want %v", res[3].New, want)
	}
	if res[4].New != nil || res[4].Worked {
		t.Errorf("report message must not be marked: %+v", res[4])
	}

	// A QSO logged now counts at once.
	s.addWorked("RC7LL", "15m", "FT8")
	res = []decoder.Decode{{Message: "CQ RC7LL KN97", Mode: decoder.FT8}}
	s.markWorked(res, 21.074)
	// The year is fixed to 2026 here, so a QSO logged in a later year
	// may still leave the "new this year" marks; nothing else remains.
	if !res[0].Worked {
		t.Errorf("after logging: %+v", res[0])
	}
	for _, n := range res[0].New {
		if time.Now().UTC().Year() == 2026 || !strings.HasSuffix(n, "Year") {
			t.Errorf("after logging: new %v", res[0].New)
			break
		}
	}
}

// fakeWavelog serves api/get_contacts_adif in pages.
type fakeWavelog struct {
	mu    sync.Mutex
	qsos  []string // ADIF records, ID = index+1
	calls []int    // fetchfromid of each request
}

func (f *fakeWavelog) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body struct {
		From  int `json:"fetchfromid"`
		Limit int `json:"limit"`
	}
	json.NewDecoder(r.Body).Decode(&body)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, body.From)
	var sb strings.Builder
	n, last := 0, body.From
	for i := body.From; i < len(f.qsos) && n < body.Limit; i++ {
		sb.WriteString(f.qsos[i])
		n++
		last = i + 1
	}
	if n == 0 {
		fmt.Fprintf(w, `{"status":"successful","lastfetchedid":%d,"exported_qsos":0,"adif":null}`, body.From)
		return
	}
	out, _ := json.Marshal(map[string]any{"status": "successful", "lastfetchedid": last, "exported_qsos": n, "adif": "<eoh>" + sb.String()})
	w.Write(out)
}

func TestWavelogSync(t *testing.T) {
	fw := &fakeWavelog{qsos: []string{
		// DXCC 230 (Germany) for a call cty.dat resolves to DL; DXCC 291 for
		// a K call. VP8 is logged with code 240, so it is DXCC-worked.
		"<call:4>DL1T<band:3>20m<mode:3>FT8<qso_date:8>20260102<dxcc:3>230<cqz:2>14<lotw_qsl_rcvd:1>Y<eor>",
		"<call:5>K1ABC<band:3>40m<mode:3>FT8<qso_date:8>20250102<dxcc:3>291<cqz:1>5<eor>",
		"<call:6>VP8ABC<band:3>20m<mode:3>SSB<qso_date:8>20240102<dxcc:3>240<cqz:2>13<eor>",
	}}
	srv := httptest.NewServer(fw)
	defer srv.Close()
	dir := t.TempDir()
	cfg := config.Default()
	cfg.Wavelog = config.Wavelog{URL: srv.URL, APIKey: "k", StationProfileID: "1", WorkedStationIDs: "1, 3"}
	cfg.Display.WorkedYear = 2026
	if err := config.Save(filepath.Join(dir, "config.json"), cfg); err != nil {
		t.Fatal(err)
	}
	s, err := New(filepath.Join(dir, "config.json"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer Close(s)
	s.syncWavelog(s.bg)
	if st := s.WorkedState(); st.WavelogQSOs != 3 || st.Error != "" || st.Year != 2026 {
		t.Fatalf("state after sync: %+v", st)
	}
	res := []decoder.Decode{
		{Message: "CQ VP8XYZ GD18", Mode: decoder.FT8},
		{Message: "CQ DL2XYZ JO31", Mode: decoder.FT8},
	}
	s.markWorked(res, 14.074)
	if !reflect.DeepEqual(res[0].New, []string{worked.NewDXCCYear, worked.NewZoneYear, worked.NewDXCCMode, worked.NewCall}) {
		t.Errorf("VP8XYZ: %v", res[0].New)
	}
	if !reflect.DeepEqual(res[1].New, []string{worked.NewCall}) {
		t.Errorf("DL2XYZ: %v", res[1].New)
	}

	// Incremental sync picks up only new QSOs; a restart uses the cache.
	fw.mu.Lock()
	fw.qsos = append(fw.qsos, "<call:5>EA8AA<band:3>20m<mode:3>FT8<qso_date:8>20260301<eor>")
	fw.calls = nil
	fw.mu.Unlock()
	s.syncWavelog(s.bg)
	fw.mu.Lock()
	if len(fw.calls) != 1 || fw.calls[0] != 3 {
		t.Errorf("incremental requests: %v", fw.calls)
	}
	fw.mu.Unlock()
	if st := s.WorkedState(); st.WavelogQSOs != 4 {
		t.Errorf("after incremental sync: %+v", st)
	}
	s2, err := New(filepath.Join(dir, "config.json"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer Close(s2)
	if st := s2.WorkedState(); st.WavelogQSOs != 4 {
		t.Errorf("from cache: %+v", st)
	}
}

func TestWavelogStations(t *testing.T) {
	if got := wavelogStations(config.Wavelog{StationProfileID: "2"}); !reflect.DeepEqual(got, []int{2}) {
		t.Errorf("default: %v", got)
	}
	if got := wavelogStations(config.Wavelog{StationProfileID: "2", WorkedStationIDs: "1; 3,x"}); !reflect.DeepEqual(got, []int{1, 3}) {
		t.Errorf("list: %v", got)
	}
}
