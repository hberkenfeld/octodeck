package app

import (
	"math"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/flex"
)

func TestMeterStatusAndValues(t *testing.T) {
	var m meterTable
	if !m.applyMeterStatus("meter 1.src=TX-#1.num=1#1.nam=FWDPWR#1.low=0.0#1.hi=53.0#1.unit=dBm#1.fps=20#2.src=TX-#2.nam=SWR#2.unit=SWR#3.src=RAD#3.nam=PATEMP#3.unit=degC#4.src=AMP#4.nam=FWDPWR#4.unit=dBm#5.src=TX-#5.nam=ALC#5.unit=dBFS") {
		t.Fatal("meter status not taken")
	}
	if m.applyMeterStatus("slice 0 RF_frequency=14.074") {
		t.Fatal("slice status taken as meter")
	}
	// 50 dBm = 100 W; SWR 1.5; 40 °C; the amplifier meter is ignored.
	vals := []flex.MeterValue{{ID: 1, Raw: 50 * 128}, {ID: 2, Raw: 192}, {ID: 3, Raw: 40 * 64}, {ID: 4, Raw: 60 * 128}, {ID: 5, Raw: -6 * 128}}
	m.update(vals, time.Now())
	if math.Abs(m.fwdW-100) > 0.5 || m.swr != 1.5 || m.paTemp != 40 || !m.seen || m.alc != -6 || !m.hasALC {
		t.Fatalf("fwd %.2f swr %.2f temp %.1f", m.fwdW, m.swr, m.paTemp)
	}
	// No carrier: 0 dBm → 0 W.
	m.update([]flex.MeterValue{{ID: 1, Raw: 0}}, time.Now())
	if m.fwdW != 0 {
		t.Fatalf("no carrier: %.4f W", m.fwdW)
	}
	m.applyMeterStatus("meter 2 removed")
	if _, ok := m.defs[2]; ok {
		t.Fatal("removed meter still defined")
	}
}

func TestSWRTrip(t *testing.T) {
	var m meterTable
	m.fwdW, m.swr = 50, 4
	t0 := time.Now()
	if m.swrTrip(3, true, t0) || m.swrTrip(3, true, t0.Add(500*time.Millisecond)) {
		t.Fatal("tripped too early")
	}
	if !m.swrTrip(3, true, t0.Add(1100*time.Millisecond)) {
		t.Fatal("no trip after 1.1 s")
	}
	// Off, not transmitting, low power or good SWR: never.
	m.swrHigh = time.Time{}
	for _, c := range []struct {
		max, fwd, swr float64
		tx            bool
	}{{0, 50, 4, true}, {3, 50, 4, false}, {3, 1, 4, true}, {3, 50, 2, true}} {
		m.fwdW, m.swr = c.fwd, c.swr
		m.swrTrip(c.max, c.tx, t0)
		if m.swrTrip(c.max, c.tx, t0.Add(2*time.Second)) {
			t.Fatalf("tripped: %+v", c)
		}
	}
}

func TestParseRFGainInfo(t *testing.T) {
	g, ok := parseRFGainInfo("-8,32,8")
	if !ok || g.Low != -8 || g.High != 32 || g.Step != 8 {
		t.Fatalf("%v %+v", ok, g)
	}
	for _, bad := range []string{"", "1,2", "10,0,8", "0,10,0", "a,b,c"} {
		if _, ok := parseRFGainInfo(bad); ok {
			t.Fatalf("accepted %q", bad)
		}
	}
}

func TestSliceAntennaStatus(t *testing.T) {
	m := map[int]SliceInfo{}
	si, ok := applySliceStatus("slice 0 in_use=1 ant_list=ANT1,ANT2,RX_A,XVTR tx_ant_list=ANT1,ANT2,XVTR agc_mode=slow pan=0x40000000 tx=1", m)
	if !ok || !si.TX || len(si.RxAntList) != 4 || si.TxAntList[2] != "XVTR" || si.AGC != "slow" || si.Pan != "0x40000000" {
		t.Fatalf("%+v", si)
	}
}

func TestRigStatus(t *testing.T) {
	s := &Service{}
	s.resetRadioLocked()
	if !s.applyRigStatusLocked("atu status=TUNE_SUCCESSFUL atu_enabled=1 memories_enabled=1") ||
		!s.applyRigStatusLocked("interlock state=READY tx_allowed=1 reason=") {
		t.Fatal("status not taken")
	}
	s.applyRigStatusLocked("display pan 0x40000000 rfgain=16 center=14.1")
	s.transmit["rfpower"] = "60"
	st := s.RigState()
	if !st.ATU || st.ATUStatus != "TUNE_SUCCESSFUL" || !st.ATUEnabled || st.Interlock != "READY" || !st.TXAllowed || st.RFPower != 60 {
		t.Fatalf("%+v", st)
	}
	if s.pans["0x40000000"]["rfgain"] != "16" {
		t.Fatal("pan status not kept")
	}
}
