package decoder

import (
	"testing"
	"time"
)

func TestSlotStart(t *testing.T) {
	ts := time.Date(2026, 12, 13, 9, 30, 22, 500_000_000, time.UTC)
	if got := FT8.SlotStart(ts); !got.Equal(time.Date(2026, 12, 13, 9, 30, 15, 0, time.UTC)) {
		t.Errorf("FT8 slot = %v", got)
	}
	if got := FT4.SlotStart(ts); !got.Equal(time.Date(2026, 12, 13, 9, 30, 22, 500_000_000, time.UTC)) {
		t.Errorf("FT4 slot = %v", got)
	}
	ts2 := ts.Add(-time.Millisecond)
	if got := FT4.SlotStart(ts2); !got.Equal(time.Date(2026, 12, 13, 9, 30, 15, 0, time.UTC)) {
		t.Errorf("FT4 slot = %v", got)
	}
}
