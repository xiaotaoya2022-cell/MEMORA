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

// WhitelistBatchResult describes the outcome of adding multiple whitelist rules at once.
type WhitelistBatchResult struct {
	AddedRules     []string `json:"added_rules"`
	AlreadyRules   []string `json:"already_rules"`
	MatchedRunning int      `json:"matched_running"`
	RestoredCount  int      `json:"restored_count"`
}

func normalizeWhitelistRule(name string) (string, bool) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return "", false
	}
	if dirNorm := normalizeDirRule(trimmed); dirNorm != "" {
		return dirNorm, true
	}
	clean := strings.ToLower(trimmed)
	if !strings.HasSuffix(clean, "*") && !strings.Contains(clean, ".") {
		clean += ".exe"
	}
	return clean, false
}

func matchesAnyRule(pid uint32, procName, exePath string, rules []string) bool {
	for _, r := range rules {
		if normalizeDirRule(r) != "" {
			if exePath != "" && matchesDirRule(exePath, r) {
				return true
			}
			continue
		}
		if matchesProcessRule(procName, r) {
			return true
		}
	}
	return false
}

// AddWhitelist adds a process name to the user whitelist (never trimmed, downgraded, or
// storm-suppressed), immediately restores any matching managed processes, and removes it
// from suppressed_spawners if present.
func (e *Engine) AddWhitelist(name string) bool {
	return e.AddWhitelistDetailed(name).Added
}

// AddWhitelistDetailed adds a process name, wildcard rule (e.g. "quicklook",
// "quicklook.exe", or "powertoys.*"), or directory rule ("dir:C:\Apps\MyApp")
// to the user whitelist, immediately restores matching managed/frozen processes,
// and reports exact match & restore counts.
func (e *Engine) AddWhitelistDetailed(name string) WhitelistAddResult {
	clean, _ := normalizeWhitelistRule(name)
	if clean == "" {
		return WhitelistAddResult{}
	}
	res := e.AddWhitelistBatch([]string{clean})
	return WhitelistAddResult{
		Added:          len(res.AddedRules) > 0,
		CanonicalName:  clean,
		MatchedRunning: res.MatchedRunning,
		RestoredCount:  res.RestoredCount,
	}
}

// AddWhitelistBatch adds multiple process/wildcard/dir rules atomically in one config save
// and immediately restores every matching managed or AFK-frozen process.
func (e *Engine) AddWhitelistBatch(rules []string) WhitelistBatchResult {
	var cleanRules []string
	seenInput := map[string]bool{}
	hasDir := false
	for _, raw := range rules {
		clean, isDir := normalizeWhitelistRule(raw)
		if clean == "" || seenInput[clean] {
			continue
		}
		seenInput[clean] = true
		cleanRules = append(cleanRules, clean)
		if isDir {
			hasDir = true
		}
	}
	if len(cleanRules) == 0 {
		return WhitelistBatchResult{}
	}

	var added, already []string
	for _, clean := range cleanRules {
		exists := false
		for _, w := range e.cfg.Whitelist {
			if strings.EqualFold(strings.TrimSpace(w), clean) {
				exists = true
				break
			}
		}
		if exists {
			already = append(already, clean)
		} else {
			e.cfg.Whitelist = append(e.cfg.Whitelist, clean)
			added = append(added, clean)
		}
	}

	if len(added) > 0 {
		filtered := make([]string, 0, len(e.cfg.SuppressedSpawners))
		for _, s := range e.cfg.SuppressedSpawners {
			if !matchesAnyRule(0, s, "", added) {
				filtered = append(filtered, s)
			}
		}
		e.cfg.SuppressedSpawners = filtered
		_ = config.Save(e.cfg)
	}

	procs, _, _ := proc.ListAll()
	matchedRunning := 0
	for _, p := range procs {
		exePath := ""
		if hasDir && p.PID > 4 {
			exePath = proc.ProcessExePath(p.PID)
		}
		if matchesAnyRule(p.PID, p.Name, exePath, cleanRules) {
			matchedRunning++
		}
	}

	type restoreItem struct {
		pid uint32
		st  softControl
	}
	var toRestore []restoreItem
	e.softMu.Lock()
	for pid, st := range e.softState {
		exePath := ""
		if hasDir && pid > 4 {
			exePath = proc.ProcessExePath(pid)
		}
		if matchesAnyRule(pid, st.Name, exePath, cleanRules) {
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

	var toResume []uint32
	depths := map[uint32]int{}
	e.afkMu.Lock()
	for pid, frozenName := range e.afkFrozenPIDs {
		exePath := ""
		if hasDir && pid > 4 {
			exePath = proc.ProcessExePath(pid)
		}
		if matchesAnyRule(pid, frozenName, exePath, cleanRules) {
			toResume = append(toResume, pid)
			d := e.afkSuspendDepth[pid]
			if d < 1 {
				d = 1
			}
			depths[pid] = d
			e.afkDropTrackingLocked(pid)
		}
	}
	e.afkMu.Unlock()
	for _, pid := range toResume {
		_ = proc.ResumeProcessTimes(pid, depths[pid])
		restores++
	}
	if len(toResume) > 0 {
		e.persistAFKSuspensionState()
	}

	if e.lg != nil && restores > 0 {
		e.lg.RecordSoft(0, restores)
	}
	return WhitelistBatchResult{
		AddedRules:     added,
		AlreadyRules:   already,
		MatchedRunning: matchedRunning,
		RestoredCount:  restores,
	}
}

// RemoveWhitelist removes a process name or dir: rule from the user whitelist.
func (e *Engine) RemoveWhitelist(name string) bool {
	clean := strings.ToLower(strings.TrimSpace(name))
	if dirNorm := normalizeDirRule(name); dirNorm != "" {
		clean = dirNorm
	}
	if clean == "" {
		return false
	}
	removed := false
	next := make([]string, 0, len(e.cfg.Whitelist))
	for _, item := range e.cfg.Whitelist {
		itemLow := strings.ToLower(strings.TrimSpace(item))
		if dirNorm := normalizeDirRule(item); dirNorm != "" {
			itemLow = dirNorm
		}
		if itemLow == clean {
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
