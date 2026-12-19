package app

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hberkenfeld/octodeck/internal/config"
)

// errProfileBusy: this window could not lock its profile.
var errProfileBusy = errors.New("this profile is already open in another OctoDeck window")

// SetProfile records the profile OctoDeck was started with (--profile) and
// whether another window has it open (then this one only offers the
// profile switch); not a binding.
func SetProfile(s *Service, name string, busy bool) {
	s.mu.Lock()
	s.profile, s.profileBusy = name, busy
	s.mu.Unlock()
}

// SetTitleFunc sets the function that changes the window title; not a
// binding.
func SetTitleFunc(s *Service, f func(string)) {
	s.mu.Lock()
	s.setTitle = f
	s.mu.Unlock()
}

// WindowTitle is the window title for the profile.
func WindowTitle(label string) string {
	if label == "" {
		return "OctoDeck"
	}
	return "OctoDeck – " + label
}

// ProfileLabel returns the display name of this window's profile: the
// folder name, or for the default profile its display name ("" if unset).
func (s *Service) ProfileLabel() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.profile != "" {
		return s.profile
	}
	return s.cfg.ProfileName
}

// SetQuit sets the function that ends the program; not a binding.
func SetQuit(s *Service, quit func()) {
	s.mu.Lock()
	s.quit = quit
	s.mu.Unlock()
}

// Profile returns the profile name ("" = default profile).
func (s *Service) Profile() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.profile
}

// ProfileBusy reports whether this window's profile is open in another
// window. Connecting and saving are then refused.
func (s *Service) ProfileBusy() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.profileBusy
}

// DataFolder returns the folder of the settings, own log and caches of the
// current profile.
func (s *Service) DataFolder() string {
	return filepath.Dir(s.configPath)
}

// ProfileInfo describes a profile for the profile menu.
type ProfileInfo struct {
	Name     string `json:"name"`  // "" = default profile
	Label    string `json:"label"` // display name (default profile: its name or "")
	Callsign string `json:"callsign"`
	Radio    string `json:"radio"`
	Current  bool   `json:"current"` // this window
	Open     bool   `json:"open"`    // open in another window
}

// Profiles lists the default profile and all named profiles.
func (s *Service) Profiles() ([]ProfileInfo, error) {
	names, err := config.Profiles()
	if err != nil {
		return nil, err
	}
	cur := s.Profile()
	busy := s.ProfileBusy()
	out := make([]ProfileInfo, 0, len(names)+1)
	for _, n := range append([]string{""}, names...) {
		p := ProfileInfo{Name: n, Current: n == cur}
		if path, err := config.ProfilePath(n); err == nil {
			if c, err := config.Load(path); err == nil {
				p.Callsign, p.Radio = c.Station.Callsign, c.Radio.Host
				if n == "" {
					p.Label = c.ProfileName
				}
			}
		}
		if n != "" {
			p.Label = n
		} else if p.Current {
			p.Label = s.ProfileLabel()
		}
		if !p.Current || busy {
			p.Open = config.ProfileInUse(n)
		}
		out = append(out, p)
	}
	return out, nil
}

// CreateProfile creates a profile with a copy of the current settings
// (without the log).
func (s *Service) CreateProfile(name string) error {
	return config.CreateProfile(name, s.GetConfig())
}

// RenameProfile renames a profile that is not open. The default profile
// ("") keeps its folder and gets a display name; it can also be renamed in
// its own window.
func (s *Service) RenameProfile(from, to string) error {
	if from == "" && s.Profile() == "" {
		if s.ProfileBusy() {
			return errProfileBusy
		}
		to = strings.TrimSpace(to)
		if utf8.RuneCountInString(to) > config.MaxProfileName {
			return fmt.Errorf("profile name longer than %d characters", config.MaxProfileName)
		}
		s.updateConfig(func(c *config.Config) { c.ProfileName = to })
		s.mu.Lock()
		set := s.setTitle
		s.mu.Unlock()
		if set != nil {
			set(WindowTitle(to))
		}
		return nil
	}
	if from == "" {
		return config.RenameDefaultProfile(to)
	}
	if from == s.Profile() {
		return errors.New("the profile of this window cannot be renamed")
	}
	return config.RenameProfile(from, to)
}

// DeleteProfile deletes a profile that is not open, with its log.
func (s *Service) DeleteProfile(name string) error {
	if name == s.Profile() {
		return errors.New("the profile of this window cannot be deleted")
	}
	return config.DeleteProfile(name)
}

// OpenProfile starts OctoDeck with the profile in a new window. With
// switchTo this window closes afterwards (profile change).
func (s *Service) OpenProfile(name string, switchTo bool) error {
	if name == s.Profile() {
		return errors.New("this profile is already open in this window")
	}
	if name != "" && !config.ValidProfile(name) {
		return fmt.Errorf("invalid profile name %q", name)
	}
	if config.ProfileInUse(name) {
		return config.ErrProfileInUse
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	var args []string
	if name != "" {
		args = []string{"--profile", name}
	}
	cmd := exec.Command(exe, args...)
	cmd.Dir = filepath.Dir(exe)
	if err := cmd.Start(); err != nil {
		s.logf("open profile %q: %v", name, err)
		return err
	}
	s.logf("profile %q started (%s, pid %d)", name, exe, cmd.Process.Pid)
	go func() { _ = cmd.Wait() }()
	if switchTo {
		s.mu.Lock()
		quit := s.quit
		s.mu.Unlock()
		if quit != nil {
			// Quit after this call has returned to the UI: quitting inside a
			// bound call stops the transport that still has to answer it.
			go func() {
				time.Sleep(500 * time.Millisecond)
				quit()
			}()
		}
	}
	return nil
}
