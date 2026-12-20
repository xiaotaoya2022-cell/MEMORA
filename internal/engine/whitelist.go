package engine

import (
	"strings"

	"memora/internal/config"
	"memora/internal/proc"
)

// WhitelistAddResult describes the outcome and live process impact of adding a whitelist rule.
type WhitelistAddResult struct {
	Added          bool   `json:"added"`
	CanonicalName  string `json:"canonical_name"`
	MatchedRunning int    `json:"matched_running"`
	RestoredCount  int    `json:"restored_count"`
}

// AddWhitelist adds a process name to the user whitelist (never trimmed, downgraded, or
// storm-suppressed), immediately restores any matching managed processes, and removes it
// from suppressed_spawners if present.
func (e *Engine) AddWhitelist(name string) bool {
	return e.AddWhitelistDetailed(name).Added
}

// AddWhitelistDetailed adds a process name or wildcard rule (e.g. "quicklook",
// "quicklook.exe", or "powertoys.*") to the user whitelist, immediately restores any
// matching managed/frozen processes, and reports exact match & restore counts.
func (e *Engine) AddWhitelistDetailed(name string) WhitelistAddResult {
	clean := strings.ToLower(strings.TrimSpace(name))
	if clean == "" {
		return WhitelistAddResult{}
	}
	if !strings.HasSuffix(clean, "*") && !strings.Contains(clean, ".") {
		clean += ".exe"
	}

	procs, _, _ := proc.ListAll()
	matchedRunning := 0
	for _, p := range procs {
		if matchesProcessRule(p.Name, clean) {
			matchedRunning++
		}
	}

	already := false
	for _, w := range e.cfg.Whitelist {
		if strings.EqualFold(strings.TrimSpace(w), clean) {
			already = true
			break
		}
	}
	if !already {
		e.cfg.Whitelist = append(e.cfg.Whitelist, clean)
		filtered := make([]string, 0, len(e.cfg.SuppressedSpawners))
		for _, s := range e.cfg.SuppressedSpawners {
			if !matchesProcessRule(s, clean) {
				filtered = append(filtered, s)
			}
		}
		e.cfg.SuppressedSpawners = filtered
		_ = config.Save(e.cfg)
	}

	type restoreItem struct {
		pid uint32
		st  softControl
	}
	var toRestore []restoreItem
	e.softMu.Lock()
	for pid, st := range e.softState {
		if matchesProcessRule(st.Name, clean) {
			toRestore = append(toRestore, restoreItem{pid: pid, st: st})
			delete(e.softState, pid)
		}
	}
	e.softMu.Unlock()
	restores := 0
	for _, item := range toRestore {
		restoreProcessControls(item.pid, item.st)
		restores++
	}
	e.afkMu.Lock()
	for pid, frozenName := range e.afkFrozenPIDs {
		if matchesProcessRule(frozenName, clean) {
			_ = proc.ResumeProcess(pid)
			delete(e.afkFrozenPIDs, pid)
			delete(e.afkParentPIDs, pid)
			restores++
		}
	}
	e.afkMu.Unlock()
	if e.lg != nil && restores > 0 {
		e.lg.RecordSoft(0, restores)
	}
	return WhitelistAddResult{
		Added:          !already,
		CanonicalName:  clean,
		MatchedRunning: matchedRunning,
		RestoredCount:  restores,
	}
}

// RemoveWhitelist removes a process name from the user whitelist.
func (e *Engine) RemoveWhitelist(name string) bool {
	clean := strings.ToLower(strings.TrimSpace(name))
	if clean == "" {
		return false
	}
	removed := false
	next := make([]string, 0, len(e.cfg.Whitelist))
	for _, item := range e.cfg.Whitelist {
		if strings.EqualFold(strings.TrimSpace(item), clean) {
			removed = true
			continue
		}
		next = append(next, item)
	}
	if !removed {
		return false
	}
	e.cfg.Whitelist = next
	_ = config.Save(e.cfg)
	return true
}

// Whitelist returns a copy of the configured user whitelist process names.
func (e *Engine) Whitelist() []string {
	out := make([]string, len(e.cfg.Whitelist))
	copy(out, e.cfg.Whitelist)
	return out
}
