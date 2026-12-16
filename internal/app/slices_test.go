package app

import (
	"reflect"
	"testing"
)

func TestApplySliceStatus(t *testing.T) {
	m := map[int]SliceInfo{}
	s, ok := applySliceStatus("slice 1 in_use=1 sample_rate=24000 RF_frequency=14.114800 client_handle=0x3BC57EBD index_letter=B rxant=ANT2 mode=USB dax=0", m)
	if !ok {
		t.Fatal("not recognised")
	}
	want := SliceInfo{Index: 1, Letter: "B", InUse: true, FreqMHz: 14.1148, Mode: "USB", RxAnt: "ANT2", ClientHandle: "0x3BC57EBD"}
	if !reflect.DeepEqual(s, want) {
		t.Errorf("got %+v, want %+v", s, want)
	}

	// Partial update keeps the other fields.
	s, _ = applySliceStatus("slice 1 mode=DIGU", m)
	if s.Mode != "DIGU" || s.FreqMHz != 14.1148 || s.Letter != "B" {
		t.Errorf("partial update: %+v", s)
	}

	s, _ = applySliceStatus("slice 1 in_use=0", m)
	if s.InUse {
		t.Error("in_use=0 not applied")
	}

	if _, ok := applySliceStatus("radio slices=8", m); ok {
		t.Error("radio status taken as slice")
	}
}
