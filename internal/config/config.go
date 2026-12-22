// Package config loads and saves OctoDeck settings as JSON in the user's
// configuration directory (e.g. ~/.config/octodeck on Linux,
// %AppData%\octodeck on Windows, ~/Library/Application Support/octodeck on
// macOS).
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Config holds all user settings.
type Config struct {
	Language string  `json:"language"` // "de" or "en"
	Station  Station `json:"station"`
	Radio    Radio   `json:"radio"`
	Wavelog  Wavelog `json:"wavelog"`
	Clock    Clock   `json:"clock"`
	Display  Display `json:"display"`
	TX       TX      `json:"tx"`
	Hunt     Hunt    `json:"hunt"`
	Contest  Contest `json:"contest"`
	Peers    Peers   `json:"peers"`
	Alarms   Alarms  `json:"alarms"`
	PSK      PSK     `json:"pskReporter"`
	// UDPLog lists receivers for logged QSOs, one "host:port format" per
	// line (format n1mm, adif or wsjtx; default n1mm).
	UDPLog string `json:"udpLog"`
	// ProfileName is the display name of the default profile (named
	// profiles are called by their folder).
	ProfileName string `json:"profileName,omitempty"`

	// BlockList: calls OctoDeck never answers, queues or hunts. An entry
	// is a call ("K1ABC") or a pattern with "*" ("K1*", "*/QRP").
	BlockList []string `json:"blockList"`
}

// Hunt configures the automatic hunting mode (calling needed stations).
type Hunt struct {
	// Reasons that make a station worth calling: "dxcc", "zone", "dxccYear",
	// "zoneYear", "dxccBand", "dxccMode".
	Reasons []string `json:"reasons"`
	// BlockMin is how long a station is not called again after an attempt.
	BlockMin int `json:"blockMin"`
	// Prefer decides between candidates with the same reason: "snr"
	// (strongest signal, default) or "distance" (farthest station).
	Prefer string `json:"prefer,omitempty"`
}

// Peers connects several OctoDeck instances to a station group: QSOs are
// shared at once (worked-before, contest dupes) and only one instance
// transmits per band.
type Peers struct {
	Enabled bool   `json:"enabled"`
	Group   string `json:"group"`             // group name, the same in all instances
	Key     string `json:"key,omitempty"`     // shared secret
	Port    int    `json:"port,omitempty"`    // UDP port, 0 = 52088
	NoMcast bool   `json:"noMcast,omitempty"` // no LAN multicast, partners only
	// Partners: instances reached by address (VPN, other networks), one
	// "host" or "host:port" per line.
	Partners string `json:"partners,omitempty"`
}

// Contest selects the running contest and holds the Cabrillo header.
type Contest struct {
	// ID of the contest ("ww-digi", "arrl-digi", "rsgb-ft4"); "" = off.
	ID string `json:"id,omitempty"`
	// AnswerDupes also answers stations already worked on the band when
	// calling CQ (they count no points). Off: dupes are not answered.
	AnswerDupes bool `json:"answerDupes,omitempty"`

	// Cabrillo header.
	Location    string `json:"location,omitempty"`
	CatOperator string `json:"catOperator,omitempty"`
	CatAssisted string `json:"catAssisted,omitempty"`
	CatBand     string `json:"catBand,omitempty"`
	CatPower    string `json:"catPower,omitempty"`
	CatStation  string `json:"catStation,omitempty"`
	CatTX       string `json:"catTX,omitempty"`
	Operators   string `json:"operators,omitempty"`
	Club        string `json:"club,omitempty"`
	Name        string `json:"name,omitempty"`
	Email       string `json:"email,omitempty"`
	Address     string `json:"address,omitempty"`
	Soapbox     string `json:"soapbox,omitempty"`
}

