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

func TestAmplifier(t *testing.T) {
	s := &Service{}
	s.resetRadioLocked()
	// The tuner also reports as "amplifier"; it must not count.
	s.applyRigStatusLocked("amplifier 0x22222222 model=TunerGeniusXL ip=10.0.0.9 ant=ANT1,ANT2")
	if st := s.RigState(); st.Amp.Present {
		t.Fatal("tuner taken as amplifier")
	}
	if !s.applyRigStatusLocked("amplifier 0x11111111 model=PowerGeniusXL ip=10.0.0.8 port=9008 serial_num=1234 state=STANDBY") {
		t.Fatal("amplifier status not taken")
	}
	st := s.RigState()
	if !st.Amp.Present || st.Amp.State != "STANDBY" || st.Amp.Operate || st.Amp.Model != "PowerGeniusXL" {
		t.Fatalf("%+v", st.Amp)
	}
	s.applyRigStatusLocked("amplifier 0x11111111 state=TRANSMIT_A")
	if st := s.RigState(); !st.Amp.Operate {
		t.Fatalf("transmit not operate: %+v", st.Amp)
	}

	// Meters: amplifier meters by handle, tuner meters ignored.
	s.meters.applyMeterStatus("meter 30.src=AMP#30.num=0x11111111#30.nam=FWD#30.unit=dBm#31.src=AMP#31.num=0x11111111#31.nam=RL#31.unit=dB#32.src=AMP#32.num=0x11111111#32.nam=TEMP#32.unit=degC#33.src=AMP#33.num=0x11111111#33.nam=ID#33.unit=Amps#34.src=AMP#34.num=0x11111111#34.nam=DRV#34.unit=dBm#40.src=AMP#40.num=0x22222222#40.nam=FWD#40.unit=dBm")
	s.meters.update([]flex.MeterValue{
		{ID: 30, Raw: 60 * 128}, // 60 dBm = 1000 W
		{ID: 31, Raw: 20 * 128}, // RL 20 dB ≈ SWR 1.22
		{ID: 32, Raw: 45 * 64},  // 45 °C
		{ID: 33, Raw: 30 * 256}, // 30 A
		{ID: 34, Raw: 47 * 128}, // 47 dBm ≈ 50 W drive
		{ID: 40, Raw: 70 * 128}, // tuner, ignored
	}, time.Now())
	st = s.RigState()
	a := st.Amp
	if !a.Meters || math.Abs(a.FwdW-1000) > 1 || math.Abs(a.SWR-1.22) > 0.01 || a.TempC != 45 || a.CurrentA != 30 || math.Abs(a.DriveW-50) > 1 {
		t.Fatalf("%+v", a)
	}
	if st.FwdW != 0 {
		t.Fatal("amplifier power counted as radio power")
	}

	s.applyRigStatusLocked("amplifier 0x11111111 removed")
	if st := s.RigState(); st.Amp.Present {
		t.Fatal("removed amplifier still present")
	}
}

func TestReturnLoss(t *testing.T) {
	for _, c := range []struct{ rl, swr float64 }{{60, 1}, {20, 1.222}, {9.54, 2.0}, {0, 99.9}} {
		if got := returnLossToSWR(c.rl); math.Abs(got-c.swr) > 0.01 {
			t.Errorf("RL %.2f: %.3f, want %.3f", c.rl, got, c.swr)
		}
	}
}

func TestSWRTripAmp(t *testing.T) {
	var m meterTable
	m.fwdW, m.swr = 50, 1.1 // radio side fine
	m.ampSeen, m.ampFwdW, m.ampSWR = true, 800, 3.5
	t0 := time.Now()
	m.swrTrip(3, true, t0)
	if !m.swrTrip(3, true, t0.Add(1100*time.Millisecond)) {
		t.Fatal("no trip on amplifier SWR")
	}
}

func TestTunerGeniusXL(t *testing.T) {
	s := &Service{}
	s.resetRadioLocked()
	s.applyRigStatusLocked("amplifier 0x22222222 model=TunerGeniusXL ip=10.0.0.9 serial_num=99 ant=ANT1,ANT2")
	s.applyRigStatusLocked("atu 0x22222222 operate=1 bypass=0 tuning=1 relayC1=12 relayL=40 relayC2=7 antA=2")
	st := s.RigState()
	tu := st.Tuner
	if !tu.Present || !tu.Operate || tu.Bypass || !tu.Tuning || tu.RelayC1 != 12 || tu.RelayL != 40 || tu.RelayC2 != 7 || tu.AntA != 2 {
		t.Fatalf("%+v", tu)
	}
	if st.Amp.Present {
		t.Fatal("tuner shown as amplifier")
	}
	// The radio's own ATU status still goes to the ATU fields.
	s.applyRigStatusLocked("atu status=TUNE_BYPASS atu_enabled=0")
	if st := s.RigState(); st.ATUStatus != "TUNE_BYPASS" || !st.Tuner.Present {
		t.Fatalf("%+v", st)
	}
	s.meters.applyMeterStatus("meter 50.src=AMP#50.num=0x22222222#50.nam=FWD#50.unit=dBm#51.src=AMP#51.num=0x22222222#51.nam=RL#51.unit=dB")
	s.meters.update([]flex.MeterValue{{ID: 50, Raw: 50 * 128}, {ID: 51, Raw: 20 * 128}}, time.Now())
	tu = s.RigState().Tuner
	if !tu.Meters || math.Abs(tu.FwdW-100) > 0.5 || math.Abs(tu.SWR-1.22) > 0.01 {
		t.Fatalf("%+v", tu)
	}
	// "atu <handle>" alone (no amplifier line first) makes a tuner too.
	s2 := &Service{}
	s2.resetRadioLocked()
	s2.applyRigStatusLocked("atu 0x33333333 operate=0 bypass=1 tuning=0")
	if tu := s2.RigState().Tuner; !tu.Present || tu.Operate || !tu.Bypass {
		t.Fatalf("%+v", tu)
	}
}
