package app

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/hberkenfeld/octodeck/internal/config"
	"github.com/hberkenfeld/octodeck/internal/decoder"
	"github.com/hberkenfeld/octodeck/internal/flex"
)

// Standalone operation. When no GUI client (SmartSDR, Maestro, AetherSDR)
// is connected to the radio, OctoDeck registers itself as one ("client
// gui", SmartSDR v3+ allows several GUI clients), opens its slices again
// and decodes them. When a GUI client is connected, OctoDeck follows it as
// before (non-GUI client, "client bind"). If the last GUI client leaves,
// OctoDeck reconnects and goes standalone.

const (
	// Time to collect the client status after "sub client all".
	guiPeekDelay = 700 * time.Millisecond
	// Time for the radio to restore the slices of a known client ID.
	guiRestoreDelay = 1500 * time.Millisecond
	// Wait before going standalone after the last GUI client left (it may
	// only restart).
	guiLeftDelay = 3 * time.Second
	// Saving the decoded slices waits for further changes.
	persistDelay = 2 * time.Second

	standaloneStation = "OctoDeck"
)

// defaultSlices is opened standalone when no slice was saved yet.
var defaultSlices = []config.SavedSlice{{FreqMHz: 14.074, Mode: "FT8"}}

// otherGUIClientsLocked counts connected GUI clients (those with a
// client_id) other than own. s.mu must be held.
func (s *Service) otherGUIClientsLocked(own string) int {
	n := 0
	for h, c := range s.clients {
		if h != own && c["client_id"] != "" {
			n++
		}
	}
	return n
}

