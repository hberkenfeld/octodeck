// Package qso implements the FT8/FT4 auto-sequence for standard QSOs, as in
// WSJT-X:
//
// Answering a CQ (search & pounce):
//
//	me → DX:  DX ME GRID
//	DX → me:  ME DX -12
//	me → DX:  DX ME R-08
//	DX → me:  ME DX RR73   (or RRR / 73)
//	me → DX:  DX ME 73      → QSO complete
//
// Calling CQ:
//
//	me:       CQ ME GRID
//	DX → me:  ME DX GRID    (or a report)
//	me → DX:  DX ME -08
//	DX → me:  ME DX R-12
//	me → DX:  DX ME RR73    → QSO complete, back to CQ
//
// The sequencer is pure logic: it is fed decodes and "transmitted" events
// and returns the next message to send and QSOs to log.
package qso

import (
	"fmt"
	"strings"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
)

// State of the sequence.
type State string

const (
	Idle       State = "idle"
	CallingCQ  State = "cq"          // sending CQ
	SentGrid   State = "sent_grid"   // S&P: sent "DX ME GRID"
	SentReport State = "sent_report" // CQ: sent "DX ME -xx"
	SentRRpt   State = "sent_r_rpt"  // S&P: sent "DX ME R-xx"
	SentRR73   State = "sent_rr73"   // CQ: sent "DX ME RR73"
	Sent73     State = "sent_73"     // S&P: sent "DX ME 73"
)

// MaxRepeats is how often a message is sent without the expected answer
// before the sequence gives up (CQ is limited by the TX watchdog instead).
const MaxRepeats = 4

// Logged is a completed QSO.
type Logged struct {
	Call    string
	Grid    string
	Mode    decoder.Mode
	TimeOn  time.Time
	TimeOff time.Time
	RSTSent string
	RSTRcvd string
	MyGrid  string // 4-character grid we sent
}

// Action tells the caller what to do after an event.
type Action struct {
	Message string  // new TX message ("" = keep current)
	Stop    bool    // stop transmitting
	Log     *Logged // QSO to log
	FreqHz  float64 // move the TX audio frequency (Hound: to the Fox), 0 = keep
}

// Seq is the auto-sequence for one QSO at a time.
type Seq struct {
	MyCall string
	MyGrid string // 4 characters are used
	Mode   decoder.Mode

	State   State
	DXCall  string
	DXGrid  string
	cq      bool // started by calling CQ (return to CQ after the QSO)
	myRpt   int  // report we send (their SNR at our end)
	rcvdRpt string
	timeOn  time.Time
	sent    int // transmissions in the current state
	logged  bool

	// Caller queue (CQ mode): stations calling us while we call CQ or work
	// someone else, worked one after another.
	Rule        AnswerRule
	QueueMax    int           // waiting stations kept (0 = no queue)
	QueueExpiry time.Duration // drop a caller not heard for this long (0 = never)
	// Distance returns the distance to a station in km (grid may be "").
	Distance func(call, grid string) float64
	Queue    []Caller
	promoted string
	lastNow  time.Time

	// GaveUp is the station the sequence last gave up on (no answer after
	// MaxRepeats), so a late answer can still be picked up.
	GaveUp string

	// Hound works a DXpedition in Fox/Hound mode (WSJT-X FT8 DXpedition
	// Mode): after the Fox's report the R-report goes out on the Fox's
	// frequency, and the QSO is complete with the Fox's RR73 (no 73).
	Hound bool

	// Other is the station worked on the second stream (multi-answer): it is
	// not queued or taken over by this sequence.
	Other string

	// Blocked reports calls on the block list: they are not queued or
	// answered when they call our CQ.
	Blocked func(call string) bool

	// Special sends MSHV-style special messages (FT8 only): when a caller
	// sends the R-report and another station is waiting in the queue, one
	// transmission ends the QSO and starts the next one:
	//
	//	K1ABC RR73; W9XYZ <ME> -12
	Special bool

	// CQTarget directs our CQ: "" (everyone), "DX" or a continent ("EU",
	// "NA", …): "CQ DX DA2E JO31". Fits, if set, tells whether a caller
	// matches it; callers that do not are not queued.
	CQTarget string
	Fits     func(call string) bool
	// rr73To is the station that got RR73 in a special message during the
	// current QSO (it may ask again); rr73Now is set while the current
	// message carries that RR73.
	rr73To  string
	rr73Now bool

	// CQWord replaces the CQ target in contests ("TEST", "WW"):
	// "CQ TEST DA2E JO31".
	CQWord string
	// GridExchange runs the contest exchange with grids instead of
	// reports (NA VHF style, used by the ARRL Digi and WW Digi contests):
	//
	//	me:       CQ TEST ME GRID
	//	DX → me:  ME DX GRID
	//	me → DX:  DX ME R GRID
	//	DX → me:  ME DX RR73   (or RRR)
	//	me → DX:  DX ME 73
	//
	// and when answering: DX ME GRID → ME DX R GRID → DX ME RR73.
	GridExchange bool
}

