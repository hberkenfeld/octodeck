package app

import (
	"sort"
	"strconv"
	"strings"

	"github.com/hberkenfeld/octodeck/internal/flex"
)

// EventSliceUpdate carries a SliceInfo whenever a slice changes.
const EventSliceUpdate = "slice:update"

// SliceInfo is the part of a slice's state shown in the UI.
type SliceInfo struct {
	Index   int     `json:"index"`
	Letter  string  `json:"letter"` // "A".."H"
	InUse   bool    `json:"inUse"`
	FreqMHz float64 `json:"freqMHz"`
	Mode    string  `json:"mode"`
	RxAnt   string  `json:"rxAnt"`
	TxAnt   string  `json:"txAnt"`

	RxAntList []string `json:"rxAntList"`
	TxAntList []string `json:"txAntList"`
	AGC       string   `json:"agc"` // off, slow, med, fast
	TX        bool     `json:"tx"`  // the radio's TX slice (Tune, ATU, PTT)
	Pan       string   `json:"pan"` // panadapter stream ID (hex)

	ClientHandle string `json:"clientHandle"` // GUI client that owns the slice
	Dax          int    `json:"dax"`          // DAX channel, 0 = none
	XITOn        bool   `json:"xitOn"`
	XITFreq      int    `json:"xitFreq"` // Hz

	// Set by OctoDeck, not by the radio.
	Decoding   bool   `json:"decoding"`
	DecodeMode string `json:"decodeMode"` // "FT8" / "FT4"
}

// applySliceStatus merges a status body like
// "slice 0 in_use=1 RF_frequency=7.198900 index_letter=A mode=LSB"
// into prev. It returns ok=false if the body is not a slice status.
func applySliceStatus(body string, prev map[int]SliceInfo) (SliceInfo, bool) {
	obj, kv := flex.ParseStatus(body)
	if len(obj) < 2 || obj[0] != "slice" {
		return SliceInfo{}, false
	}
	idx, err := strconv.Atoi(obj[1])
	if err != nil {
		return SliceInfo{}, false
	}
	s := prev[idx]
	s.Index = idx
	if s.Letter == "" {
		s.Letter = string(rune('A' + idx))
	}
	if v, ok := kv["index_letter"]; ok && v != "" {
		s.Letter = v
	}
	if v, ok := kv["in_use"]; ok {
		s.InUse = v == "1"
	}
	if v, ok := kv["RF_frequency"]; ok {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			s.FreqMHz = f
		}
	}
	if v, ok := kv["mode"]; ok {
		s.Mode = v
	}
	if v, ok := kv["rxant"]; ok {
		s.RxAnt = v
	}
	if v, ok := kv["txant"]; ok {
		s.TxAnt = v
	}
	if v, ok := kv["client_handle"]; ok {
		s.ClientHandle = v
	}
	if v, ok := kv["rx_ant_list"]; ok {
		s.RxAntList = splitList(v)
	} else if v, ok := kv["ant_list"]; ok {
		s.RxAntList = splitList(v)
	}
	if v, ok := kv["tx_ant_list"]; ok {
		s.TxAntList = splitList(v)
	}
	if v, ok := kv["tx"]; ok {
		s.TX = v == "1"
	}
	if v, ok := kv["agc_mode"]; ok {
		s.AGC = v
	}
	if v, ok := kv["pan"]; ok {
		s.Pan = v
	}
	if v, ok := kv["xit_on"]; ok {
		s.XITOn = v == "1"
	}
	if v, ok := kv["xit_freq"]; ok {
		if n, err := strconv.Atoi(v); err == nil {
			s.XITFreq = n
		}
	}
	if v, ok := kv["dax"]; ok {
		if n, err := strconv.Atoi(v); err == nil {
			s.Dax = n
		}
	}
	prev[idx] = s
	return s, true
}

// Slices returns the known slices, sorted by index.
func (s *Service) Slices() []SliceInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]SliceInfo, 0, len(s.slices))
	for _, v := range s.slices {
		out = append(out, s.sliceViewLocked(v))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Index < out[j].Index })
	return out
}

// splitList splits a comma-separated status value ("ANT1,ANT2,XVTR").
func splitList(v string) []string {
	var out []string
	for _, x := range strings.Split(v, ",") {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}
