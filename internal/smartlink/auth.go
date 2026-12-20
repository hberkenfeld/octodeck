// Package smartlink connects to FlexRadio's SmartLink service: login with
// the user's SmartLink account (Auth0), the list of the user's radios and
// the request to connect to one of them over the internet.
//
// Flow:
//  1. Auth0 resource-owner login (e-mail and password) or refresh token →
//     id_token (for the SmartLink server) and refresh_token (kept).
//  2. TLS to smartlink.flexradio.com:443, line protocol:
//     "application register name=… platform=… token=<id_token>", the server
//     answers with "radio list …", "application info …"; keepalive
//     "ping from client" every 10 s.
//  3. "application connect serial=<s> hole_punch_port=<p>" → "radio
//     connect_ready handle=<h> serial=<s>": the handle is then validated
//     on the radio's own TLS connection (package flex).
package smartlink

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Auth0 settings. The client ID is the one of AetherSDR until FlexRadio
// gives OctoDeck its own.
const (
	Auth0Domain   = "frtest.auth0.com"
	Auth0ClientID = "4Y9fEIIsVYyQo5u6jr7yBWc4lV5ugC2m"
	scope         = "openid email given_name family_name profile picture offline_access"
)

// ErrTokenRevoked means the refresh token (or the login) was refused: the
// user has to log in again.
var ErrTokenRevoked = errors.New("SmartLink login refused or expired – please log in again")

// Tokens are the answer of a login or refresh.
type Tokens struct {
	IDToken      string    // for "application register"
	RefreshToken string    // kept for the next start (may be renewed)
	Expires      time.Time // of the id token
}

// Auth logs in at Auth0.
type Auth struct {
	BaseURL  string // "https://frtest.auth0.com" (tests: a fake server)
	ClientID string
	HTTP     *http.Client
}

// NewAuth returns the Auth0 client for SmartLink.
func NewAuth() *Auth {
	return &Auth{BaseURL: "https://" + Auth0Domain, ClientID: Auth0ClientID, HTTP: &http.Client{Timeout: 20 * time.Second}}
}

// Login with the SmartLink account's e-mail and password. The password is
// only sent to Auth0, never kept.
func (a *Auth) Login(ctx context.Context, email, password string) (Tokens, error) {
	if strings.TrimSpace(email) == "" || password == "" {
		return Tokens{}, errors.New("e-mail and password needed")
	}
	return a.token(ctx, map[string]string{
		"grant_type": "http://auth0.com/oauth/grant-type/password-realm",
		"realm":      "Username-Password-Authentication",
		"username":   strings.TrimSpace(email),
		"password":   password,
		"client_id":  a.ClientID,
		"scope":      scope,
	}, "")
}

// Refresh gets a new id token with the refresh token.
func (a *Auth) Refresh(ctx context.Context, refreshToken string) (Tokens, error) {
	if refreshToken == "" {
		return Tokens{}, ErrTokenRevoked
	}
	return a.token(ctx, map[string]string{
		"grant_type":    "refresh_token",
		"refresh_token": refreshToken,
		"client_id":     a.ClientID,
	}, refreshToken)
}

func (a *Auth) token(ctx context.Context, body map[string]string, oldRefresh string) (Tokens, error) {
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(a.BaseURL, "/")+"/oauth/token", bytes.NewReader(b))
	if err != nil {
		return Tokens{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.HTTP.Do(req)
	if err != nil {
		return Tokens{}, fmt.Errorf("SmartLink login: %w", err)
	}
	defer resp.Body.Close()
	var r struct {
		IDToken      string `json:"id_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int    `json:"expires_in"`
		Error        string `json:"error"`
		Description  string `json:"error_description"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&r)
	switch {
	case resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		if r.Description != "" {
			return Tokens{}, fmt.Errorf("%w (%s)", ErrTokenRevoked, r.Description)
		}
		return Tokens{}, ErrTokenRevoked
	case resp.StatusCode != http.StatusOK:
		return Tokens{}, fmt.Errorf("SmartLink login: HTTP %d %s", resp.StatusCode, r.Description)
	case r.IDToken == "":
		return Tokens{}, errors.New("SmartLink login: no id_token in the answer")
	}
	t := Tokens{IDToken: r.IDToken, RefreshToken: r.RefreshToken}
	if t.RefreshToken == "" {
		t.RefreshToken = oldRefresh // a refresh may keep the old token
	}
	if r.ExpiresIn > 0 {
		t.Expires = time.Now().Add(time.Duration(r.ExpiresIn) * time.Second)
	}
	return t, nil
}