type TX struct {
	// WatchdogMin stops repeated transmissions after this many minutes.
	// 0 disables the watchdog.
	WatchdogMin int `json:"watchdogMin"`
	// LevelPct is the TX audio level in percent of full scale. The FLEX's
	// output power follows it.
	LevelPct int `json:"levelPct"`
	// NarrowFilter sets the radio's TX filter to a narrow band around the
	// TX frequency while OctoDeck transmits.
	NarrowFilter bool `json:"narrowFilter"`
	// AutoFreeCQ picks a free TX frequency when CQ is started on a slice.
	AutoFreeCQ bool `json:"autoFreeCQ"`
	// AutoFreeAnswer picks a free TX frequency when starting a QSO by
	// answering a CQ or a 73/RR73 (double-click, Needed view, auto-hunt).
	AutoFreeAnswer bool `json:"autoFreeAnswer"`
	// HoldFreq keeps the TX frequency for CQ and answers (like WSJT-X
	// "Hold Tx Freq"): AutoFreeCQ and AutoFreeAnswer are not applied. Fox/Hound
	// still moves to the Fox's frequency after its report.
	HoldFreq bool `json:"holdFreq"`
	// AnswerRule picks which caller of our CQ is worked first and orders
	// the caller queue: "first", "distance" or "strongest".
	AnswerRule string `json:"answerRule"`
	// QueueMax is the number of callers kept waiting while we work someone
	// (0 = no queue).
	QueueMax int `json:"queueMax"`
	// QueueExpiryMin drops a queued caller not heard for this many minutes
	// (0 = never).
	QueueExpiryMin int `json:"queueExpiryMin"`
	// FakeSplit keeps the TX audio between 1500 and 2000 Hz (as WSJT-X
	// "Fake It") and moves the RF with the slice's XIT, so audio harmonics
	// stay outside the passband.
	FakeSplit bool `json:"fakeSplit"`
	// MultiAnswer works a second caller of our CQ at the same time on its
	// own audio stream (MSHV-style multi-stream, 2 streams, -6 dB each).
	// Never on the standard FT8/FT4 frequencies.
	MultiAnswer bool `json:"multiAnswer"`
	// SpecialMessages ends a QSO and starts the next caller from the queue
	// in one transmission (FT8, as MSHV): "K1ABC RR73; W9XYZ <ME> -12".
	SpecialMessages bool `json:"specialMessages"`
	// MaxSWR stops a transmission (not Tune) when the radio measures a
	// higher SWR for about a second. 0 = off.
	MaxSWR float64 `json:"maxSWR"`
	// TuneSec switches Tune off after this many seconds (0 = never).
	TuneSec int `json:"tuneSec"`
}

type Station struct {
	// Callsign is the call used on the air (also a special event or club
	// call); it goes into the messages and into ADIF STATION_CALLSIGN.
	Callsign string `json:"callsign"`
	// Operator is the operator's own call (ADIF OPERATOR), e.g. when
	// operating a special event or club call. Empty: not logged.
	Operator string `json:"operator"`
	Grid     string `json:"grid"`
	// Continent overrides the continent derived from the callsign (e.g. for
	// portable operation abroad): "EU", "NA", ... Empty: automatic.
	Continent string `json:"continent"`
}

type Radio struct {
	Host string `json:"host"` // IP or hostname of the FLEX

	// Mode "smartlink" connects over FlexRadio SmartLink to the radio
	// SmartLink.Serial of the account SmartLink.Account; "" or "lan" uses
	// Host.
	Mode      string    `json:"mode,omitempty"`
	SmartLink SmartLink `json:"smartLink,omitzero"`

	// After an unexpected loss of the connection (DSL reconnect at night,
	// radio reboot) OctoDeck reconnects for ReconnectMin minutes (0 = 5)
	// and resumes decoding, TX, CQ and hunting. NoReconnect switches it off.
	NoReconnect  bool `json:"noReconnect,omitempty"`
	ReconnectMin int  `json:"reconnectMin,omitempty"`

	// Set by OctoDeck, not in the settings dialog (SaveConfig keeps them).
	// ClientID is the GUI client ID the radio gave OctoDeck when it ran
	// without SmartSDR/Maestro ("client gui"); ClientHost is the radio it
	// belongs to. Slices are the slices OctoDeck decoded last; standalone
	// operation opens them again.
	ClientID   string       `json:"clientId,omitempty"`
	ClientHost string       `json:"clientHost,omitempty"`
	Slices     []SavedSlice `json:"slices,omitempty"`
}