func (q *Seq) grid4() string {
	g := strings.ToUpper(strings.TrimSpace(q.MyGrid))
	if len(g) > 4 {
		g = g[:4]
	}
	return g
}

func report(snr int) string {
	if snr < -30 {
		snr = -30
	}
	if snr > 49 {
		snr = 49
	}
	return fmt.Sprintf("%+03d", snr)
}

func (q *Seq) msg(parts ...string) string {
	return strings.Join(parts, " ")
}

func (q *Seq) cqMessage() string {
	if q.CQWord != "" {
		return q.msg("CQ", q.CQWord, q.MyCall, q.grid4())
	}
	if q.CQTarget != "" {
		return q.msg("CQ", q.CQTarget, q.MyCall, q.grid4())
	}
	return q.msg("CQ", q.MyCall, q.grid4())
}

// KeepCQ makes a QSO started by answering someone return to calling CQ
// when it ends (used when the user answers a station while calling CQ).
func (q *Seq) KeepCQ() { q.cq = true }

// CQMessage returns the current CQ message (with the CQ target).
func (q *Seq) CQMessage() string { return q.cqMessage() }

// CQTargets are the directions a CQ can be sent to ("" = everyone).
var CQTargets = []string{"", "DX", "EU", "NA", "SA", "AF", "AS", "OC"}

// ValidCQTarget reports whether t is one of CQTargets.
func ValidCQTarget(t string) bool {
	for _, x := range CQTargets {
		if t == x {
			return true
		}
	}
	return false
}

func (q *Seq) reset(state State) {
	q.State, q.DXCall, q.DXGrid, q.rcvdRpt = state, "", "", ""
	q.sent, q.logged = 0, false
	q.timeOn = time.Time{}
	q.rr73To, q.rr73Now = "", false
}

// CQMode reports whether the sequence was started by calling CQ (and
// returns to CQ after each QSO).
func (q *Seq) CQMode() bool { return q.cq }

// Stop ends the sequence.
func (q *Seq) Stop() { q.reset(Idle); q.cq = false; q.Queue = nil; q.promoted = "" }

// StartCQ starts calling CQ and returns the CQ message.
func (q *Seq) StartCQ() string {
	q.reset(CallingCQ)
	q.cq = true
	return q.cqMessage()
}

// Parsed is a decoded standard message "TO FROM EXTRA".
type Parsed struct {
	To, From, Extra string
	CQ              bool
}

func clean(call string) string {
	return strings.Trim(strings.ToUpper(call), "<>")
}

func isGrid(s string) bool {
	if len(s) != 4 || s == "RR73" {
		return false
	}
	return s[0] >= 'A' && s[0] <= 'R' && s[1] >= 'A' && s[1] <= 'R' &&
		s[2] >= '0' && s[2] <= '9' && s[3] >= '0' && s[3] <= '9'
}

// Parse splits a decoded message. CQ messages ("CQ [DX|TEST|…] CALL [GRID]")
// set CQ and From.
func Parse(text string) (Parsed, bool) {
	if all := ParseAll(text); len(all) > 0 {
		return all[len(all)-1], true
	}
	return Parsed{}, false
}

// ParseAll splits a message into its parts. A DXpedition (Fox/Hound or
// MSHV multi-stream) message "K1ABC RR73; W9XYZ <KH1/KH7Z> -08" gives two
// parts from the Fox: "K1ABC KH1/KH7Z RR73" and "W9XYZ KH1/KH7Z -08".
func ParseAll(text string) []Parsed {
	if first, second, ok := strings.Cut(text, ";"); ok {
		p2, ok2 := parseOne(second)
		f := strings.Fields(strings.ToUpper(first))
		if !ok2 || len(f) != 2 || f[1] != "RR73" {
			return nil
		}
		return []Parsed{{To: clean(f[0]), From: p2.From, Extra: "RR73"}, p2}
	}
	if p, ok := parseOne(text); ok {
		return []Parsed{p}
	}
	return nil
}

