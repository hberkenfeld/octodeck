package app

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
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

// guiClientLocked picks the GUI client for a new slice: the client
// OctoDeck is bound to, else the one owning the most slices, else the
// first GUI client. GUI clients are those with a client_id.
func (s *Service) guiClientLocked() (handle, id string, ok bool) {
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
		if c["client_id"] != "" {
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
func sliceCreateCommand(freqMHz float64, ant string) string {
	c := fmt.Sprintf("slice create freq=%.6f mode=DIGU", freqMHz)
	if ant != "" {
		c += " ant=" + ant
	}
	return c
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
		return "", errors.New("no SmartSDR/Maestro client connected to the radio – a slice needs one")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if bound != handle {
		if err := s.bindClient(ctx, c, handle, id); err != nil {
			return "", err
		}
	}
	r, err := c.Command(ctx, sliceCreateCommand(f, ant))
	if err != nil {
		return "", err
	}
	if !r.OK() {
		if r.Code == 0x50000003 {
			return "", errors.New("all slice receivers of the radio are in use")
		}
		return "", fmt.Errorf("slice create: radio error %08X %s", r.Code, r.Text)
	}
	idx, err := strconv.Atoi(strings.TrimSpace(r.Text))
	if err != nil {
		return "", fmt.Errorf("slice create: bad slice number %q", r.Text)
	}

	// Wait for the slice's status (in_use=1, letter).
	var letter string
	for i := 0; i < 30 && letter == ""; i++ {
		s.mu.Lock()
		if v, ok := s.slices[idx]; ok && v.InUse {
			letter = v.Letter
		}
		s.mu.Unlock()
		if letter == "" {
			time.Sleep(100 * time.Millisecond)
		}
	}
	if letter == "" {
		return "", fmt.Errorf("slice %d was created but reports no status", idx)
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
	_, err := cmd(ctx, c, fmt.Sprintf("slice remove %d", sl.Index))
	return err
}
