package app

import "testing"

func TestSliceCreateCommand(t *testing.T) {
	if got := sliceCreateCommand(14.074, "ANT1"); got != "slice create freq=14.074000 mode=DIGU ant=ANT1" {
		t.Fatal(got)
	}
	if got := sliceCreateCommand(7.0475, ""); got != "slice create freq=7.047500 mode=DIGU" {
		t.Fatal(got)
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
