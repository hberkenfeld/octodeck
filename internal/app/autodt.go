package app

import (
	"math"
	"sort"
	"strconv"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
)

// Automatic DT correction (like JTDX/MSHV): most stations transmit on
// time, so the median DT of a slot's decodes shows how far our clock is
// off. The correction is added to the PC clock used for the RX slots and
// for keying, in damped steps.
const (
	autoDTMinDecodes = 8                // decodes needed in a slot
	autoDTDeadband   = 0.15             // s: smaller medians are left alone
	autoDTGain       = 0.5              // part of the median corrected per step
	autoDTMax        = 3 * time.Second  // largest correction
	autoDTHold       = 20 * time.Second // wait after a step (new slots settle)
)

// EventTimeCorr carries the automatic time correction in ms (float64).
const EventTimeCorr = "clock:correction"

func medianDT(res []decoder.Decode) (float64, bool) {
	var dts []float64
	for _, d := range res {
		if math.Abs(d.DT) <= 2.5 {
			dts = append(dts, d.DT)
		}
	}
	if len(dts) < autoDTMinDecodes {
		return 0, false
	}
	sort.Float64s(dts)
	n := len(dts)
	if n%2 == 1 {
		return dts[n/2], true
	}
	return (dts[n/2-1] + dts[n/2]) / 2, true
}

// autoDT adjusts the time correction from one slot's decodes.
func (s *Service) autoDT(res []decoder.Decode) {
	if !s.GetConfig().Clock.AutoDT {
		return
	}
	m, ok := medianDT(res)
	if !ok || math.Abs(m) < autoDTDeadband {
		return
	}
	now := time.Now()
	s.mu.Lock()
	if now.Sub(s.timeCorrAt) < autoDTHold {
		s.mu.Unlock()
		return
	}
	// Signals late in our window (DT > 0): our clock is ahead, so the
	// correction moves it back.
	step := time.Duration(-m * autoDTGain * float64(time.Second))
	old := time.Duration(s.timeCorr.Load())
	corr := old + step
	if corr > autoDTMax {
		corr = autoDTMax
	} else if corr < -autoDTMax {
		corr = -autoDTMax
	}
	step = corr - old
	if step == 0 {
		s.mu.Unlock()
		return
	}
	s.timeCorrAt = now
	s.timeCorr.Store(int64(corr))
	rxs := s.rxList()
	emit := s.emit
	s.mu.Unlock()
	shiftCollectors(rxs, step)
	if emit != nil {
		emit(EventTimeCorr, float64(corr)/float64(time.Millisecond))
		emit(EventRadioStatus, "auto DT: median DT "+fmtSec(m)+", time correction "+fmtSec(corr.Seconds()))
	}
}

func fmtSec(v float64) string {
	return strconv.FormatFloat(v, 'f', 2, 64) + " s"
}

// TimeCorrectionMs returns the current automatic time correction in ms.
func (s *Service) TimeCorrectionMs() float64 {
	return float64(s.timeCorr.Load()) / float64(time.Millisecond)
}

// ResetTimeCorrection sets the automatic time correction back to 0.
func (s *Service) ResetTimeCorrection() {
	s.mu.Lock()
	old := time.Duration(s.timeCorr.Load())
	s.timeCorr.Store(0)
	s.timeCorrAt = time.Time{}
	rxs := s.rxList()
	emit := s.emit
	s.mu.Unlock()
	shiftCollectors(rxs, -old)
	if emit != nil {
		emit(EventTimeCorr, 0.0)
	}
}

// rxList copies the receivers (s.mu held).
func (s *Service) rxList() []*rxSlice {
	out := make([]*rxSlice, 0, len(s.rx))
	for _, r := range s.rx {
		out = append(out, r)
	}
	return out
}

// shiftCollectors moves the RX slot timing by d (without s.mu).
func shiftCollectors(rxs []*rxSlice, d time.Duration) {
	for _, r := range rxs {
		r.mu.Lock()
		if r.col != nil {
			r.col.Shift(d)
		}
		r.mu.Unlock()
	}
}