// sleepConn waits d; it returns false if the connection ended or is no
// longer the current one.
func (s *Service) sleepConn(c *flex.Client, d time.Duration) bool {
	select {
	case <-c.Done():
		return false
	case <-time.After(d):
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.radio == c
}

// afterConnect decides between following a GUI client and standalone
// operation.
func (s *Service) afterConnect(c *flex.Client, host string) {
	if !s.sleepConn(c, guiPeekDelay) {
		return
	}
	s.mu.Lock()
	n := s.otherGUIClientsLocked(handleKey(c.Handle()))
	s.mu.Unlock()
	if n > 0 {
		return
	}
	if err := s.registerGUI(c, host); err != nil {
		s.logf("OctoDeck standalone: %v", err)
		return
	}
	s.restoreSlices(c)
}

// registerGUI registers OctoDeck as GUI client, with the client ID the
// radio gave it last time.
func (s *Service) registerGUI(c *flex.Client, host string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	s.mu.Lock()
	id := ""
	if s.cfg.Radio.ClientHost == host {
		id = s.cfg.Radio.ClientID
	}
	s.mu.Unlock()

	_, _ = c.Command(ctx, "client program OctoDeck")
	r, err := c.Command(ctx, guiCommand(id))
	if err == nil && !r.OK() && id != "" {
		// The radio does not know the ID (e.g. reset): ask for a new one.
		r, err = c.Command(ctx, guiCommand(""))
	}
	if err != nil {
		return err
	}
	if !r.OK() {
		return fmt.Errorf("client gui: radio error %08X %s", r.Code, r.Text)
	}
	if newID := strings.TrimSpace(r.Text); newID != "" && newID != id {
		s.updateConfig(func(cfg *config.Config) {
			cfg.Radio.ClientID = newID
			cfg.Radio.ClientHost = host
		})
	}
	_, _ = c.Command(ctx, "client station "+standaloneStation)
	_, _ = c.Command(ctx, "client set send_reduced_bw_dax=true")
	_, _ = c.Command(ctx, "sub pan all")

	s.mu.Lock()
	if s.radio != c {
		s.mu.Unlock()
		return errors.New("connection changed")
	}
	s.gui = true
	s.boundTo = ""
	st := s.state
	st.Standalone = true
	s.mu.Unlock()
	s.setState(st)
	s.logf("OctoDeck standalone: no SmartSDR/Maestro running, OctoDeck is the GUI client of the radio")
	return nil
}

func guiCommand(id string) string {
	if id == "" {
		return "client gui"
	}
	return "client gui " + id
}

// restoreSlices decodes OctoDeck's slices: the ones the radio restored for
// the client ID, else the saved ones are opened again.
func (s *Service) restoreSlices(c *flex.Client) {
	if !s.sleepConn(c, guiRestoreDelay) {
		return
	}
	own := handleKey(c.Handle())
	s.mu.Lock()
	var owned []SliceInfo
	for _, v := range s.slices {
		if v.InUse && handleKey(v.ClientHandle) == own {
			owned = append(owned, v)
		}
	}
	saved := s.cfg.Radio.Slices
	s.mu.Unlock()
	sort.Slice(owned, func(i, j int) bool { return owned[i].Index < owned[j].Index })

	if len(owned) > 0 {
		for _, sl := range owned {
			mode := savedMode(saved, sl.FreqMHz)
			if err := s.StartDecode(sl.Letter, mode); err != nil {
				s.logf("slice %s: %v", sl.Letter, err)
			}
		}
		return
	}
	if len(saved) == 0 {
		saved = defaultSlices
	}
	for _, sv := range saved {
		letter, err := s.createSlice(c, sv.FreqMHz, sv.RxAnt)
		if err != nil {
			s.logf("open slice %.6f MHz: %v", sv.FreqMHz, err)
			continue
		}
		mode := sv.Mode
		if mode != "FT4" {
			mode = "FT8"
		}
		if err := s.StartDecode(letter, mode); err != nil {
			s.logf("slice %s: %v", letter, err)
		}
	}
}

// savedMode returns the mode saved for a frequency; else FT4 on a usual FT4
// frequency that is not also an FT8 one, FT8 otherwise.
func savedMode(saved []config.SavedSlice, freqMHz float64) string {
	for _, sv := range saved {
		if math.Abs(sv.FreqMHz-freqMHz) < 0.0005 {
			if sv.Mode == "FT4" {
				return "FT4"
			}
			return "FT8"
		}
	}
	if _, ok := standardBand(freqMHz, decoder.FT8); ok {
		return "FT8" // also 60 m, where both share 5.357 MHz
	}
	if _, ok := standardBand(freqMHz, decoder.FT4); ok {
		return "FT4"
	}
	return "FT8"
}

// createSlice opens a slice in DIGU on a panadapter of its own and waits
// for its status; it returns the slice letter. The RX antenna belongs to the
// panadapter, so slices on their own panadapters can use different
// antennas. If the radio has no panadapter left, the slice goes on an
// existing one.
func (s *Service) createSlice(c *flex.Client, freqMHz float64, ant string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	pan := ""
	if r, err := c.Command(ctx, "display panafall create x=100 y=100"); err == nil && r.OK() {
		pan = parsePanafallCreate(r.Text)
	}
	if pan != "" {
		_, _ = c.Command(ctx, fmt.Sprintf("display pan set %s center=%.6f bandwidth=0.2", pan, freqMHz))
		if ant != "" {
			_, _ = c.Command(ctx, fmt.Sprintf("display pan set %s rxant=%s", pan, ant))
		}
		// The radio opens a slice with a new panadapter by itself (last
		// frequency and mode used). Take that one instead of adding another.
		if sl, ok := s.waitPanSlice(pan, 1500*time.Millisecond); ok {
			if _, err := cmd(ctx, c, fmt.Sprintf("slice tune %d %.6f", sl.Index, freqMHz)); err != nil {
				return "", err
			}
			if _, err := cmd(ctx, c, fmt.Sprintf("slice set %d mode=DIGU", sl.Index)); err != nil {
				return "", err
			}
			return sl.Letter, nil
		}
	}
	r, err := c.Command(ctx, sliceCreateCommand(freqMHz, ant, pan))
	if err == nil && !r.OK() && pan != "" {
		_, _ = c.Command(ctx, "display pan remove "+pan)
	}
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
	for i := 0; i < 30; i++ {
		s.mu.Lock()
		v, ok := s.slices[idx]
		s.mu.Unlock()
		if ok && v.InUse && v.Letter != "" {
			return v.Letter, nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return "", fmt.Errorf("slice %d was created but reports no status", idx)
}

// goStandalone runs after the last GUI client left: OctoDeck's slices are
// gone with it, so OctoDeck reconnects and goes standalone.
func (s *Service) goStandalone(c *flex.Client) {
	if !s.sleepConn(c, guiLeftDelay) {
		return
	}
	s.mu.Lock()
	n := s.otherGUIClientsLocked(handleKey(c.Handle()))
	gui := s.gui
	s.mu.Unlock()
	if n > 0 || gui {
		return
	}
	s.logf("OctoDeck standalone: last SmartSDR/Maestro client closed, reconnecting")
	if err := s.connect(); err != nil {
		s.logf("reconnect: %v", err)
	}
}

// slowPanLocked sets OctoDeck's own panadapters to one frame per second:
// OctoDeck shows no panadapter, the data would only load the network.
// s.mu must be held.
func (s *Service) slowPanLocked(c *flex.Client, own, body string) {
	if !s.gui {
		return
	}
	obj, kv := flex.ParseStatus(body)
	if len(obj) < 3 || obj[0] != "display" || obj[1] != "pan" {
		return
	}
	id := obj[2]
	if s.slowPans[id] || handleKey(kv["client_handle"]) != own {
		return
	}
	s.slowPans[id] = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, _ = c.Command(ctx, "display pan set "+id+" fps=1")
	}()
}

// decodedSliceRetunedLocked reports whether body moves a decoded slice to
// another frequency. Call before the slice status is applied; s.mu held.
func (s *Service) decodedSliceRetunedLocked(body string) bool {
	obj, kv := flex.ParseStatus(body)
	if len(obj) < 2 || obj[0] != "slice" {
		return false
	}
	idx, err := strconv.Atoi(obj[1])
	if err != nil || s.rx[idx] == nil {
		return false
	}
	v, ok := kv["RF_frequency"]
	if !ok || kv["in_use"] == "0" {
		return false
	}
	f, err := strconv.ParseFloat(v, 64)
	return err == nil && math.Abs(f-s.slices[idx].FreqMHz) >= 0.0005
}

// persistSlicesSoon saves the decoded slices after a short pause.
func (s *Service) persistSlicesSoon() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.persistT != nil {
		s.persistT.Stop()
	}
	s.persistT = time.AfterFunc(persistDelay, s.persistSlices)
}

// persistSlices saves the slices being decoded (for standalone start).
func (s *Service) persistSlices() {
	s.mu.Lock()
	if s.radio == nil {
		s.mu.Unlock()
		return
	}
	list := decodedSlicesLocked(s.rx, s.slices)
	s.mu.Unlock()
	s.updateConfig(func(cfg *config.Config) { cfg.Radio.Slices = list })
}

func decodedSlicesLocked(rx map[int]*rxSlice, slices map[int]SliceInfo) []config.SavedSlice {
	var idx []int
	for i := range rx {
		if slices[i].InUse && slices[i].FreqMHz > 0 {
			idx = append(idx, i)
		}
	}
	sort.Ints(idx)
	list := make([]config.SavedSlice, 0, len(idx))
	for _, i := range idx {
		sl := slices[i]
		list = append(list, config.SavedSlice{FreqMHz: sl.FreqMHz, Mode: string(rx[i].mode), RxAnt: sl.RxAnt})
	}
	return list
}

// updateConfig changes and saves the settings from the backend.
func (s *Service) updateConfig(f func(*config.Config)) {
	s.mu.Lock()
	cfg := s.cfg
	f(&cfg)
	s.cfg = cfg
	path := s.configPath
	s.mu.Unlock()
	if path == "" {
		return
	}
	if err := config.Save(path, cfg); err != nil {
		s.logf("save settings: %v", err)
	}
}

// waitPanSlice waits for a slice on the panadapter pan.
func (s *Service) waitPanSlice(pan string, d time.Duration) (SliceInfo, bool) {
	deadline := time.Now().Add(d)
	for {
		s.mu.Lock()
		sl, ok := panSliceLocked(s.slices, pan)
		s.mu.Unlock()
		if ok || time.Now().After(deadline) {
			return sl, ok
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// panSliceLocked returns the in-use slice with a letter on panadapter pan.
func panSliceLocked(slices map[int]SliceInfo, pan string) (SliceInfo, bool) {
	best, found := SliceInfo{}, false
	for _, v := range slices {
		if v.InUse && v.Letter != "" && strings.EqualFold(v.Pan, pan) && (!found || v.Index < best.Index) {
			best, found = v, true
		}
	}
	return best, found
}
