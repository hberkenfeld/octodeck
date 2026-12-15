package qso

import (
	"math"
	"sort"
	"strings"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
)

// AnswerRule decides which caller of our CQ is worked first.
type AnswerRule string

const (
	AnswerFirst     AnswerRule = "first"     // the station that called first
	AnswerDistance  AnswerRule = "distance"  // the station farthest away
	AnswerStrongest AnswerRule = "strongest" // the strongest signal
)

// Caller is a station that called us while we were calling CQ or busy.
type Caller struct {
	Call   string    `json:"call"`
	Grid   string    `json:"grid,omitempty"`
	Extra  string    `json:"-"` // what they sent: grid, "" or a report
	SNR    int       `json:"snr"`
	DistKm float64   `json:"distKm"`
	First  time.Time `json:"first"`
	Last   time.Time `json:"last"`
}

// better reports whether a should be worked before b under rule.
func better(rule AnswerRule, a, b Caller) bool {
	switch rule {
	case AnswerDistance:
		if a.DistKm != b.DistKm {
			return a.DistKm > b.DistKm
		}
	case AnswerStrongest:
		if a.SNR != b.SNR {
			return a.SNR > b.SNR
		}
	default: // AnswerFirst
		if !a.First.Equal(b.First) {
			return a.First.Before(b.First)
		}
	}
	return a.SNR > b.SNR
}

func (q *Seq) queueIndex(call string) int {
	for i, c := range q.Queue {
		if c.Call == call {
			return i
		}
	}
	return -1
}

// noteCaller adds or refreshes a caller.
func (q *Seq) noteCaller(p Parsed, d decoder.Decode, now time.Time) {
	if i := q.queueIndex(p.From); i >= 0 {
		c := &q.Queue[i]
		c.Last, c.SNR, c.Extra = now, d.SNR, p.Extra
		if isGrid(p.Extra) && c.Grid == "" {
			c.Grid = p.Extra
			if q.Distance != nil {
				c.DistKm = q.Distance(c.Call, c.Grid)
			}
		}
		return
	}
	c := Caller{Call: p.From, Extra: p.Extra, SNR: d.SNR, First: now, Last: now}
	if isGrid(p.Extra) {
		c.Grid = p.Extra
	}
	if q.Distance != nil {
		c.DistKm = q.Distance(c.Call, c.Grid)
	}
	q.Queue = append(q.Queue, c)
}

// dropCaller removes a station from the queue.
func (q *Seq) dropCaller(call string) {
	if i := q.queueIndex(call); i >= 0 {
		q.Queue = append(q.Queue[:i], q.Queue[i+1:]...)
	}
	if q.promoted == call {
		q.promoted = ""
	}
}

// RemoveCaller takes a station out of the queue (UI).
func (q *Seq) RemoveCaller(call string) { q.dropCaller(strings.ToUpper(call)) }

// PromoteCaller makes a queued station the next one to be worked (UI).
func (q *Seq) PromoteCaller(call string) bool {
	call = strings.ToUpper(call)
	if q.queueIndex(call) < 0 {
		return false
	}
	q.promoted = call
	return true
}

// expire drops callers not heard for QueueExpiry.
func (q *Seq) expire(now time.Time) {
	if q.QueueExpiry <= 0 || now.IsZero() {
		return
	}
	kept := q.Queue[:0]
	for _, c := range q.Queue {
		if now.Sub(c.Last) <= q.QueueExpiry {
			kept = append(kept, c)
		} else if q.promoted == c.Call {
			q.promoted = ""
		}
	}
	q.Queue = kept
}

// sortQueue orders the queue by the answer rule (promoted first) and keeps
// at most QueueMax waiting stations.
func (q *Seq) sortQueue() {
	sort.SliceStable(q.Queue, func(i, j int) bool {
		a, b := q.Queue[i], q.Queue[j]
		if (a.Call == q.promoted) != (b.Call == q.promoted) {
			return a.Call == q.promoted
		}
		return better(q.Rule, a, b)
	})
}

