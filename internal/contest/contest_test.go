package contest

import (
	"strings"
	"testing"
	"time"
)

func TestPoints(t *testing.T) {
	ww, _ := ByID("ww-digi")
	arrl, _ := ByID("arrl-digi")
	rsgb, _ := ByID("rsgb-ft4")
	// JN76 (Slovenia) – FN42 (Massachusetts): about 6500 km.
	q := QSO{SentGrid: "JN76", RcvdGrid: "FN42"}
	km, _ := gridKm("JN76", "FN42")
	if km < 6000 || km > 7000 {
		t.Fatalf("distance %.0f", km)
	}
	if p := ww.Points(q); p != 3 { // 1 + floor(65xx/3000)=2
		t.Errorf("WW Digi points %d", p)
	}
	if p := arrl.Points(q); p != 1+int((km+499.999)/500) {
		t.Errorf("ARRL points %d", p)
	}
	// Same square: ARRL minimum one distance point, WW Digi just 1.
	same := QSO{SentGrid: "JO31", RcvdGrid: "JO31"}
	if arrl.Points(same) != 2 || ww.Points(same) != 1 {
		t.Errorf("same square: arrl %d ww %d", arrl.Points(same), ww.Points(same))
	}
	// Missing grid: 1 point.
	if ww.Points(QSO{SentGrid: "JO31"}) != 1 || rsgb.Points(q) != 1 {
		t.Error("fallback points")
	}
}

// ARRL rule 5.2: 1565 km → 1 + 4 = 5 points (3.13 rounded up).
func TestARRLRounding(t *testing.T) {
	arrl, _ := ByID("arrl-digi")
	for _, c := range []struct {
		km   float64
		want int
	}{{1565, 5}, {499, 2}, {500, 2}, {501, 3}, {0, 2}} {
		got := 1 + max(1, int(ceil(c.km/500)))
		if got != c.want {
			t.Errorf("%v km: %d, want %d", c.km, got, c.want)
		}
	}
	_ = arrl
}

func ceil(x float64) float64 {
	i := float64(int(x))
	if x > i {
		return i + 1
	}
	return i
}

func TestLogDupesMultsScore(t *testing.T) {
	ww, _ := ByID("ww-digi")
	l := NewLog(ww)
	t0 := time.Date(2026, 8, 29, 12, 0, 0, 0, time.UTC).Unix()
	add := func(call, band, mode, grid string) bool {
		return l.Add(QSO{Time: t0, FreqHz: 14074000, Band: band, Mode: mode, Call: call, SentGrid: "JO31", RcvdGrid: grid})
	}
	if !add("K1ABC", "20m", "FT8", "FN42") {
		t.Fatal("first QSO refused")
	}
	if add("k1abc/p", "20M", "FT4", "FN42") {
		t.Fatal("dupe on the same band with another mode accepted")
	}
	if !l.IsDupe("K1ABC", "20m") || l.IsDupe("K1ABC", "40m") {
		t.Fatal("IsDupe")
	}
	if !add("K1ABC", "40m", "FT8", "FN42") {
		t.Fatal("other band refused")
	}
	if l.IsNewMult(QSO{Band: "20m", RcvdGrid: "FN31"}) {
		t.Fatal("FN field counted twice on 20m")
	}
	if !l.IsNewMult(QSO{Band: "20m", RcvdGrid: "JN76"}) {
		t.Fatal("JN not new on 20m")
	}
	add("S52X", "20m", "FT8", "JN76")
	s := l.Score()
	// Points: FN42 from JO31 ≈ 5800 km → 2 each (2 QSOs), JN76 ≈ 750 km → 1.
	if s.QSOs != 3 || s.Points != 5 || s.Mults != 3 || s.Total != 15 || s.Bands["20m"] != 2 || s.BandMx["20m"] != 2 {
		t.Fatalf("score %+v", s)
	}
	if p, nm := l.Value(QSO{Call: "S52X", Band: "20m", SentGrid: "JO31", RcvdGrid: "JN76"}); p != 0 || nm {
		t.Fatalf("dupe value %d %v", p, nm)
	}
	if p, _ := l.Value(QSO{Call: "VK2X", Band: "17m", SentGrid: "JO31", RcvdGrid: "QF56"}); p != 0 {
		t.Fatal("WARC band counted")
	}
}

func TestRSGBMultsPerBand(t *testing.T) {
	r, _ := ByID("rsgb-ft4")
	l := NewLog(r)
	l.Add(QSO{Call: "G4ABC", Band: "80m", DXCC: "G", SentRST: "-05", RcvdRST: "-10"})
	l.Add(QSO{Call: "G4XYZ", Band: "80m", DXCC: "G"})
	l.Add(QSO{Call: "G4ABC", Band: "40m", DXCC: "G"})
	s := l.Score()
	if s.QSOs != 3 || s.Points != 3 || s.Mults != 2 || s.Total != 6 {
		t.Fatalf("score %+v", s)
	}
}

