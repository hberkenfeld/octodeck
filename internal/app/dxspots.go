package app

// DXpedition spots from the PSK Reporter MQTT feed: who in our own DXCC
// entity hears the DXpeditions running today. The stations go into the
// Needed list like own decodes, marked as spotted, so a DXpedition on a
// band no slice is on shows up too.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
	"github.com/hberkenfeld/octodeck/internal/pskreporter"
)

// EventNeededSpot carries a decoder.Decode built from PSK Reporter spots.
const EventNeededSpot = "needed:spot"

const (
	spotKeep      = 20 * time.Minute // a receiver counts this long
	spotEmitEvery = time.Minute      // per station/band/mode, unless more receivers
	spotKeepalive = 60 * time.Second
	spotRecheck   = 30 * time.Second // config and DXpedition list
)

type spotAgg struct {
	call, band, mode string
	rfHz             int64
	rx               map[string]spotRx
	lastEmit         time.Time
	lastCount        int
}

type spotRx struct {
	snr int
	at  time.Time
}

type dxSpots struct {
	mu       sync.Mutex
	agg      map[string]*spotAgg
	myPrefix string // DXCC entity of our call (cty prefix)
	myADIF   int    // learned from the feed, 0 = not yet known
	learned  chan struct{}
}

// StartDXpedSpots runs the MQTT subscription (not a binding).
func StartDXpedSpots(s *Service) {
	d := &dxSpots{agg: map[string]*spotAgg{}, learned: make(chan struct{}, 1)}
	go d.run(s)
}

func (d *dxSpots) adifPath(s *Service) string {
	return filepath.Join(filepath.Dir(s.configPath), "psk-dxcc.txt")
}

// loadADIF reads the remembered ADIF number of our entity ("DL 230").
func (d *dxSpots) loadADIF(s *Service, prefix string) int {
	b, err := os.ReadFile(d.adifPath(s))
	if err != nil {
		return 0
	}
	f := strings.Fields(string(b))
	if len(f) == 2 && f[0] == prefix {
		n, _ := strconv.Atoi(f[1])
		return n
	}
	return 0
}

func (d *dxSpots) wanted(s *Service) (topics []string, ok bool) {
	cfg := s.GetConfig()
	call := strings.ToUpper(strings.TrimSpace(cfg.Station.Callsign))
	if !cfg.PSK.DXpedSpots || call == "" {
		return nil, false
	}
	db := s.cty.Load()
	if db == nil {
		return nil, false
	}
	e, found := db.Lookup(call)
	if !found {
		return nil, false
	}
	d.mu.Lock()
	if d.myPrefix != e.Prefix {
		d.myPrefix = e.Prefix
		d.myADIF = d.loadADIF(s, e.Prefix)
		d.agg = map[string]*spotAgg{}
	}
	adif := d.myADIF
	d.mu.Unlock()
	seen := map[string]bool{}
	for _, x := range s.DXpeditions() {
		c := strings.ToUpper(strings.TrimSpace(x.Call))
		if c == "" || seen[c] {
			continue
		}
		seen[c] = true
		topics = append(topics, pskreporter.SpotTopic(c, adif))
	}
	sort.Strings(topics)
	return topics, len(topics) > 0
}

func (d *dxSpots) run(s *Service) {
	ctx := s.bg
	backoff := 5 * time.Second
	wait := func(t time.Duration) bool {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(t):
			return true
		}
	}
	for ctx.Err() == nil {
		topics, ok := d.wanted(s)
		if !ok {
			if !wait(spotRecheck) {
				return
			}
			continue
		}
		cfg := s.GetConfig()
		id := "OctoDeck-" + strings.ReplaceAll(strings.ToUpper(cfg.Station.Callsign), "/", "_") + "-" + randSuffix()
		dctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		conn, err := pskreporter.DialMQTT(dctx, pskreporter.MQTTAddr, id, spotKeepalive, false)
		cancel()
		if err != nil {
			s.logf("PSK Reporter live feed: %v", err)
			if !wait(backoff) {
				return
			}
			backoff = min(backoff*2, 2*time.Minute)
			continue
		}
		if err := conn.Subscribe(topics...); err != nil {
			conn.Close()
			continue
		}
		s.logf("PSK Reporter live feed: watching %d DXpeditions", len(topics))
		start := time.Now()
		rctx, stop := context.WithCancel(ctx)
		go d.watch(rctx, s, conn, topics, stop)
		err = conn.Run(rctx, spotKeepalive, func(_ string, b []byte) { d.onSpot(s, b) })
		stop()
		conn.Close()
		if ctx.Err() != nil {
			return
		}
		if time.Since(start) > time.Minute {
			backoff = 5 * time.Second
		}
		if err != nil && err != context.Canceled {
			s.logf("PSK Reporter live feed: %v", err)
			if !wait(backoff) {
				return
			}
			backoff = min(backoff*2, 2*time.Minute)
		}
	}
}