// SmartLink is the SmartLink radio of a profile. The login (refresh token)
// is kept outside the settings (smartlink.json, shared by all profiles).
type SmartLink struct {
	Account string `json:"account,omitempty"` // e-mail of the SmartLink account
	Serial  string `json:"serial,omitempty"`  // radio serial number
	Name    string `json:"name,omitempty"`    // radio name (display)
}

// SavedSlice is a slice OctoDeck decoded.
type SavedSlice struct {
	FreqMHz float64 `json:"freqMHz"`
	Mode    string  `json:"mode"` // "FT8" / "FT4"
	RxAnt   string  `json:"rxAnt,omitempty"`
}

type Wavelog struct {
	URL              string `json:"url"`
	APIKey           string `json:"apiKey"`
	StationProfileID string `json:"stationProfileId"`
	// WorkedStationIDs lists the station location IDs (comma-separated)
	// whose QSOs count for worked-before. Empty: StationProfileID.
	WorkedStationIDs string `json:"workedStationIds"`
}

type Clock struct {
	NTPServer string `json:"ntpServer"`
	// AutoDT corrects the timing from the median DT of the decodes (like
	// JTDX/MSHV), so slots and transmissions line up even with a PC clock
	// that is off by up to a few seconds.
	AutoDT bool `json:"autoDT"`
}

type Display struct {
	// DecodeMaxAgeMin removes decodes from the slice lists after this many
	// minutes. 0 keeps them.
	DecodeMaxAgeMin int `json:"decodeMaxAgeMin"`
	// LogDecodes writes every decode to a monthly text file.
	LogDecodes bool `json:"logDecodes"`
	// SaveWAV saves the audio of every decoded slot as a WAV file (decoder
	// tests); WAVMaxMB limits the folder, the oldest files go first.
	SaveWAV  bool `json:"saveWAV"`
	WAVMaxMB int  `json:"wavMaxMB"`
	// CtyAutoUpdate downloads the current country file (cty.dat) from
	// country-files.com once a week.
	CtyAutoUpdate bool `json:"ctyAutoUpdate"`
	// NoAP switches off a-priori decoding (own call and QSO partner as
	// known bits; on by default).
	NoAP bool `json:"noAP,omitempty"`
	// LoTWMaxAgeDays marks stations as LoTW users when their last LoTW
	// upload is at most this many days old (ARRL user activity list,
	// downloaded weekly). 0 switches the marks off.
	LoTWMaxAgeDays int `json:"lotwMaxAgeDays"`
	// UpdateCheck asks GitHub once a day for a newer OctoDeck release.
	UpdateCheck bool `json:"updateCheck"`
	// Theme of the UI: "dark" (default), "light" or "system".
	Theme string `json:"theme"`
	// WorkedYear is the year for the "new this year" marks (DX Marathon).
	// 0 means the current year.
	WorkedYear int `json:"workedYear"`
	// WorkedConfirmedOnly counts only confirmed QSOs (LoTW or QSL) for the
	// DXCC and zone marks.
	WorkedConfirmedOnly bool `json:"workedConfirmedOnly"`
}

// Default returns the settings used on first start.
func Default() Config {
	return Config{
		Language: "de",
		Clock:    Clock{NTPServer: "pool.ntp.org", AutoDT: true},
		Display:  Display{DecodeMaxAgeMin: 5, LogDecodes: true, CtyAutoUpdate: true, LoTWMaxAgeDays: 365, UpdateCheck: true, WAVMaxMB: 2000},
		TX: TX{SpecialMessages: true, MaxSWR: 3, TuneSec: 20, WatchdogMin: 6, LevelPct: 100, NarrowFilter: true, AutoFreeCQ: true, AutoFreeAnswer: true,
			AnswerRule: "first", QueueMax: 3, QueueExpiryMin: 3},
		Hunt:   Hunt{Reasons: []string{"dxcc", "zone", "dxccYear", "dxccBand"}, BlockMin: 5},
		PSK:    PSK{Enabled: true, DXpedSpots: true, Live: true},
		Alarms: Alarms{DXCC: true, Zone: true, DXped: true, ToMe: true, Volume: 60, RepeatMin: 10},
	}
}

