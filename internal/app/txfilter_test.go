package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/config"
)

func connectFilterTest(t *testing.T, radio *fakeRadio, dir string) *Service {
	t.Helper()
	s, err := New(filepath.Join(dir, "c.json"), nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg := s.GetConfig()
	cfg.Radio = config.Radio{Host: radio.serve(t)}
	if err := s.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if err := s.Connect(); err != nil {
		t.Fatal(err)
	}
	return s
}

func waitCommand(radio *fakeRadio, want string, wait time.Duration) bool {
	for end := time.Now().Add(wait); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if strings.Contains(strings.Join(radio.commands(), "\n"), want) {
			return true
		}
	}
	return false
}

func TestLeftoverTXFilterIsRestored(t *testing.T) {
	const record = `{"original":"200,2700","narrow":"510,760"}`
	for _, c := range []struct{ name, status, record, want string }{
		{"known original", "lo=510 hi=760", record, "filter_low=200 filter_high=2700"},
		{"no record", "lo=510 hi=760", "", "filter_low=100 filter_high=2900"},
		{"damaged record", "lo=510 hi=760", "{", "filter_low=100 filter_high=2900"},
		{"record holds a narrow filter", "lo=510 hi=760", `{"original":"510,760","narrow":"510,760"}`, "filter_low=100 filter_high=2900"},
		{"user changed it since", "lo=300 hi=2400", record, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			file := filepath.Join(dir, "txfilter.json")
			if c.record != "" {
				if err := os.WriteFile(file, []byte(c.record), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			radio := &fakeRadio{txFilter: c.status}
			s := connectFilterTest(t, radio, dir)
			defer Close(s)
			if c.want != "" {
				if !waitCommand(radio, "transmit set "+c.want, 3*time.Second) {
					t.Errorf("not restored:\n%s", strings.Join(radio.commands(), "\n"))
				}
			} else if waitCommand(radio, "transmit set filter", time.Second) {
				t.Error("changed the user's filter")
			}
			for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
				if _, err := os.Stat(file); os.IsNotExist(err) {
					return
				}
			}
			t.Error("record not removed")
		})
	}
}

// A connection lost while the filter is narrow: the original must survive the
// reconnect, not the narrow filter the radio reports then.
func TestTXFilterSurvivesLostConnection(t *testing.T) {
	dir := t.TempDir()
	radio := &fakeRadio{txFilter: "lo=200 hi=2700"}
	s := connectFilterTest(t, radio, dir)
	defer Close(s)
	for end := time.Now().Add(2 * time.Second); len(s.Slices()) == 0 && time.Now().Before(end); {
		time.Sleep(10 * time.Millisecond)
	}
	if err := s.StartDecode("A", "FT8"); err != nil {
		t.Fatal(err)
	}
	if err := s.EnableTX("A"); err != nil {
		t.Fatal(err)
	}
	if err := s.Transmit("CQ DA2E JO31", 610, "even"); err != nil {
		t.Fatal(err)
	}
	if !waitCommand(radio, "filter_low=510 filter_high=760", time.Second) {
		t.Fatal("not narrowed")
	}
	radio.mu.Lock()
	radio.txFilter = "lo=510 hi=760"
	radio.mu.Unlock()
	radio.drop()
	if !waitCommand(radio, "filter_low=200 filter_high=2700", 20*time.Second) {
		t.Errorf("not restored after reconnecting:\n%s", strings.Join(radio.commands(), "\n"))
	}
	s.DisableTX()
	for _, c := range radio.commands() {
		if strings.Contains(c, "filter_low=100 ") {
			t.Error("lost the user's filter")
		}
	}
}
