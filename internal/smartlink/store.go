package smartlink

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Store keeps the SmartLink refresh tokens (per account e-mail) and the
// pinned certificate fingerprints of the radios (per serial) in one file.
// Passwords are never stored. On Windows the tokens are encrypted for the
// Windows user (DPAPI); elsewhere the file is readable only by the user.
type Store struct {
	path string
	mu   sync.Mutex
}

type storeFile struct {
	Accounts map[string]string `json:"accounts"` // e-mail → protected refresh token (base64)
	Pins     map[string]string `json:"pins"`     // serial → SHA-256 of the radio certificate
}

// NewStore returns the store at path (e.g. <config dir>/smartlink.json).
func NewStore(path string) *Store { return &Store{path: path} }

func (s *Store) load() (storeFile, error) {
	f := storeFile{Accounts: map[string]string{}, Pins: map[string]string{}}
	b, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return f, nil
	}
	if err != nil {
		return f, err
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return f, err
	}
	if f.Accounts == nil {
		f.Accounts = map[string]string{}
	}
	if f.Pins == nil {
		f.Pins = map[string]string{}
	}
	return f, nil
}

func (s *Store) save(f storeFile) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func key(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

// Accounts lists the e-mail addresses with a stored login.
func (s *Store) Accounts() ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.load()
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(f.Accounts))
	for k := range f.Accounts {
		out = append(out, k)
	}
	sort.Strings(out)
	return out, nil
}

// SetToken stores the refresh token of an account.
func (s *Store) SetToken(email, refresh string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.load()
	if err != nil {
		return err
	}
	p, err := protect([]byte(refresh))
	if err != nil {
		return err
	}
	f.Accounts[key(email)] = base64.StdEncoding.EncodeToString(p)
	return s.save(f)
}

// Token returns the refresh token of an account ("" if none).
func (s *Store) Token(email string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.load()
	if err != nil {
		return "", err
	}
	enc, ok := f.Accounts[key(email)]
	if !ok {
		return "", nil
	}
	b, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return "", err
	}
	plain, err := unprotect(b)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// Remove deletes the login of an account (log out).
func (s *Store) Remove(email string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.load()
	if err != nil {
		return err
	}
	delete(f.Accounts, key(email))
	return s.save(f)
}

// Pin returns a CertPin for the radio: the first certificate is pinned,
// a different one later is refused with ErrCertChanged-like error by the
// caller's choice (changed reports it).
func (s *Store) Pin(serial string) (pinned string, set func(fp string) error, err error) {
	s.mu.Lock()
	f, err := s.load()
	s.mu.Unlock()
	if err != nil {
		return "", nil, err
	}
	set = func(fp string) error {
		s.mu.Lock()
		defer s.mu.Unlock()
		f, err := s.load()
		if err != nil {
			return err
		}
		f.Pins[serial] = fp
		return s.save(f)
	}
	return f.Pins[serial], set, nil
}