// watch keeps the subscriptions in step with the settings, the DXpedition
// list and the learned ADIF number; it ends the connection when the feed
// is switched off.
func (d *dxSpots) watch(ctx context.Context, s *Service, conn *pskreporter.MQTTConn, cur []string, stop func()) {
	t := time.NewTicker(spotRecheck)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-d.learned:
		}
		want, ok := d.wanted(s)
		if !ok {
			stop()
			return
		}
		old := map[string]bool{}
		for _, x := range cur {
			old[x] = true
		}
		var add, del []string
		for _, x := range want {
			if !old[x] {
				add = append(add, x)
			}
			delete(old, x)
		}
		for x := range old {
			del = append(del, x)
		}
		if conn.Unsubscribe(del...) != nil || conn.Subscribe(add...) != nil {
			stop()
			return
		}
		cur = want
	}
}

func randSuffix() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// onSpot takes one feed message.
func (d *dxSpots) onSpot(s *Service, b []byte) {
	sp, err := pskreporter.ParseSpot(b)
	if err != nil || (sp.Mode != "FT8" && sp.Mode != "FT4") || sp.Sender == "" || sp.Receiver == "" {
		return
	}
	d.mu.Lock()
	adif, prefix := d.myADIF, d.myPrefix
	d.mu.Unlock()
	if adif > 0 {
		if sp.ReceiverADIF != adif {
			return
		}
	} else {
		// Not learned yet: compare the receiver's entity with ours and
		// remember its ADIF number for narrower subscriptions.
		db := s.cty.Load()
		if db == nil {
			return
		}
		e, ok := db.Lookup(sp.Receiver)
		if !ok || e.Prefix != prefix {
			return
		}
		if sp.ReceiverADIF > 0 {
			d.mu.Lock()
			d.myADIF = sp.ReceiverADIF
			d.mu.Unlock()
			_ = os.WriteFile(d.adifPath(s), []byte(fmt.Sprintf("%s %d\n", prefix, sp.ReceiverADIF)), 0o644)
			select {
			case d.learned <- struct{}{}:
			default:
			}
		}
	}
	if out, ok := d.add(sp, s.clock()); ok {
		s.emitSpot(out)
	}
}

// add counts the spot and returns the aggregate when it should be shown.
func (d *dxSpots) add(sp pskreporter.LiveSpot, now time.Time) (spotAgg, bool) {
	call := strings.ReplaceAll(strings.ToUpper(sp.Sender), ".", "/")
	key := call + "|" + sp.Band + "|" + sp.Mode
	d.mu.Lock()
	defer d.mu.Unlock()
	a := d.agg[key]
	if a == nil {
		a = &spotAgg{call: call, band: sp.Band, mode: sp.Mode, rx: map[string]spotRx{}}
		d.agg[key] = a
	}
	a.rfHz = sp.FreqHz
	at := sp.Time()
	if at.IsZero() || at.After(now) || now.Sub(at) > spotKeep {
		at = now
	}
	a.rx[strings.ToUpper(sp.Receiver)] = spotRx{snr: sp.SNR, at: at}
	for k, r := range a.rx {
		if now.Sub(r.at) > spotKeep {
			delete(a.rx, k)
		}
	}
	// Old stations go away.
	for k, x := range d.agg {
		if len(x.rx) == 0 || now.Sub(x.lastEmit) > 2*spotKeep && x != a {
			delete(d.agg, k)
		}
	}
	if len(a.rx) <= a.lastCount && now.Sub(a.lastEmit) < spotEmitEvery {
		return spotAgg{}, false
	}
	a.lastEmit, a.lastCount = now, len(a.rx)
	cp := *a
	cp.rx = map[string]spotRx{}
	for k, v := range a.rx {
		cp.rx[k] = v
	}
	return cp, true
}

// emitSpot marks the station like a decode and sends it to the Needed list
// if it is needed.
func (s *Service) emitSpot(a spotAgg) {
	mode := decoder.Mode(a.mode)
	best, last := -99, time.Time{}
	rx := make([]string, 0, len(a.rx))
	for k, r := range a.rx {
		rx = append(rx, k)
		if r.snr > best {
			best = r.snr
		}
		if r.at.After(last) {
			last = r.at
		}
	}
	sort.Strings(rx)
	audio := 0.0
	if b, ok := findBand(a.band); ok && b.freq(mode) > 0 {
		if off := math.Round(float64(a.rfHz) - b.freq(mode)*1e6); off > 0 && off < 4000 {
			audio = off
		}
	}
	res := []decoder.Decode{{
		Mode: mode, Slot: last, SNR: best, FreqHz: audio, Message: "CQ " + a.call,
		Spotters: rx, RFHz: a.rfHz,
	}}
	s.markDXCC(res)
	s.markBlocked(res)
	s.markLoTW(res)
	s.markWorked(res, float64(a.rfHz-1500)/1e6)
	d := res[0]
	if d.Band == "" {
		d.Band = a.band
	}
	if d.Worked || d.Blocked || (!d.DXped && len(d.New) == 0) {
		return
	}
	s.mu.Lock()
	emit := s.emit
	s.mu.Unlock()
	emit(EventNeededSpot, d)
}
