package app

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hberkenfeld/octodeck/internal/config"
	"github.com/hberkenfeld/octodeck/internal/flex"
	"github.com/hberkenfeld/octodeck/internal/smartlink"
)

// SmartLink: login per account (refresh token in smartlink.json next to the
// profiles, shared by all of them), radio list, and the connection over
// the internet. The profile keeps the account and the radio's serial.

// SmartLinkAvailable reports whether SmartLink can be used. Until FlexRadio
// has given OctoDeck its own client ID it is only offered in test builds
// ("…-dev.<commit>") or with the environment variable OCTODECK_SMARTLINK=1.
func (s *Service) SmartLinkAvailable() bool { return smartLinkAvailable() }

var smartLinkAvailable = func() bool {
	return strings.Contains(Version, "-dev") || os.Getenv("OCTODECK_SMARTLINK") == "1"
}

// errSmartLinkUnavailable: SmartLink chosen in a release build.
var errSmartLinkUnavailable = errors.New("SmartLink is only available in test builds for now – choose \"Local network\" in Settings → Radio")

// smartLinkAuth and smartLinkServer can be replaced in tests.
var (
	smartLinkAuth       = smartlink.NewAuth
	smartLinkServerAddr = ""        // "" = smartlink.flexradio.com:443
	smartLinkServerTLS  *tls.Config // nil = system certificates
)

func (s *Service) slStore() *smartlink.Store {
	dir, err := config.Dir()
	if err != nil {
		dir = filepath.Dir(s.configPath)
	}
	return smartlink.NewStore(filepath.Join(dir, "smartlink.json"))
}

// SmartLinkAccounts lists the SmartLink accounts with a stored login.
func (s *Service) SmartLinkAccounts() ([]string, error) {
	return s.slStore().Accounts()
}

// SmartLinkLogin logs in with the SmartLink account's e-mail and password
// and keeps the refresh token (never the password).
func (s *Service) SmartLinkLogin(email, password string) error {
	if !smartLinkAvailable() {
		return errSmartLinkUnavailable
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	t, err := smartLinkAuth().Login(ctx, email, password)
	if err != nil {
		return err
	}
	if t.RefreshToken == "" {
		return errors.New("SmartLink: no refresh token in the answer")
	}
	return s.slStore().SetToken(email, t.RefreshToken)
}

// SmartLinkLogout removes the stored login of an account.
func (s *Service) SmartLinkLogout(email string) error {
	return s.slStore().Remove(email)
}

// slSession refreshes the account's login and registers at the SmartLink
// server. The new refresh token is kept.
func (s *Service) slSession(ctx context.Context, email string) (*smartlink.Server, error) {
	st := s.slStore()
	rt, err := st.Token(email)
	if err != nil {
		return nil, err
	}
	if rt == "" {
		return nil, fmt.Errorf("SmartLink: not logged in as %s", email)
	}
	t, err := smartLinkAuth().Refresh(ctx, rt)
	if errors.Is(err, smartlink.ErrTokenRevoked) {
		_ = st.Remove(email)
		return nil, err
	}
	if err != nil {
		return nil, err
	}
	if t.RefreshToken != "" && t.RefreshToken != rt {
		_ = st.SetToken(email, t.RefreshToken)
	}
	return smartlink.Dial(ctx, smartLinkServerAddr, t.IDToken, smartLinkServerTLS)
}

// waitRadios waits for the server's radio list.
func waitRadios(ctx context.Context, srv *smartlink.Server) ([]smartlink.Radio, error) {
	for {
		select {
		case ev, ok := <-srv.Events():
			if !ok {
				return nil, errors.New("SmartLink: the server closed the connection")
			}
			if ev.Invalid {
				return nil, errors.New("SmartLink: the server refused the login – please log in again")
			}
			if ev.Disconnected != nil {
				return nil, ev.Disconnected
			}
			if ev.Radios != nil {
				return ev.Radios, nil
			}
		case <-ctx.Done():
			return nil, errors.New("SmartLink: no radio list from the server")
		}
	}
}

// SmartLinkRadios returns the radios of an account.
func (s *Service) SmartLinkRadios(email string) ([]smartlink.Radio, error) {
	if !smartLinkAvailable() {
		return nil, errSmartLinkUnavailable
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	srv, err := s.slSession(ctx, email)
	if err != nil {
		return nil, err
	}
	defer srv.Close()
	return waitRadios(ctx, srv)
}

// SmartLinkResetCertificate forgets the pinned certificate of a radio, so
// the next connection accepts its new one (e.g. after a firmware update).
func (s *Service) SmartLinkResetCertificate(serial string) error {
	_, set, err := s.slStore().Pin(serial)
	if err != nil {
		return err
	}
	return set("")
}

// dialSmartLink connects to the profile's SmartLink radio. It returns the
// client, the server session (kept open while connected) and a label for
// the radio.
func (s *Service) dialSmartLink(ctx context.Context, sl config.SmartLink) (*flex.Client, *smartlink.Server, string, error) {
	if !smartLinkAvailable() {
		return nil, nil, "", errSmartLinkUnavailable
	}
	if sl.Account == "" || sl.Serial == "" {
		return nil, nil, "", errors.New("SmartLink: no account or radio chosen (Settings → Radio)")
	}
	srv, err := s.slSession(ctx, sl.Account)
	if err != nil {
		return nil, nil, "", err
	}
	radios, err := waitRadios(ctx, srv)
	if err != nil {
		srv.Close()
		return nil, nil, "", err
	}
	var r *smartlink.Radio
	for i := range radios {
		if radios[i].Serial == sl.Serial {
			r = &radios[i]
		}
	}
	if r == nil {
		srv.Close()
		return nil, nil, "", fmt.Errorf("SmartLink: radio %s is not online in this account", sl.Serial)
	}
	label := r.Name
	if label == "" {
		label = r.Model
	}
	if !r.Reachable() {
		srv.Close()
		return nil, nil, label, errors.New("SmartLink: the radio has no forwarded ports and no UPnP – OctoDeck cannot connect without them yet (enable UPnP or port forwarding in SmartSDR's SmartLink settings)")
	}
	ready, err := srv.Connect(ctx, r.Serial, 0)
	if err != nil {
		srv.Close()
		return nil, nil, label, err
	}
	pinned, setPin, err := s.slStore().Pin(r.Serial)
	if err != nil {
		srv.Close()
		return nil, nil, label, err
	}
	pin := func(fp string) error {
		if pinned == "" {
			return setPin(fp) // trust on first use
		}
		if !strings.EqualFold(pinned, fp) {
			return flex.ErrCertChanged
		}
		return nil
	}
	c, err := flex.DialWAN(ctx, r.PublicIP, r.TLSPort, r.UDPPort, ready.Handle, pin)
	if err != nil {
		srv.Close()
		if errors.Is(err, flex.ErrCertChanged) {
			return nil, nil, label, fmt.Errorf("%w – if the radio got new firmware, accept its new certificate in Settings → Radio", err)
		}
		return nil, nil, label, err
	}
	return c, srv, label, nil
}

func firstNonEmpty(v ...string) string {
	for _, x := range v {
		if x != "" {
			return x
		}
	}
	return ""
}
