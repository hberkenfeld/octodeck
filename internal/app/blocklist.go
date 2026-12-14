package app

import (
	"fmt"

	"github.com/hberkenfeld/octodeck/internal/decoder"
	"github.com/hberkenfeld/octodeck/internal/qso"
	"path"
	"sort"
	"strings"
)

// Block list: calls OctoDeck never answers, queues or hunts.

// blockMatch reports whether call matches a block-list entry (exact call or
// a pattern with "*", case-insensitive).
func blockMatch(entry, call string) bool {
	entry = strings.ToUpper(strings.TrimSpace(entry))
	call = strings.ToUpper(strings.Trim(call, "<>"))
	if entry == "" || call == "" {
		return false
	}
	if !strings.ContainsAny(entry, "*?[") {
		return entry == call
	}
	ok, err := path.Match(entry, call)
	return err == nil && ok
}

// isBlocked reports whether call is on the block list.
func (s *Service) isBlocked(call string) bool {
	for _, e := range s.GetConfig().BlockList {
		if blockMatch(e, call) {
			return true
		}
	}
	return false
}

// normBlockList cleans entries: upper case, no blanks, no duplicates, sorted.
func normBlockList(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, e := range in {
		e = strings.ToUpper(strings.TrimSpace(e))
		if e == "" || seen[e] {
			continue
		}
		seen[e] = true
		out = append(out, e)
	}
	sort.Strings(out)
	return out
}

// BlockCall adds a call (or pattern) to the block list. A queued caller
// matching it is dropped.
func (s *Service) BlockCall(call string) error {
	call = strings.ToUpper(strings.TrimSpace(call))
	if call == "" {
		return fmt.Errorf("empty call")
	}
	cfg := s.GetConfig()
	cfg.BlockList = normBlockList(append(append([]string(nil), cfg.BlockList...), call))
	if err := s.SaveConfig(cfg); err != nil {
		return err
	}
	s.seqMu.Lock()
	if s.seq != nil {
		for _, c := range append([]string(nil), queueCalls(s.seq)...) {
			if blockMatch(call, c) {
				s.seq.q.RemoveCaller(c)
			}
		}
	}
	s.seqMu.Unlock()
	s.updateSeqState()
	return nil
}

func queueCalls(sq *seqState) []string {
	var out []string
	for _, c := range sq.q.Queue {
		out = append(out, c.Call)
	}
	return out
}

// UnblockCall removes an entry from the block list.
func (s *Service) UnblockCall(entry string) error {
	entry = strings.ToUpper(strings.TrimSpace(entry))
	cfg := s.GetConfig()
	var out []string
	for _, e := range cfg.BlockList {
		if !strings.EqualFold(e, entry) {
			out = append(out, e)
		}
	}
	cfg.BlockList = normBlockList(out)
	return s.SaveConfig(cfg)
}

// markBlocked flags decodes whose sender is on the block list.
func (s *Service) markBlocked(res []decoder.Decode) {
	list := s.GetConfig().BlockList
	if len(list) == 0 {
		return
	}
	for i := range res {
		for _, p := range qso.ParseAll(res[i].Message) {
			for _, e := range list {
				if blockMatch(e, p.From) {
					res[i].Blocked = true
				}
			}
		}
	}
}