func (q *Seq) trimQueue() {
	q.sortQueue()
	max := q.QueueMax
	if max < 0 {
		max = 0
	}
	if len(q.Queue) > max {
		q.Queue = q.Queue[:max]
	}
}

// popCaller removes and returns the next station to work.
func (q *Seq) popCaller(now time.Time) (Caller, bool) {
	q.expire(now)
	if len(q.Queue) == 0 {
		return Caller{}, false
	}
	q.sortQueue()
	c := q.Queue[0]
	q.Queue = q.Queue[1:]
	if q.promoted == c.Call {
		q.promoted = ""
	}
	return c, true
}

// startWith begins a QSO with a caller from the queue: we send the report.
func (q *Seq) startWith(c Caller, now time.Time) Action {
	q.reset(SentReport)
	q.DXCall, q.DXGrid, q.myRpt, q.timeOn = c.Call, c.Grid, c.SNR, now
	if isReport(c.Extra) {
		q.rcvdRpt = c.Extra
	}
	return Action{Message: q.msg(c.Call, q.MyCall, report(c.SNR))}
}

// next continues after a QSO (or a give-up) in CQ mode: the next caller
// from the queue, otherwise CQ.
func (q *Seq) next(now time.Time) Action {
	if c, ok := q.popCaller(now); ok {
		q.trimQueue()
		return q.startWith(c, now)
	}
	q.reset(CallingCQ)
	return Action{Message: q.cqMessage()}
}

// GridLatLon returns the centre of a 4- or 6-character Maidenhead locator.
func GridLatLon(grid string) (lat, lon float64, ok bool) {
	g := strings.ToUpper(strings.TrimSpace(grid))
	// 8- and 10-character locators (extended squares, e.g. from PSK
	// Reporter): the first six characters are precise enough.
	if len(g) == 8 || len(g) == 10 {
		g = g[:6]
	}
	if len(g) != 4 && len(g) != 6 {
		return 0, 0, false
	}
	if g[0] < 'A' || g[0] > 'R' || g[1] < 'A' || g[1] > 'R' || g[2] < '0' || g[2] > '9' || g[3] < '0' || g[3] > '9' {
		return 0, 0, false
	}
	lon = float64(g[0]-'A')*20 - 180 + float64(g[2]-'0')*2
	lat = float64(g[1]-'A')*10 - 90 + float64(g[3]-'0')
	if len(g) == 6 {
		if g[4] < 'A' || g[4] > 'X' || g[5] < 'A' || g[5] > 'X' {
			return 0, 0, false
		}
		lon += float64(g[4]-'A')*(2.0/24) + 1.0/24
		lat += float64(g[5]-'A')*(1.0/24) + 0.5/24
	} else {
		lon++
		lat += 0.5
	}
	return lat, lon, true
}

// DistanceKm is the great-circle distance between two points.
func DistanceKm(lat1, lon1, lat2, lon2 float64) float64 {
	const r = 6371.0
	rad := math.Pi / 180
	dlat, dlon := (lat2-lat1)*rad, (lon2-lon1)*rad
	a := math.Sin(dlat/2)*math.Sin(dlat/2) + math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Sin(dlon/2)*math.Sin(dlon/2)
	return 2 * r * math.Asin(math.Min(1, math.Sqrt(a)))
}

// TakeSecond starts a QSO with the next queued caller on a second sequence
// (multi-answer) while this CQ sequence works someone else. The second
// sequence ends after its QSO (or giving up); it does not call CQ.
func (q *Seq) TakeSecond(now time.Time) (*Seq, Action, bool) {
	if !q.cq || q.State == CallingCQ || q.State == Idle || q.Other != "" {
		return nil, Action{}, false
	}
	c, ok := q.popCaller(now)
	if !ok {
		return nil, Action{}, false
	}
	q.trimQueue()
	aux := &Seq{MyCall: q.MyCall, MyGrid: q.MyGrid, Mode: q.Mode}
	a := aux.startWith(c, now)
	q.Other = c.Call
	return aux, a, true
}
