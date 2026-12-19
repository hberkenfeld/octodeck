package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

// ErrProfileInUse is returned when another OctoDeck window runs the profile.
var ErrProfileInUse = errors.New("profile is already open in another OctoDeck window")

// lockName is the lock file in a profile's folder.
const lockName = "octodeck.lock"

// LockProfile marks the profile as open by this process. It fails with
// ErrProfileInUse while another process holds it. The returned function
// releases the lock.
func LockProfile(profile string) (func(), error) {
	dir, err := profileDir(profile)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return lockFile(filepath.Join(dir, lockName))
}

// ProfileInUse reports whether another process has the profile open.
func ProfileInUse(profile string) bool {
	release, err := LockProfile(profile)
	if err != nil {
		return errors.Is(err, ErrProfileInUse)
	}
	release()
	return false
}

func profileDir(profile string) (string, error) {
	p, err := ProfilePath(profile)
	if err != nil {
		return "", err
	}
	return filepath.Dir(p), nil
}

// Profiles lists the named profiles (folders below <Dir>/profiles), sorted.
// The default profile "" is not included.
func Profiles() ([]string, error) {
	dir, err := Dir()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(filepath.Join(dir, "profiles"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() && ValidProfile(e.Name()) {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out, nil
}

func profileExists(name string) (bool, error) {
	dir, err := profileDir(name)
	if err != nil {
		return false, err
	}
	_, err = os.Stat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// CreateProfile creates profile name with a copy of the settings cfg. The
// radio's per-client data (GUI client ID, saved slices) is not copied: the
// new profile gets its own. The log and caches start empty.
func CreateProfile(name string, cfg Config) error {
	if !ValidProfile(name) {
		return fmt.Errorf("invalid profile name %q (letters, digits, - and _, up to 32 characters)", name)
	}
	if ok, err := profileExists(name); err != nil {
		return err
	} else if ok {
		return fmt.Errorf("profile %q already exists", name)
	}
	cfg.Radio.ClientID, cfg.Radio.ClientHost, cfg.Radio.Slices = "", "", nil
	cfg.ProfileName = ""
	path, err := ProfilePath(name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return Save(path, cfg)
}

// MaxProfileName is the length limit of the default profile's display name.
const MaxProfileName = 32

// RenameDefaultProfile sets the display name of the default profile, which
// must not be open. Its folder stays (it holds the other profiles).
func RenameDefaultProfile(to string) error {
	to = strings.TrimSpace(to)
	if utf8.RuneCountInString(to) > MaxProfileName {
		return fmt.Errorf("profile name longer than %d characters", MaxProfileName)
	}
	release, err := LockProfile("")
	if err != nil {
		return err
	}
	defer release()
	path, err := ProfilePath("")
	if err != nil {
		return err
	}
	cfg, err := Load(path)
	if err != nil {
		return err
	}
	cfg.ProfileName = to
	return Save(path, cfg)
}

// RenameProfile renames a named profile that is not open.
func RenameProfile(from, to string) error {
	if from == "" || !ValidProfile(from) {
		return fmt.Errorf("profile %q cannot be renamed", from)
	}
	if !ValidProfile(to) {
		return fmt.Errorf("invalid profile name %q (letters, digits, - and _, up to 32 characters)", to)
	}
	if ok, err := profileExists(to); err != nil {
		return err
	} else if ok {
		return fmt.Errorf("profile %q already exists", to)
	}
	release, err := LockProfile(from)
	if err != nil {
		return err
	}
	src, _ := profileDir(from)
	dst, _ := profileDir(to)
	// Windows cannot rename a folder with an open file in it.
	release()
	return os.Rename(src, dst)
}

// DeleteProfile removes a named profile that is not open, with its log.
func DeleteProfile(name string) error {
	if name == "" || !ValidProfile(name) {
		return fmt.Errorf("profile %q cannot be deleted", name)
	}
	release, err := LockProfile(name)
	if err != nil {
		return err
	}
	dir, _ := profileDir(name)
	release()
	return os.RemoveAll(dir)
}