// Dir returns OctoDeck's directory in the user configuration directory.
func Dir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "octodeck"), nil
}

// Path returns the location of the settings file.
func Path() (string, error) {
	return ProfilePath("")
}

// ProfilePath returns the settings file of a profile. Every profile has its
// own folder (settings, own log, decode logs, caches) below
// <Dir>/profiles/<name>; "" is the default profile directly in Dir.
func ProfilePath(profile string) (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	if profile != "" {
		if !ValidProfile(profile) {
			return "", fmt.Errorf("invalid profile name %q (letters, digits, - and _, up to 32 characters)", profile)
		}
		dir = filepath.Join(dir, "profiles", profile)
	}
	return filepath.Join(dir, "config.json"), nil
}

// ValidProfile reports whether name is usable as a profile (and folder)
// name: 1–32 letters, digits, "-" or "_", starting with a letter or digit.
func ValidProfile(name string) bool {
	if name == "" || len(name) > 32 {
		return false
	}
	for i, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case (r == '-' || r == '_') && i > 0:
		default:
			return false
		}
	}
	return true
}

// ProfileArg finds the profile in the command line: --profile NAME,
// --profile=NAME (also with a single dash). Other arguments are ignored.
func ProfileArg(args []string) (string, error) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		for _, p := range []string{"--profile", "-profile"} {
			if a == p {
				if i+1 >= len(args) {
					return "", fmt.Errorf("%s needs a name", p)
				}
				return args[i+1], nil
			}
			if strings.HasPrefix(a, p+"=") {
				return strings.TrimPrefix(a, p+"="), nil
			}
		}
	}
	return "", nil
}

// Load reads the settings from path. A missing file yields Default().
func Load(path string) (Config, error) {
	cfg := Default()
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	err = json.Unmarshal(data, &cfg)
	// The first version used 10 min, which was too long in practice; files
	// saved with that default move to the new one.
	if cfg.Hunt.BlockMin == 10 {
		cfg.Hunt.BlockMin = 5
	}
	return cfg, err
}

// Save writes the settings to path. The file holds the Wavelog API key, so
// it is readable by the owner only.
func Save(path string, cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Alarms are the sounds played by the UI for interesting decodes.
type Alarms struct {
	DXCC     bool `json:"dxcc"`     // new DXCC entity
	Zone     bool `json:"zone"`     // new CQ zone
	Year     bool `json:"year"`     // entity or zone new this year
	BandMode bool `json:"bandMode"` // entity new on this band or in this mode
	Call     bool `json:"call"`     // call never worked
	DXped    bool `json:"dxped"`    // active DXpedition
	ToMe     bool `json:"toMe"`     // a station calls me
	Volume   int  `json:"volume"`   // 0-100
	// RepeatMin: the same call (and reason) sounds again only after this
	// many minutes.
	RepeatMin int `json:"repeatMin"`
}

// PSK configures PSK Reporter (pskreporter.info).
type PSK struct {
	// Enabled sends the decoded stations to PSK Reporter (every 5 min).
	Enabled bool `json:"enabled"`
	// Antenna is sent as antennaInformation (optional).
	Antenna string `json:"antenna"`
	// DXpedSpots reads the live PSK Reporter feed (MQTT) for the DXpeditions
	// running today, heard by receivers in our own DXCC entity, into the
	// Needed list.
	DXpedSpots bool `json:"dxpedSpots"`
	// Live shows where our own signal is heard as it happens (PSK Reporter
	// MQTT feed) in the PSK view, besides the queried history.
	Live bool `json:"live"`
}
