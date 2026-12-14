package app

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
	"github.com/hberkenfeld/octodeck/internal/lotw"
	"github.com/hberkenfeld/octodeck/internal/qso"
)

// The ARRL publishes the LoTW user activity list continuously; a weekly
// download is plenty for marking active users.
const lotwMaxAge = 7 * 24 * time.Hour

func (s *Service) lotwPath() string {
	return filepath.Join(filepath.Dir(s.configPath), "lotw-user-activity.csv")
}

// StartLoTWUpdate loads the cached LoTW user list and downloads a new one
// when it is older than a week (not a binding).
func StartLoTWUpdate(s *Service) {
	if s.GetConfig().Display.LoTWMaxAgeDays <= 0 {
		return
	}
	go func() {
		if u, err := lotw.Load(s.lotwPath()); err == nil {
			s.lotwUsers.Store(&u)
		}
		if !lotw.Stale(s.lotwPath(), lotwMaxAge, time.Now()) {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		u, err := lotw.Download(ctx, nil, lotw.URL, s.lotwPath())
		if err != nil {
			s.logf("LoTW users: %v", err)
			return
		}
		s.lotwUsers.Store(&u)
		s.logf("LoTW users: %d calls loaded", len(u))
	}()
}

// markLoTW flags decodes whose sender is an active LoTW user.
func (s *Service) markLoTW(res []decoder.Decode) {
	days := s.GetConfig().Display.LoTWMaxAgeDays
	u := s.lotwUsers.Load()
	if days <= 0 || u == nil {
		return
	}
	maxAge := time.Duration(days) * 24 * time.Hour
	now := s.clock()
	for i := range res {
		if p, ok := qso.Parse(res[i].Message); ok && p.From != "" {
			res[i].LoTW = u.Active(p.From, maxAge, now)
		}
	}
}

// LoTWUsers reports how many calls the loaded LoTW list has (UI hint).
func (s *Service) LoTWUsers() string {
	u := s.lotwUsers.Load()
	if u == nil {
		return ""
	}
	return fmt.Sprintf("%d", len(*u))
}
