package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/wavelog"
	"github.com/hberkenfeld/octodeck/internal/worked"
)

type fakeDialogs struct{ open, save string }

func (f fakeDialogs) OpenFile(string) (string, error)         { return f.open, nil }
func (f fakeDialogs) SaveFile(string, string) (string, error) { return f.save, nil }

const importADIF = `Export from another logger
<ADIF_VER:5>3.1.4 <EOH>
<CALL:5>K1ABC <BAND:3>20m <MODE:3>FT8 <QSO_DATE:8>20250101 <TIME_ON:6>120000 <DXCC:3>291 <EOR>
<CALL:5>JA1XY <BAND:3>40m <MODE:2>CW <QSO_DATE:8>20250102 <TIME_ON:4>0815 <EOR>
<CALL:5>K1ABC <BAND:3>20m <MODE:3>FT8 <QSO_DATE:8>20250101 <TIME_ON:6>120030 <EOR>
`

func TestADIFImportExport(t *testing.T) {
	dir := t.TempDir()
	s, err := New(filepath.Join(dir, "c.json"), func(string, any) {})
	if err != nil {
		t.Fatal(err)
	}
	// Import: 3 records, the third repeats the first (same minute).
	res, err := s.importADIFData("other.adi", importADIF)
	if err != nil || res.Records != 3 || res.Added != 2 || res.Duplicates != 1 {
		t.Fatalf("import: %+v %v", res, err)
	}
	if res, _ := s.importADIFData("other.adi", importADIF); res.Added != 0 || res.Duplicates != 3 {
		t.Fatalf("second import: %+v", res)
	}
	if s.WorkedState().ImportedQSOs != 2 || !s.wlog.Load().Check(worked.Query{Call: "JA1XY", Band: "40m", Mode: "CW"}).Worked {
		t.Fatalf("worked-before: %+v", s.WorkedState())
	}

	// Own QSOs.
	for i, call := range []string{"DL1AAA", "DL2BBB", "DL3CCC"} {
		on := time.Date(2026, 12, 10+i, 18, 0, 0, 0, time.UTC)
		q := wavelog.QSO{Call: call, Mode: "FT8", FreqHz: 14074000, TimeOn: on, TimeOff: on.Add(time.Minute)}
		if err := s.appendADIF(q); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(dir, "out.adi")
	SetFileDialogs(s, fakeDialogs{save: out})
	read := func() string {
		b, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}

	// Date range: does not move the mark.
	r, err := s.ExportADIF(ExportRequest{From: "2026-12-11", To: "2026-12-11"})
	if err != nil || r.QSOs != 1 || !strings.Contains(read(), "DL2BBB") {
		t.Fatalf("range: %+v %v", r, err)
	}
	if st := s.ADIFState(); st.LastExport != "" || st.NewSince != 3 {
		t.Fatalf("state after range: %+v", st)
	}
	// Since last (first time: all own QSOs).
	if r, err = s.ExportADIF(ExportRequest{SinceLast: true}); err != nil || r.QSOs != 3 {
		t.Fatalf("since last: %+v %v", r, err)
	}
	if got := splitADIF(read()); len(got) != 3 || got[0].fields["call"] != "DL1AAA" {
		t.Fatalf("export content: %v", got)
	}
	if st := s.ADIFState(); st.NewSince != 0 || st.LastExportTo != "2026-12-12T18:01:00Z" {
		t.Fatalf("state after export: %+v", st)
	}
	if _, err = s.ExportADIF(ExportRequest{SinceLast: true}); err == nil {
		t.Fatal("nothing new, want error")
	}
	// A new QSO is exported next time.
	on := time.Date(2026, 12, 13, 19, 0, 0, 0, time.UTC)
	_ = s.appendADIF(wavelog.QSO{Call: "DL4DDD", Mode: "FT4", FreqHz: 7047500, TimeOn: on, TimeOff: on})
	if r, err = s.ExportADIF(ExportRequest{SinceLast: true}); err != nil || r.QSOs != 1 || !strings.Contains(read(), "DL4DDD") {
		t.Fatalf("new QSO: %+v %v", r, err)
	}
	// All with imported.
	if r, err = s.ExportADIF(ExportRequest{IncludeImported: true}); err != nil || r.QSOs != 6 {
		t.Fatalf("all+imported: %+v %v", r, err)
	}
	if _, err = s.ExportADIF(ExportRequest{From: "2026-12-12", To: "2026-12-01"}); err == nil {
		t.Fatal("reversed range accepted")
	}
	// Logbook: own QSOs only, newest first.
	lb := s.Logbook()
	if len(lb) != 4 || lb[0].Call != "DL4DDD" || lb[0].Mode != "FT4" || lb[0].Date != "2026-12-13" || lb[3].Call != "DL1AAA" {
		t.Fatalf("logbook: %+v", lb)
	}
}
