package worked

import (
	"reflect"
	"testing"
)

func TestCheck(t *testing.T) {
	l := &Log{}
	l.Add(QSO{Call: "DL1T", Band: "20m", Mode: "FT8", Year: 2025, Entity: "DL", Zone: 14, Confirmed: true})
	l.Add(QSO{Call: "ea8abc", Band: "40M", Mode: "ft4", Year: 2026, Entity: "EA8", Zone: 33})

	cases := []struct {
		q      Query
		worked bool
		want   []string
	}{
		{Query{Call: "DL1T", Band: "20m", Mode: "FT8", Entity: "DL", Zone: 14, Year: 2026}, true,
			[]string{NewDXCCYear, NewZoneYear}},
		{Query{Call: "DL1T", Band: "15m", Mode: "FT8", Entity: "DL", Zone: 14, Year: 2025}, false,
			[]string{NewDXCCBand, NewCallBand}},
		{Query{Call: "DK2XX", Band: "20m", Mode: "FT4", Entity: "DL", Zone: 14, Year: 2025}, false,
			[]string{NewDXCCMode, NewCall}},
		{Query{Call: "VP8ABC", Band: "20m", Mode: "FT8", Entity: "VP8", Zone: 13, Year: 2026}, false,
			[]string{NewDXCC, NewZone, NewCall}},
		{Query{Call: "EA8ABC", Band: "40m", Mode: "FT4", Entity: "EA8", Zone: 33, Year: 2026}, true, nil},
		{Query{Call: "XX9XX", Band: "20m", Mode: "FT8"}, false, []string{NewCall}},
	}
	for _, c := range cases {
		st := l.Check(c.q)
		if st.Worked != c.worked || !reflect.DeepEqual(st.New, c.want) {
			t.Errorf("%+v: got %+v, want worked=%v new=%v", c.q, st, c.worked, c.want)
		}
	}
}

func TestConfirmedOnly(t *testing.T) {
	l := &Log{ConfirmedOnly: true}
	l.Add(QSO{Call: "VP8ABC", Band: "20m", Mode: "FT8", Year: 2026, Entity: "VP8", Zone: 13})
	st := l.Check(Query{Call: "VP8XYZ", Band: "20m", Mode: "FT8", Entity: "VP8", Zone: 13, Year: 2026})
	if !reflect.DeepEqual(st.New, []string{NewDXCC, NewZone, NewCall}) {
		t.Errorf("unconfirmed QSO counted: %+v", st)
	}
	st = l.Check(Query{Call: "VP8ABC", Band: "20m", Mode: "FT8", Entity: "VP8", Zone: 13, Year: 2026})
	if !st.Worked {
		t.Errorf("call checks must use all QSOs: %+v", st)
	}
}
