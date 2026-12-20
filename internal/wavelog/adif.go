// Package wavelog logs QSOs to a Wavelog instance via its HTTP API.
//
// API reference: https://docs.wavelog.org/developer/api/
package wavelog

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// QSO is one contact to be logged.
type QSO struct {
	Call            string
	Gridsquare      string
	Mode            string // OctoDeck mode name: "FT8", "FT4"
	FreqHz          int64  // dial + audio offset, in Hz
	TimeOn          time.Time
	TimeOff         time.Time
	RSTSent         string
	RSTRcvd         string
	StationCallsign string // call used on the air
	Operator        string // operator's own call (ADIF OPERATOR), optional
	MyGridsquare    string
	TxPower         string
	Comment         string
	// Contest fields: CONTEST_ID and the exchange sent/received
	// (STX_STRING / SRX_STRING), e.g. the grid in WW Digi.
	ContestID string
	STXString string
	SRXString string
}

// adifMode maps an OctoDeck mode to ADIF MODE / SUBMODE.
// FT4 is a submode of MFSK in the ADIF specification.
func adifMode(mode string) (m, sub string) {
	switch strings.ToUpper(mode) {
	case "FT4":
		return "MFSK", "FT4"
	default:
		return strings.ToUpper(mode), ""
	}
}

type bandEdge struct {
	name   string
	lowHz  int64
	highHz int64
}

// IARU Region 1 band edges (ADIF band names).
var bands = []bandEdge{
	{"2190m", 135_700, 137_800},
	{"630m", 472_000, 479_000},
	{"160m", 1_810_000, 2_000_000},
	{"80m", 3_500_000, 3_800_000},
	{"60m", 5_351_500, 5_366_500},
	{"40m", 7_000_000, 7_200_000},
	{"30m", 10_100_000, 10_150_000},
	{"20m", 14_000_000, 14_350_000},
	{"17m", 18_068_000, 18_168_000},
	{"15m", 21_000_000, 21_450_000},
	{"12m", 24_890_000, 24_990_000},
	{"10m", 28_000_000, 29_700_000},
	{"6m", 50_000_000, 54_000_000},
	{"4m", 70_000_000, 70_500_000},
	{"2m", 144_000_000, 148_000_000},
	{"70cm", 430_000_000, 440_000_000},
}

// BandForHz returns the ADIF band name for a frequency, or "" if unknown.
func BandForHz(hz int64) string {
	for _, b := range bands {
		if hz >= b.lowHz && hz <= b.highHz {
			return b.name
		}
	}
	return ""
}

func field(sb *strings.Builder, name, value string) {
	if value == "" {
		return
	}
	fmt.Fprintf(sb, "<%s:%d>%s ", name, len(value), value)
}

// ADIF renders the QSO as a single ADIF record terminated by <eor>.
func (q QSO) ADIF() string {
	var sb strings.Builder
	mode, sub := adifMode(q.Mode)
	on := q.TimeOn.UTC()
	off := q.TimeOff
	if off.IsZero() {
		off = q.TimeOn
	}
	off = off.UTC()

	field(&sb, "call", strings.ToUpper(q.Call))
	field(&sb, "gridsquare", q.Gridsquare)
	field(&sb, "mode", mode)
	field(&sb, "submode", sub)
	if q.FreqHz > 0 {
		field(&sb, "freq", strconv.FormatFloat(float64(q.FreqHz)/1e6, 'f', 6, 64))
		field(&sb, "band", BandForHz(q.FreqHz))
	}
	field(&sb, "qso_date", on.Format("20060102"))
	field(&sb, "time_on", on.Format("150405"))
	field(&sb, "qso_date_off", off.Format("20060102"))
	field(&sb, "time_off", off.Format("150405"))
	field(&sb, "rst_sent", q.RSTSent)
	field(&sb, "rst_rcvd", q.RSTRcvd)
	field(&sb, "station_callsign", strings.ToUpper(q.StationCallsign))
	// OPERATOR only together with STATION_CALLSIGN: alone it would mean
	// that the operator's call was used on the air (ADIF 2.1.5 and later).
	if q.StationCallsign != "" {
		field(&sb, "operator", strings.ToUpper(strings.TrimSpace(q.Operator)))
	}
	field(&sb, "my_gridsquare", q.MyGridsquare)
	field(&sb, "tx_pwr", q.TxPower)
	field(&sb, "comment", q.Comment)
	field(&sb, "contest_id", q.ContestID)
	field(&sb, "stx_string", q.STXString)
	field(&sb, "srx_string", q.SRXString)
	sb.WriteString("<eor>")
	return sb.String()
}
