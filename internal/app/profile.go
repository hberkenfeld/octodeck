package app

import "path/filepath"

// SetProfile records the profile OctoDeck was started with (--profile);
// not a binding.
func SetProfile(s *Service, name string) {
	s.mu.Lock()
	s.profile = name
	s.mu.Unlock()
}

// Profile returns the profile name ("" = default profile).
func (s *Service) Profile() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.profile
}

// DataFolder returns the folder of the settings, own log and caches of the
// current profile.
func (s *Service) DataFolder() string {
	return filepath.Dir(s.configPath)
}
