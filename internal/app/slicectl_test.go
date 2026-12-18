package app

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/hberkenfeld/octodeck/internal/config"
	"github.com/hberkenfeld/octodeck/internal/decoder"
)

func TestSliceCreateCommand(t *testing.T) {
	if got := sliceCreateCommand(14.074, "ANT1", ""); got != "slice create freq=14.074000 mode=DIGU ant=ANT1" {
		t.Fatal(got)
	}
	if got := sliceCreateCommand(7.0475, "", ""); got != "slice create freq=7.047500 mode=DIGU" {
		t.Fatal(got)
	}
	if got := sliceCreateCommand(7.074, "ANT2", "0x40000001"); got != "slice create freq=7.074000 mode=DIGU pan=0x40000001" {
		t.Fatal(got)
	}
	for in, want := range map[string]string{
		"0x40000001,0x42000001":       "0x40000001",
		"pan=0x40000002 wf=0x4200002": "0x40000002",
		"":                            "",
		"bad":                         "",
	} {
		if got := parsePanafallCreate(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestGUIClientChoice(t *testing.T) {
	s := &Service{
		clients: map[string]map[string]string{
			"AAA": {"client_id": "id-a"},
			"BBB": {"client_id": "id-b"},
			"CCC": {"program": "DAX"}, // non-GUI
		},
		slices: map[int]SliceInfo{
			0: {Index: 0, InUse: true, ClientHandle: "0xBBB"},
			1: {Index: 1, InUse: true, ClientHandle: "0xBBB"},
			2: {Index: 2, InUse: true, ClientHandle: "0xAAA"},
		},
	}
	if h, id, ok := s.guiClientLocked(); !ok || h != "BBB" || id != "id-b" {
		t.Fatalf("most slices: %s %s %v", h, id, ok)
	}
	s.boundTo = "AAA"
	if h, _, _ := s.guiClientLocked(); h != "AAA" {
		t.Fatalf("bound: %s", h)
	}
	s.boundTo = ""
	s.clients = map[string]map[string]string{"CCC": {}}
	if _, _, ok := s.guiClientLocked(); ok {
		t.Fatal("no GUI client expected")
	}
}

func TestSavedMode(t *testing.T) {
	saved := []config.SavedSlice{{FreqMHz: 14.074, Mode: "FT8"}, {FreqMHz: 7.0475, Mode: "FT4"}}
	for _, c := range []struct {
		f    float64
		want string
	}{{14.074, "FT8"}, {7.0475, "FT4"}, {21.140, "FT4"}, {18.100, "FT8"}, {10.136, "FT8"}} {
		if got := savedMode(saved, c.f); got != c.want {
			t.Errorf("%.4f: got %s, want %s", c.f, got, c.want)
		}
	}
}

func TestGUICommand(t *testing.T) {
	if guiCommand("") != "client gui" || guiCommand("ABC-1") != "client gui ABC-1" {
		t.Fatal(guiCommand(""), guiCommand("ABC-1"))
	}
}

func TestOtherGUIClients(t *testing.T) {
	s := &Service{clients: map[string]map[string]string{
		"AAA": {"client_id": "x"}, "BBB": {"client_id": "y"}, "CCC": {},
	}}
	if n := s.otherGUIClientsLocked("AAA"); n != 1 {
		t.Fatal(n)
	}
	s.gui = true
	if h, _, ok := s.guiClientLocked(); !ok || h != "" {
		t.Fatalf("standalone: own handle expected, got %q", h)
	}
}

func TestDecodedSlices(t *testing.T) {
	rx := map[int]*rxSlice{2: {mode: decoder.FT4}, 0: {mode: decoder.FT8}, 5: {mode: decoder.FT8}}
	sl := map[int]SliceInfo{
		0: {InUse: true, FreqMHz: 14.074, RxAnt: "ANT1"},
		2: {InUse: true, FreqMHz: 7.0475, RxAnt: "ANT2"},
		5: {InUse: false, FreqMHz: 3.573},
	}
	got := decodedSlicesLocked(rx, sl)
	if len(got) != 2 || got[0].FreqMHz != 14.074 || got[0].Mode != "FT8" || got[1].Mode != "FT4" || got[1].RxAnt != "ANT2" {
		t.Fatalf("%+v", got)
	}
}

func TestSaveConfigKeepsRadioState(t *testing.T) {
	dir := t.TempDir()
	s, err := New(filepath.Join(dir, "config.json"), nil)
	if err != nil {
		t.Fatal(err)
	}
	s.updateConfig(func(c *config.Config) {
		c.Radio.ClientID = "id-1"
		c.Radio.ClientHost = "10.0.0.5"
		c.Radio.Slices = []config.SavedSlice{{FreqMHz: 14.074, Mode: "FT8"}}
	})
	old := s.GetConfig()
	old.Radio.ClientID, old.Radio.Slices = "", nil // settings dialog with stale values
	old.Radio.Host = "10.0.0.5"
	if err := s.SaveConfig(old); err != nil {
		t.Fatal(err)
	}
	got, err := config.Load(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Radio.ClientID != "id-1" || len(got.Radio.Slices) != 1 || got.Radio.Host != "10.0.0.5" {
		t.Fatalf("%+v", got.Radio)
	}
}

func TestPanSlice(t *testing.T) {
	sl := map[int]SliceInfo{
		0: {Index: 0, Letter: "A", InUse: true, Pan: "0x40000000"},
		3: {Index: 3, Letter: "D", InUse: true, Pan: "0x40000001"},
		4: {Index: 4, Letter: "E", InUse: false, Pan: "0x40000002"},
	}
	if v, ok := panSliceLocked(sl, "0X40000001"); !ok || v.Letter != "D" {
		t.Fatalf("%v %+v", ok, v)
	}
	if _, ok := panSliceLocked(sl, "0x40000002"); ok {
		t.Fatal("slice not in use taken")
	}
}

func TestOwnDialAndStep(t *testing.T) {
	for _, c := range []struct {
		rf   int64
		want float64
	}{{14091300, 14090}, {21085600, 21085}, {14093800, 14093}, {7056500, 7055}, {10131800, 10131}, {18100900, 18100}} {
		if got := ownDialKHz(c.rf); got != c.want {
			t.Errorf("%d Hz: dial %.0f kHz, want %.0f", c.rf, got, c.want)
		}
	}
	if f := stepFreq(14.074, 1); math.Abs(f-14.0741) > 1e-9 {
		t.Fatal(f)
	}
	if f := stepFreq(14.07437, -2); math.Abs(f-14.0742) > 1e-9 {
		t.Fatal(f)
	}
}