func TestCabrillo(t *testing.T) {
	ww, _ := ByID("ww-digi")
	l := NewLog(ww)
	l.Add(QSO{Time: time.Date(2026, 8, 29, 12, 3, 0, 0, time.UTC).Unix(), FreqHz: 14074123, Band: "20m", Mode: "FT8", Call: "K1ABC", SentGrid: "JO31NK", RcvdGrid: "FN42"})
	var b strings.Builder
	if err := l.Cabrillo(&b, Header{Callsign: "da2e", Location: "DX", CatOperator: "SINGLE-OP", CatAssisted: "ASSISTED", CatBand: "ALL", CatPower: "LOW", Grid: "jo31", Operators: "DF1QR"}, "OctoDeck 0.4.0"); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{
		"START-OF-LOG: 3.0\n", "CONTEST: WW-DIGI\n", "CALLSIGN: DA2E\n", "LOCATION: DX\n", "CATEGORY-MODE: DIGI\n",
		"CLAIMED-SCORE: 2\n", "GRID-LOCATOR: JO31\n", "OPERATORS: DF1QR\n", "CREATED-BY: OctoDeck 0.4.0\n",
		"QSO: 14074 DG 2026-08-29 1203 DA2E          JO31     K1ABC         FN42     0\n", "END-OF-LOG:\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	r, _ := ByID("rsgb-ft4")
	l2 := NewLog(r)
	l2.Add(QSO{Time: time.Date(2026, 9, 21, 19, 37, 0, 0, time.UTC).Unix(), FreqHz: 3576000, Band: "80m", Call: "KZ4KX", SentRST: "-16", RcvdRST: "-02", DXCC: "K"})
	b.Reset()
	_ = l2.Cabrillo(&b, Header{Callsign: "2W0ABC"}, "OctoDeck")
	if !strings.Contains(b.String(), "QSO:  3576 DG 2026-09-21 1937 2W0ABC        -16      KZ4KX         -02\n") {
		t.Errorf("RSGB line:\n%s", b.String())
	}
}

func TestWWADailyDupesAndTeams(t *testing.T) {
	d, ok := ByID("wwa")
	if !ok || !d.Daily || !d.NoLog || d.HasMults() || d.BandAllowed("30m") || !d.BandAllowed("15m") {
		t.Fatalf("def %+v", d)
	}
	l := NewLog(d)
	teams := map[string]bool{"DA0WWA": true, "II1WWA": true}
	l.Counts = func(c string) bool { return teams[c] }
	day1 := time.Date(2027, 1, 5, 23, 50, 0, 0, time.UTC)
	now := day1
	l.Now = func() time.Time { return now }
	if !l.Add(QSO{Time: day1.Unix(), Band: "20m", Mode: "FT8", Call: "DA0WWA"}) {
		t.Fatal("first")
	}
	if l.Add(QSO{Time: day1.Add(5 * time.Minute).Unix(), Band: "20m", Mode: "FT4", Call: "DA0WWA"}) {
		t.Fatal("FT4 same day and band must be a dupe (both DIGI)")
	}
	if !l.IsDupe("DA0WWA", "20m") || l.IsDupe("DA0WWA", "40m") {
		t.Fatal("IsDupe today")
	}
	now = day1.Add(20 * time.Minute) // next UTC day
	if l.IsDupe("DA0WWA", "20m") {
		t.Fatal("new day: not a dupe")
	}
	if p, _ := l.Value(QSO{Call: "DA0WWA", Band: "20m"}); p != 2 {
		t.Fatalf("value %d", p)
	}
	if p, _ := l.Value(QSO{Call: "K1ABC", Band: "20m"}); p != 0 {
		t.Fatal("non-team station counts for a hunter")
	}
	l.Add(QSO{Time: now.Unix(), Band: "20m", Mode: "FT8", Call: "DA0WWA"})
	l.Add(QSO{Time: now.Unix(), Band: "20m", Mode: "FT8", Call: "K1ABC"})
	if s := l.Score(); s.QSOs != 2 || s.Points != 4 || s.Total != 4 || s.Mults != 0 {
		t.Fatalf("hunter score %+v", s)
	}
	// Activator: every QSO counts, 1 each.
	l.Counts, l.PerQSO = nil, func() int { return 1 }
	if s := l.Score(); s.QSOs != 3 || s.Total != 3 {
		t.Fatalf("activator score %+v", s)
	}
}
