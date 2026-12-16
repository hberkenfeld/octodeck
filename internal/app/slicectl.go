package app

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
	"github.com/hberkenfeld/octodeck/internal/flex"
)

// Opening and closing slices (SmartSDR TCP API, "slice create" /
// "slice remove"). A slice belongs to a GUI client (SmartSDR, Maestro);
// OctoDeck is a non-GUI client and must be bound to one first.

// bindClient binds OctoDeck to the GUI client with the given handle.
func (s *Service) bindClient(ctx context.Context, c *flex.Client, handle, clientID string) error {
	if clientID == "" {
		return fmt.Errorf("no client_id known for GUI client %s", handle)
	}
	if _, err := cmd(ctx, c, "client bind client_id="+clientID); err != nil {
		return err
	}
	s.mu.Lock()
	s.boundTo = handleKey(handle)
	s.mu.Unlock()
	return nil
}

// guiClientLocked picks the GUI client for a new slice: OctoDeck itself
// when standalone, else the client OctoDeck is bound to, else the one
// owning the most slices, else the first GUI client. GUI clients are those
// with a client_id. s.mu must be held.
func (s *Service) guiClientLocked() (handle, id string, ok bool) {
	own := ""
	if s.radio != nil {
		own = handleKey(s.radio.Handle())
	}
	if s.gui {
		return own, "", true
	}
	if c := s.clients[s.boundTo]; s.boundTo != "" && c["client_id"] != "" {
		return s.boundTo, c["client_id"], true
	}
	count := map[string]int{}
	for _, v := range s.slices {
		if v.InUse {
			count[handleKey(v.ClientHandle)]++
		}
	}
	var hs []string
	for h, c := range s.clients {
		if h != own && c["client_id"] != "" {
			hs = append(hs, h)
		}
	}
	if len(hs) == 0 {
		return "", "", false
	}
	sort.Slice(hs, func(i, j int) bool {
		if count[hs[i]] != count[hs[j]] {
			return count[hs[i]] > count[hs[j]]
		}
		return hs[i] < hs[j]
	})
	return hs[0], s.clients[hs[0]]["client_id"], true
}

// sliceCreateCommand builds "slice create" for a frequency; ant is the RX
// antenna of an existing slice of the client (empty: radio default).
// pan: the panadapter for the slice ("" = the radio picks one; then the
// antenna is used to choose it).
func sliceCreateCommand(freqMHz float64, ant, pan string) string {
	c := fmt.Sprintf("slice create freq=%.6f mode=DIGU", freqMHz)
	if pan != "" {
		c += " pan=" + pan
	} else if ant != "" {
		c += " ant=" + ant
	}
	return c
}

// parsePanafallCreate returns the panadapter ID of a "display panafall
// create" answer ("pan=0x40000001 …" or "0x40000001,0x42000001").
func parsePanafallCreate(text string) string {
	text = strings.TrimSpace(text)
	for _, f := range strings.Fields(text) {
		if v, ok := strings.CutPrefix(f, "pan="); ok {
			return v
		}
		if v, ok := strings.CutPrefix(f, "id="); ok {
			return v
		}
	}
	first, _, _ := strings.Cut(text, ",")
	if strings.HasPrefix(strings.ToLower(first), "0x") && !strings.ContainsAny(first, " =") {
		return first
	}
	return ""
}

// OpenSlice opens a new slice on the usual frequency of band for mode
// ("FT8", "FT4") in DIGU and, if decode is set, starts decoding it. It
// returns the letter of the new slice.
func (s *Service) OpenSlice(band, mode string, decode bool) (string, error) {
	b, ok := findBand(band)
	if !ok {
		return "", fmt.Errorf("unknown band %q", band)
	}
	m := decoder.Mode(strings.ToUpper(mode))
	f := b.freq(m)
	if f == 0 {
		return "", fmt.Errorf("no usual %s frequency on %s", m, b.Band)
	}

	s.mu.Lock()
	c := s.radio
	handle, id, haveGUI := s.guiClientLocked()
	bound := s.boundTo
	gui := s.gui
	ant := ""
	for _, v := range s.slices {
		if v.InUse && handleKey(v.ClientHandle) == handle && v.RxAnt != "" {
			ant = v.RxAnt
			break
		}
	}
	s.mu.Unlock()
	if c == nil {
		return "", errors.New("not connected")
	}
	if !haveGUI {
		return "", errors.New("no GUI client yet – try again in a moment")
	}
	if !gui && bound != handle {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err := s.bindClient(ctx, c, handle, id)
		cancel()
		if err != nil {
			return "", err
		}
	}
	letter, err := s.createSlice(c, f, ant)
	if err != nil {
		return "", err
	}
	if decode {
		if err := s.StartDecode(letter, string(m)); err != nil {
			return letter, err
		}
	}
	return letter, nil
}

// CloseSlice stops decoding and transmitting on the slice and removes it
// from the radio.
func (s *Service) CloseSlice(letter string) error {
	sl, ok := s.sliceByLetter(letter)
	if !ok {
		return fmt.Errorf("slice %s not found", letter)
	}
	s.mu.Lock()
	isTX := s.tx != nil && s.tx.index == sl.Index
	s.mu.Unlock()
	if isTX {
		s.stopSeq()
		s.haltTX()
	}
	if err := s.StopDecode(letter); err != nil {
		return err
	}
	s.mu.Lock()
	c := s.radio
	s.mu.Unlock()
	if c == nil {
		return errors.New("not connected")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := cmd(ctx, c, fmt.Sprintf("slice remove %d", sl.Index)); err != nil {
		return err
	}
	// Remove the slice's panadapter (and waterfall) if no other slice uses it.
	if sl.Pan == "" {
		return nil
	}
	s.mu.Lock()
	used := false
	for _, v := range s.slices {
		if v.InUse && v.Index != sl.Index && v.Pan == sl.Pan {
			used = true
		}
	}
	wf := s.waterfallOfLocked(sl.Pan)
	s.mu.Unlock()
	if !used {
		_, _ = cmd(ctx, c, "display pan remove "+sl.Pan)
		if wf != "" {
			_, _ = cmd(ctx, c, "display panafall remove "+wf)
		}
	}
	return nil
}
