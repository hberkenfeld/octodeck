package app

// Version of OctoDeck. The repository keeps the base version of
// build/config.yml; scripts/set-version.sh sets the release version.
const Version = "0.1.0"

// AppVersion returns the program version (for the UI).
func (s *Service) AppVersion() string { return Version }