func parseOne(text string) (Parsed, bool) {
	tok := strings.Fields(strings.ToUpper(text))
	if len(tok) < 2 {
		return Parsed{}, false
	}
	if tok[0] == "CQ" {
		p := Parsed{CQ: true, To: "CQ"}
		last := tok[len(tok)-1]
		if isGrid(last) && len(tok) >= 3 {
			p.From, p.Extra = clean(tok[len(tok)-2]), last
		} else {
			p.From = clean(last)
		}
		return p, true
	}
	p := Parsed{To: clean(tok[0]), From: clean(tok[1])}
	if len(tok) >= 3 {
		p.Extra = tok[2]
	}
	if len(tok) == 4 && tok[2] == "R" && isGrid(tok[3]) {
		p.Extra = "R " + tok[3] // contest exchange "K1ABC W9XYZ R EN37"
	}
	return p, true
}

func isReport(x string) bool {
	if len(x) < 2 || (x[0] != '+' && x[0] != '-') {
		return false
	}
	for _, c := range x[1:] {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func isRReport(x string) bool { return len(x) > 1 && x[0] == 'R' && isReport(x[1:]) }

// isRGrid is the contest exchange acknowledgement "R FN42".
func isRGrid(x string) bool { return len(x) == 6 && x[:2] == "R " && isGrid(x[2:]) }

// Answer starts a QSO from a double-clicked decode. For a CQ or any message
// from a station it calls that station; if the decode is already addressed
// to us it is processed as a reply.
func (q *Seq) Answer(d decoder.Decode, now time.Time) (Action, error) {
	me := strings.ToUpper(q.MyCall)
	p, ok := Parse(d.Message)
	for _, part := range ParseAll(d.Message) {
		if part.To == me {
			p, ok = part, true
		}
	}
	if !ok || p.From == "" || strings.HasPrefix(p.From, "...") {
		return Action{}, fmt.Errorf("cannot answer %q", d.Message)
	}
	if p.To == me {
		// A message to us (e.g. an answer to an earlier CQ): continue the
		// QSO from the matching state.
		cq := q.cq
		q.reset(SentGrid)
		q.cq = cq
		if isGrid(p.Extra) || p.Extra == "" {
			q.State = CallingCQ // they called us with their grid
		}
		q.DXCall = p.From
		if a, handled := q.onReply(p, d, now); handled {
			return a, nil
		}
	}
	q.reset(SentGrid)
	q.cq = false
	q.DXCall = p.From
	if isGrid(p.Extra) {
		q.DXGrid = p.Extra
	}
	q.myRpt = d.SNR
	q.timeOn = now
	return Action{Message: q.msg(q.DXCall, q.MyCall, q.grid4())}, nil
}

// OnDecodes processes the decodes of one slot and returns what to do next.
func (q *Seq) OnDecodes(decodes []decoder.Decode, now time.Time) Action {
	if q.State == Idle {
		return Action{}
	}
	me := strings.ToUpper(q.MyCall)
	q.lastNow = now

	if q.cq {
		// Queue every station calling us (except the current DX); drop
		// queued stations that now call CQ or work someone else.
		for _, d := range decodes {
			for _, p := range ParseAll(d.Message) {
				if p.From == "" || strings.HasPrefix(p.From, "...") {
					continue
				}
				switch {
				case q.Blocked != nil && q.Blocked(p.From):
					// on the block list
				case p.To == me && q.Fits != nil && q.CQTarget != "" && !q.Fits(p.From):
					// does not match our directed CQ (CQ DX, CQ NA, …)
				case p.To == me && !p.CQ && p.From != q.DXCall && p.From != q.Other && (isGrid(p.Extra) || p.Extra == "" || isReport(p.Extra)):
					q.noteCaller(p, d, now)
				case p.To != me && q.queueIndex(p.From) >= 0:
					q.dropCaller(p.From)
				}
			}
		}
		q.expire(now)
	}

	if q.State == CallingCQ {
		// A station that did not get our RR73 sends its R-report again:
		// finish that QSO first.
		for _, d := range decodes {
			for _, p := range ParseAll(d.Message) {
				if p.To == me && isRReport(p.Extra) && p.From != q.Other && (q.Blocked == nil || !q.Blocked(p.From)) {
					q.DXCall = p.From
					a, _ := q.onReply(p, d, now)
					return a
				}
			}
		}
		c, ok := q.popCaller(now)
		q.trimQueue()
		if !ok {
			return Action{}
		}
		q.DXCall = c.Call
		p := Parsed{To: me, From: c.Call, Extra: c.Extra}
		a, _ := q.onReply(p, decoder.Decode{SNR: c.SNR}, now)
		return a
	}
	if q.cq {
		q.trimQueue()
	}

	// The station that got RR73 in our special message did not hear it
	// and sends its R-report again: send the special message again
	// (unless the new DX answered, handled below first).
	var askAgain bool
	if q.rr73To != "" && q.State == SentReport {
		for _, d := range decodes {
			for _, p := range ParseAll(d.Message) {
				if p.To == me && p.From == q.rr73To && isRReport(p.Extra) {
					askAgain = true
				}
			}
		}
	}
	for _, d := range decodes {
		for _, p := range ParseAll(d.Message) {
			// "..." is a Fox call whose hash is not known yet: in a QSO it
			// can only be our DX.
			if p.To == me && (p.From == q.DXCall || p.From == "...") {
				p.From = q.DXCall
				a, _ := q.onReply(p, d, now)
				return a
			}
		}
	}
	if askAgain {
		q.rr73Now = true
		return Action{Message: q.specialMessage(q.rr73To)}
	}
	return Action{}
}

// specialNext ends the QSO with prev (RR73) and starts the next caller from
// the queue in the same transmission, if special messages are on and both
// calls fit into the message.
func (q *Seq) specialNext(prev string, now time.Time) (Action, bool) {
	if !q.cq || !q.Special || q.Mode != decoder.FT8 || !StandardCall(prev) {
		return Action{}, false
	}
	q.expire(now)
	q.sortQueue()
	idx := -1
	for i, c := range q.Queue {
		if StandardCall(c.Call) {
			idx = i
			break
		}
	}
	if idx < 0 {
		return Action{}, false
	}
	c := q.Queue[idx]
	q.Queue = append(q.Queue[:idx], q.Queue[idx+1:]...)
	if q.promoted == c.Call {
		q.promoted = ""
	}
	q.trimQueue()
	q.startWith(c, now)
	q.myRpt = evenReport(q.myRpt)
	q.rr73To, q.rr73Now = prev, true
	return Action{Message: q.specialMessage(prev)}, true
}

// specialMessage is "PREV RR73; DX <ME> -12".
func (q *Seq) specialMessage(prev string) string {
	return fmt.Sprintf("%s RR73; %s <%s> %s", prev, q.DXCall, q.MyCall, report(evenReport(q.myRpt)))
}

// evenReport fits a report into the special message: -30 … +30 in steps
// of 2 (odd values are rounded down).
func evenReport(r int) int {
	if r < -30 {
		r = -30
	}
	if r > 30 {
		r = 30
	}
	return r - ((r%2)+2)%2
}

// StandardCall reports whether call is a standard callsign that fits into a
// 28-bit call field without a hash: 1–3 prefix characters with the area
// digit at the 2nd or 3rd position, then 1–3 letters, no "/".
func StandardCall(call string) bool {
	c := strings.ToUpper(call)
	if len(c) < 3 || len(c) > 6 || strings.ContainsAny(c, "/<>. ") {
		return false
	}
	i := strings.LastIndexAny(c, "0123456789")
	if i < 1 || i > 2 {
		return false
	}
	for _, r := range c[:i] {
		if !(r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return false
		}
	}
	suffix := c[i+1:]
	if len(suffix) < 1 || len(suffix) > 3 {
		return false
	}
	for _, r := range suffix {
		if r < 'A' || r > 'Z' {
			return false
		}
	}
	return true
}

// onReply handles a message from q.DXCall to us.
func (q *Seq) onReply(p Parsed, d decoder.Decode, now time.Time) (Action, bool) {
	x := p.Extra
	dx := q.DXCall
	switch {
	case isGrid(x) || x == "":
		if q.State == CallingCQ || q.State == SentReport {
			// The report we send (and log) is their SNR at our end; it is
			// only taken from messages we answer with a report.
			q.myRpt = d.SNR
			// Caller sent their grid: send the report.
			if isGrid(x) {
				q.DXGrid = x
			}
			if q.timeOn.IsZero() {
				q.timeOn = now
			}
			q.setState(SentReport)
			if q.GridExchange {
				// Contest: acknowledge their grid with ours.
				return Action{Message: q.msg(dx, q.MyCall, "R", q.grid4())}, true
			}
			if q.rr73To != "" && q.rr73Now {
				// The special message for this caller is not sent yet (the
				// same slot is decoded twice: quick pass, then full pass):
				// keep it, or the previous station never gets its RR73.
				q.myRpt = evenReport(q.myRpt)
				return Action{Message: q.specialMessage(q.rr73To)}, true
			}
			return Action{Message: q.msg(dx, q.MyCall, report(q.myRpt))}, true
		}
	case isReport(x):
		// Report from DX: answer with R-report.
		q.rcvdRpt = x
		q.myRpt = d.SNR
		if q.timeOn.IsZero() {
			q.timeOn = now
		}
		if q.State == CallingCQ {
			q.setState(SentReport) // they skipped the grid
			return Action{Message: q.msg(dx, q.MyCall, report(q.myRpt))}, true
		}
		q.setState(SentRRpt)
		a := Action{Message: q.msg(dx, q.MyCall, "R"+report(q.myRpt))}
		if q.Hound && d.FreqHz > 0 {
			a.FreqHz = d.FreqHz // R-report on the frequency the Fox called us on
		}
		return a, true
	case isRReport(x):
		// R-report: QSO is confirmed from their side; send RR73 and log.
		q.rcvdRpt = x[1:]
		logged := q.logOnce(now)
		if a, ok := q.specialNext(dx, now); ok {
			a.Log = logged
			return a, true
		}
		q.setState(SentRR73)
		return Action{Message: q.msg(dx, q.MyCall, "RR73"), Log: logged}, true
	case isRGrid(x):
		// Contest exchange: they acknowledged our grid with theirs.
		q.DXGrid = x[2:]
		if q.timeOn.IsZero() {
			q.timeOn = now
		}
		q.setState(SentRR73)
		return Action{Message: q.msg(dx, q.MyCall, "RR73"), Log: q.logOnce(now)}, true
	case x == "RR73" || x == "RRR":
		if q.Hound {
			// Fox/Hound: the QSO is complete with the Fox's RR73.
			a := Action{Log: q.logOnce(now), Stop: true}
			q.reset(Idle)
			return a, true
		}
		q.setState(Sent73)
		return Action{Message: q.msg(dx, q.MyCall, "73"), Log: q.logOnce(now)}, true
	case x == "73":
		a := Action{Log: q.logOnce(now)}
		if q.cq {
			a.Message = q.next(now).Message
		} else {
			q.reset(Idle)
			a.Stop = true
		}
		return a, true
	}
	return Action{}, false
}

func (q *Seq) setState(s State) {
	if q.State != s {
		q.sent = 0
	}
	q.State = s
}

func (q *Seq) logOnce(now time.Time) *Logged {
	if q.logged {
		return nil
	}
	q.logged = true
	on := q.timeOn
	if on.IsZero() {
		on = now
	}
	return &Logged{
		Call: q.DXCall, Grid: q.DXGrid, Mode: q.Mode,
		TimeOn: on, TimeOff: now,
		RSTSent: report(q.myRpt), RSTRcvd: q.rcvdRpt,
		MyGrid: q.grid4(),
	}
}

// OnTransmitted is called after each completed transmission.
func (q *Seq) OnTransmitted() Action {
	q.sent++
	switch q.State {
	case Sent73:
		// 73 sent once: QSO finished (back to CQ if we were calling CQ).
		if q.cq {
			return q.next(q.lastNow)
		}
		q.reset(Idle)
		return Action{Stop: true}
	case SentRR73:
		// RR73 sent once; if the DX does not ask again, go on with the
		// next caller or CQ.
		if q.cq {
			return q.next(q.lastNow)
		}
		q.reset(Idle)
		return Action{Stop: true}
	case SentGrid, SentReport, SentRRpt:
		if q.State == SentReport && q.rr73Now {
			// The RR73 went out once; repeats carry only the report
			// (unless that station asks again, see OnDecodes).
			q.rr73Now = false
			if q.sent < MaxRepeats {
				return Action{Message: q.msg(q.DXCall, q.MyCall, report(q.myRpt))}
			}
		}
		if q.sent >= MaxRepeats {
			q.GaveUp = q.DXCall
			if q.cq {
				return q.next(q.lastNow)
			}
			q.reset(Idle)
			return Action{Stop: true}
		}
	}
	return Action{}
}

// IsGrid reports whether s is a 4-character Maidenhead locator (not RR73).
func IsGrid(s string) bool { return isGrid(s) }
