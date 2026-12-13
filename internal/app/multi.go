package app

import (
	"errors"
	"strings"

	"github.com/hberkenfeld/octodeck/internal/decoder"
	"github.com/hberkenfeld/octodeck/internal/decoder/ftx"
)

// Multi-answer (MSHV-style multi-stream): while we work one caller of our
// CQ, the next caller from the queue is worked at the same time on a second
// audio stream just above the first. Both streams share the TX power, so
// each is sent 6 dB weaker. Like MSHV's multi-stream it is not used on the
// standard FT8/FT4 frequencies (it takes more bandwidth).

// multiSpacing is the distance of the second stream above the first: the
// signal bandwidth (FT8 50 Hz, FT4 83 Hz) plus a gap.
func multiSpacing(m decoder.Mode) float64 {
	if m == decoder.FT4 {
		return 100
	}
	return 60
}

// errMultiStandard is shown when multi-answer is on but the TX slice is on a
// standard FT8/FT4 frequency.
var errMultiStandard = errors.New("multi-answer is not used on the standard FT8/FT4 frequencies")

// multiAllowed reports whether multi-answer may run on the TX slice now:
// switched on, and the slice not on a standard FT8/FT4 frequency.
func (s *Service) multiAllowed() error {
	if !s.GetConfig().TX.MultiAnswer {
		return errors.New("multi-answer is off")
	}
	s.mu.Lock()
	var dial float64
	if s.tx != nil {
		dial = s.slices[s.tx.index].FreqMHz
	}
	s.mu.Unlock()
	if dial == 0 {
		return errors.New("TX is off")
	}
	if _, std := standardBand(dial, decoder.FT8); std {
		return errMultiStandard
	}
	if _, std := standardBand(dial, decoder.FT4); std {
		return errMultiStandard
	}
	return nil
}

// multiActive reports whether the TX runs with two streams' power split:
// multi-answer is allowed and a CQ auto-sequence is running.
func (s *Service) multiActive() bool {
	if s.multiAllowed() != nil {
		return false
	}
	s.seqMu.Lock()
	defer s.seqMu.Unlock()
	return s.seq != nil && s.seq.q.CQMode()
}

// setTXMessage2 sets the message of the second stream ("" removes it) from
// the next possible moment on.
func (s *Service) setTXMessage2(message string) error {
	t, c, mode, err := s.txMode()
	if err != nil {
		return err
	}
	message = strings.ToUpper(strings.TrimSpace(message))
	s.mu.Lock()
	same := s.tx == t && t.state.Message2 == message
	base := t.audioHz
	if base == 0 {
		base = t.state.FreqHz
	}
	s.mu.Unlock()
	if same {
		return nil
	}
	if message == "" {
		s.mu.Lock()
		if s.tx == t {
			t.signal2, t.state.Message2 = nil, ""
			t.sigGen2++
		}
		s.mu.Unlock()
		s.applyTXFilter(c, t, base)
		s.emitTX()
		return nil
	}
	tones, err := ftx.Encode(mode, message)
	if err != nil {
		return err
	}
	audio2 := base + multiSpacing(mode)
	if audio2 > 2900 {
		audio2 = base - multiSpacing(mode) // no room above: below the first
	}
	signal := ftx.Synthesize(mode, tones, audio2, txRate)
	s.mu.Lock()
	if s.tx == t {
		t.signal2, t.audio2, t.state.Message2 = signal, audio2, message
		t.sigGen2++
		t.changed = s.clock()
	}
	s.mu.Unlock()
	s.applyTXFilterSpan(c, t, min(base, audio2), max(base, audio2))
	s.emitTX()
	return nil
}

// SetMultiAnswer switches multi-answer on or off and saves it. It returns
// a hint ("" or why it cannot run on the current frequency). Switching off
// lets a running second QSO finish.
func (s *Service) SetMultiAnswer(on bool) (string, error) {
	cfg := s.GetConfig()
	cfg.TX.MultiAnswer = on
	if err := s.SaveConfig(cfg); err != nil {
		return "", err
	}
	s.updateSeqState()
	if on {
		if err := s.multiAllowed(); errors.Is(err, errMultiStandard) {
			return err.Error(), nil
		}
	}
	return "", nil
}
