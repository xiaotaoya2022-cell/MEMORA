package engine

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"memora/internal/config"
	"memora/internal/journal"
	"memora/internal/proc"
	"memora/internal/winmem"
)

// SpawnerStat identifies a parent process frequently creating child processes.
type SpawnerStat struct {
	PID        uint32 `json:"pid"`
	Name       string `json:"name"`
	ChildCount int    `json:"child_count"`
	Throttled  bool   `json:"throttled"`
}

func (e *Engine) trackSpawns(s Sample, family map[uint32]bool, act bool) (float64, []SpawnerStat) {
	now := s.At
	var kernelRate float64
	if tags, err := winmem.ReadPoolTags(); err == nil {
		for _, pt := range tags {
			if pt.Tag == "Proc" {
				if !e.lastProcAllocsAt.IsZero() && pt.NonPagedAllocs >= e.lastProcAllocs {
					dt := now.Sub(e.lastProcAllocsAt).Minutes()
					if dt > 0 {
						kernelRate = float64(pt.NonPagedAllocs-e.lastProcAllocs) / dt
					}
				}
				e.lastProcAllocs = pt.NonPagedAllocs
				e.lastProcAllocsAt = now
				break
			}
		}
	}

	byPID := make(map[uint32]proc.Info, len(s.Procs))
	for _, p := range s.Procs {
		byPID[p.PID] = p
	}
	if !e.lastSpawnPoll.IsZero() {
		deltaByParent := map[uint32]int{}
		for _, p := range s.Procs {
			if _, seen := e.seenPIDs[p.PID]; !seen && p.ParentPID != 0 && p.ParentPID != 4 {
				deltaByParent[p.ParentPID]++
			}
		}
		for ppid, cnt := range deltaByParent {
			name := ""
			if parent, ok := byPID[ppid]; ok {
				name = parent.Name
			} else if prev, ok := e.seenParents[ppid]; ok {
				name = prev.Name
			}
			e.spawnEvents = append(e.spawnEvents, spawnEvent{
				At:    now,
				PPID:  ppid,
				Name:  name,
				Count: cnt,
			})
		}
	}
	e.lastSpawnPoll = now
	e.seenPIDs = make(map[uint32]bool, len(s.Procs))
	for _, p := range s.Procs {
		e.seenPIDs[p.PID] = true
	}

	top := e.aggregateSpawnersLocked(byPID, now)

	// Merge real-time ETW process-start counts when active so ultra-short-lived (<50ms)
	// spawns are accurately reflected in top spawners with zero polling overhead.
	if e.etw != nil && e.etw.Active() {
		if etwRate := e.etw.RatePerMin(time.Minute); etwRate > kernelRate {
			kernelRate = etwRate
		}
		leakKB := 0.0
		if e.lastLeakSuspected {
			leakKB = 150.0
		}
		etwStats := e.etw.RecentSpawners(5*time.Minute, leakKB, s.Procs)
		if len(etwStats) > 0 {
			byParent := make(map[uint32]int, len(top))
			for i, st := range top {
				byParent[st.PID] = i
			}
			for _, bs := range etwStats {
				if bs.ParentPID <= 4 {
					continue
				}
				if _, alive := byPID[bs.ParentPID]; !alive {
					continue
				}
				if idx, ok := byParent[bs.ParentPID]; ok {
					if bs.CapturedCount > top[idx].ChildCount {
						top[idx].ChildCount = bs.CapturedCount
					}
				} else {
					st := SpawnerStat{
						PID:        bs.ParentPID,
						Name:       bs.ParentName,
						ChildCount: bs.CapturedCount,
					}
					e.softMu.Lock()
					cur, ok := e.softState[bs.ParentPID]
					e.softMu.Unlock()
					if ok && cur.StormThrottled {
						st.Throttled = true
					}
					byParent[bs.ParentPID] = len(top)
					top = append(top, st)
				}
			}
			sort.Slice(top, func(i, j int) bool { return top[i].ChildCount > top[j].ChildCount })
		}
	}

	if len(top) > 5 {
		top = top[:5]
	}
	if kernelRate == 0 && len(e.spawnEvents) > 0 {
		totalVisible := 0
		for _, ev := range e.spawnEvents {
			totalVisible += ev.Count
		}
		if totalVisible > 0 {
			kernelRate = float64(totalVisible) / 5.0
		}
	}

	if act && e.cfg.Actions.SuppressSpawnStorm && len(family) > 0 {
		familyNames := make(map[string]bool)
		for _, p := range s.Procs {
			if family[p.PID] && p.Name != "" {
				familyNames[strings.ToLower(p.Name)] = true
			}
		}
		recordedCycles := 0
		for i := range top {
			sp := &top[i]
			if sp.Throttled {
				continue
			}
			if !((kernelRate >= 40 && sp.ChildCount >= 6) || sp.ChildCount >= 12) {
				continue
			}
			p, ok := byPID[sp.PID]
			if !ok || familyNames[strings.ToLower(p.Name)] {
				continue
			}
			reason := fmt.Sprintf("检测到子进程派生异常 (%.0f 个/分)，5分钟内 %s(%d) 派生 %d 次，已施加 EcoQoS + BelowNormal 压制",
				kernelRate, p.Name, p.PID, sp.ChildCount)
			if applied, fresh := e.applyStormThrottle(p, family, reason, now); applied {
				sp.Throttled = true
				if fresh {
					recordedCycles++
				}
				if e.cfg.Actions.AutoLearnStormList && sp.ChildCount >= 15 && !e.hasProtectedAncestor(p.PID, byPID) {
					e.learnSuppressedSpawner(p.Name)
				}
			}
		}
		for _, p := range s.Procs {
			if familyNames[strings.ToLower(p.Name)] || !e.isUserSuppressedSpawner(p.Name) {
				continue
			}
			reason := fmt.Sprintf("自动压制名单命中后台派生宿主 %s(%d)", p.Name, p.PID)
			if applied, fresh := e.applyStormThrottle(p, family, reason, now); applied && fresh {
				recordedCycles++
			}
		}
		if e.lg != nil && recordedCycles > 0 {
			e.lg.RecordStormSuppression(recordedCycles)
		}
	}

	return kernelRate, top
}

// SuppressActiveSpawnersNow immediately enables spawn-storm suppression, releases any
// user-facing browsers/IDEs that are now storm-protected, and throttles active
// multi-child spawners (ChildCount >= 2), known storm hosts, or handle-leaking daemons.
func (e *Engine) SuppressActiveSpawnersNow() (int, int) {
	now := time.Now()
	procs, _, err := proc.ListAll()
	if err != nil {
		return 0, 0
	}
	family := proc.FamilyPIDs(procs, proc.ForegroundPID())
	aliveMap := make(map[uint32]proc.Info, len(procs))
	for _, p := range procs {
		aliveMap[p.PID] = p
	}

	restores := 0
	e.softMu.Lock()
	for pid, st := range e.softState {
		if !st.StormThrottled {
			continue
		}
		p, ok := aliveMap[pid]
		if !ok || family[pid] || proc.IsShellOrSystemHost(p.Name) || e.isProtectedProc(p.PID, p.Name) || e.isStormProtected(p.Name) {
			restoreProcessControls(pid, st)
			delete(e.softState, pid)
			restores++
		}
	}
	e.softMu.Unlock()
	if e.lg != nil && restores > 0 {
		e.lg.RecordSoft(0, restores)
	}

	spawners := e.aggregateSpawnersLocked(aliveMap, now)

	throttledCount := 0
	recordedCycles := 0
	handled := map[uint32]bool{}
	for _, sp := range spawners {
		if sp.ChildCount < 2 {
			continue
		}
		p, ok := aliveMap[sp.PID]
		if !ok {
			continue
		}
		reason := fmt.Sprintf("手动压制高频派生源：5分钟内 %s(%d) 派生 %d 次子进程", p.Name, p.PID, sp.ChildCount)
		if applied, fresh := e.applyStormThrottle(p, family, reason, now); applied {
			throttledCount++
			if fresh {
				recordedCycles++
			}
			if e.cfg.Actions.AutoLearnStormList {
				e.learnSuppressedSpawner(p.Name)
			}
		}
		handled[p.PID] = true
	}
	for _, p := range procs {
		if handled[p.PID] {
			continue
		}
		var reason string
		switch {
		case e.isUserSuppressedSpawner(p.Name) || isKnownStormHost(p.Name):
			reason = fmt.Sprintf("手动压制已知/名单内高频后台派生组件 %s(%d)", p.Name, p.PID)
		case p.Handles >= 10000:
			reason = fmt.Sprintf("手动压制高句柄泄漏后台宿主 %s(%d)（%d 句柄）", p.Name, p.PID, p.Handles)
			if e.cfg.Actions.AutoLearnStormList {
				e.learnSuppressedSpawner(p.Name)
			}
		default:
			continue
		}
		if applied, fresh := e.applyStormThrottle(p, family, reason, now); applied {
			throttledCount++
			if fresh {
				recordedCycles++
			}
		}
	}
	if e.lg != nil && recordedCycles > 0 {
		e.lg.RecordStormSuppression(recordedCycles)
	}

	totalThrottled := 0
	e.softMu.Lock()
	for pid, st := range e.softState {
		if st.StormThrottled {
			if _, ok := aliveMap[pid]; ok {
				totalThrottled++
			}
		}
	}
	e.softMu.Unlock()
	return throttledCount, totalThrottled
}

func (e *Engine) aggregateSpawnersLocked(aliveMap map[uint32]proc.Info, now time.Time) []SpawnerStat {
	cutoff := now.Add(-5 * time.Minute)
	kept := e.spawnEvents[:0]
	agg := map[uint32]*SpawnerStat{}
	for _, ev := range e.spawnEvents {
		if !ev.At.After(cutoff) {
			continue
		}
		kept = append(kept, ev)
		st, ok := agg[ev.PPID]
		if !ok {
			st = &SpawnerStat{PID: ev.PPID, Name: ev.Name}
			agg[ev.PPID] = st
		}
		st.ChildCount += ev.Count
		if st.Name == "" {
			st.Name = ev.Name
		}
	}
	e.spawnEvents = kept

	out := make([]SpawnerStat, 0, len(agg))
	e.softMu.Lock()
	for _, st := range agg {
		if _, alive := aliveMap[st.PID]; !alive {
			continue
		}
		if cur, ok := e.softState[st.PID]; ok && cur.StormThrottled {
			st.Throttled = true
		}
		out = append(out, *st)
	}
	e.softMu.Unlock()
	sort.Slice(out, func(i, j int) bool { return out[i].ChildCount > out[j].ChildCount })
	return out
}

func (e *Engine) applyStormThrottle(p proc.Info, family map[uint32]bool, reason string, now time.Time) (applied bool, freshCycle bool) {
	selfPID := uint32(os.Getpid())
	if p.PID == selfPID || p.PID <= 4 || family[p.PID] ||
		proc.IsShellOrSystemHost(p.Name) || e.isProtectedProc(p.PID, p.Name) || e.isStormProtected(p.Name) ||
		e.qosDenied[p.PID] {
		return false, false
	}
	e.softMu.Lock()
	st := e.softState[p.PID]
	if st.StormThrottled {
		e.softMu.Unlock()
		return false, false
	}
	st.Name = p.Name
	st.ParentPID = p.ParentPID
	st.WorkingSet = p.WorkingSet
	st.Private = p.Private
	if st.ManagedAt.IsZero() {
		st.ManagedAt = now
	}
	changed := false
	if st.MemoryPriority != proc.MemoryPriorityLow && st.MemoryPriority != proc.MemoryPriorityVeryLow {
		if err := proc.SetMemoryPriority(p.PID, proc.MemoryPriorityLow); err == nil {
			st.MemoryPriority = proc.MemoryPriorityLow
			changed = true
		}
	}
	if !st.EcoQoS {
		if err := proc.SetEcoQoS(p.PID, true); err == nil {
			st.EcoQoS = true
			changed = true
		}
	}
	if !st.BelowNormal && !proc.VisibleWindowPIDs()[p.PID] {
		if err := proc.SetBelowNormalPriority(p.PID, true); err == nil {
			st.BelowNormal = true
			changed = true
		}
	}
	if st.EcoQoS || st.BelowNormal || st.MemoryPriority != 0 {
		st.StormThrottled = true
		e.softState[p.PID] = st
		e.softMu.Unlock()
		if changed {
			freshCycle = e.recordStormSuppressionCycle(p, reason, now)
		}
		return changed, freshCycle
	}
	e.softMu.Unlock()
	e.qosDenied[p.PID] = true
	return false, false
}

func (e *Engine) recordStormSuppressionCycle(p proc.Info, reason string, now time.Time) bool {
	if e.stormLogAt == nil {
		e.stormLogAt = map[string]time.Time{}
	}
	if len(e.stormLogAt) > 64 {
		for k, ts := range e.stormLogAt {
			if now.Sub(ts) > time.Hour {
				delete(e.stormLogAt, k)
			}
		}
	}
	nameKey := strings.ToLower(strings.TrimSpace(p.Name))
	if nameKey == "" {
		nameKey = fmt.Sprintf("pid:%d", p.PID)
	}
	if lastLog, seen := e.stormLogAt[nameKey]; seen && now.Sub(lastLog) < 15*time.Minute {
		return false
	}
	e.stormLogAt[nameKey] = now
	e.record(journal.Entry{
		Kind:   "storm_throttle",
		Action: "suppress_spawn_storm",
		Reason: reason,
		Targets: []journal.Target{{
			PID:          p.PID,
			Name:         p.Name,
			WorkingSetMB: float64(p.WorkingSet) / (1 << 20),
		}},
	})
	return true
}

func isKnownStormHost(name string) bool {
	switch strings.ToLower(name) {
	case "lenovopcmanagerservice.exe", "lnvsvcfdn.exe", "slbagent.exe", "appvant.exe",
		"esurfingsvr.exe", "wetype_update.exe":
		return true
	default:
		return false
	}
}

func (e *Engine) hasProtectedAncestor(pid uint32, byPID map[uint32]proc.Info) bool {
	curPID := pid
	for depth := 0; depth < 4; depth++ {
		cur, ok := byPID[curPID]
		if !ok || cur.ParentPID <= 4 || cur.ParentPID == curPID {
			break
		}
		anc, ok := byPID[cur.ParentPID]
		if !ok {
			break
		}
		if e.isProtectedProc(anc.PID, anc.Name) || e.isStormProtected(anc.Name) {
			return true
		}
		curPID = anc.PID
	}
	return false
}

func (e *Engine) isStormProtected(name string) bool {
	return config.IsDisallowedStormTarget(name)
}

func (e *Engine) isUserSuppressedSpawner(name string) bool {
	if name == "" || e.isProtected(name) || e.isStormProtected(name) {
		return false
	}
	target := strings.ToLower(strings.TrimSpace(name))
	for _, item := range e.cfg.SuppressedSpawners {
		if strings.EqualFold(strings.TrimSpace(item), target) {
			return true
		}
	}
	return false
}

func (e *Engine) learnSuppressedSpawner(name string) bool {
	clean := strings.ToLower(strings.TrimSpace(name))
	if clean == "" || proc.IsShellOrSystemHost(clean) || e.isProtected(clean) || e.isStormProtected(clean) {
		return false
	}
	if e.isUserSuppressedSpawner(clean) {
		return false
	}
	e.cfg.SuppressedSpawners = append(e.cfg.SuppressedSpawners, clean)
	_ = config.Save(e.cfg)
	e.record(journal.Entry{
		Kind:   "storm_list",
		Action: "auto_learn_spawner",
		Reason: fmt.Sprintf("自动将高频派生/泄漏宿主 %s 加入长期压制名单", clean),
		Targets: []journal.Target{{
			Name: clean,
		}},
	})
	return true
}

// AddSuppressedSpawner adds a process name to the persistent storm suppression list.
func (e *Engine) AddSuppressedSpawner(name string) bool {
	clean := strings.ToLower(strings.TrimSpace(name))
	if clean == "" || proc.IsShellOrSystemHost(clean) || e.isProtected(clean) || e.isStormProtected(clean) {
		return false
	}
	if !e.isUserSuppressedSpawner(clean) {
		e.cfg.SuppressedSpawners = append(e.cfg.SuppressedSpawners, clean)
		_ = config.Save(e.cfg)
	}
	if e.cfg.Mode == "guard" && e.cfg.Actions.SuppressSpawnStorm {
		if procs, _, err := proc.ListAll(); err == nil {
			now := time.Now()
			family := proc.FamilyPIDs(procs, proc.ForegroundPID())
			for _, p := range procs {
				if strings.EqualFold(p.Name, clean) {
					_, _ = e.applyStormThrottle(p, family, fmt.Sprintf("手动将 %s(%d) 加入长期压制名单", p.Name, p.PID), now)
				}
			}
		}
	}
	return true
}

// RemoveSuppressedSpawner removes a process name from the persistent storm suppression list
// and releases any matching active storm throttle immediately.
func (e *Engine) RemoveSuppressedSpawner(name string) bool {
	clean := strings.ToLower(strings.TrimSpace(name))
	if clean == "" {
		return false
	}
	removed := false
	next := make([]string, 0, len(e.cfg.SuppressedSpawners))
	for _, item := range e.cfg.SuppressedSpawners {
		if strings.EqualFold(strings.TrimSpace(item), clean) {
			removed = true
			continue
		}
		next = append(next, item)
	}
	if !removed {
		return false
	}
	e.cfg.SuppressedSpawners = next
	_ = config.Save(e.cfg)
	restores := 0
	e.softMu.Lock()
	for pid, st := range e.softState {
		if st.StormThrottled && strings.EqualFold(st.Name, clean) {
			restoreProcessControls(pid, st)
			delete(e.softState, pid)
			restores++
		}
	}
	e.softMu.Unlock()
	if e.lg != nil && restores > 0 {
		e.lg.RecordSoft(0, restores)
	}
	return true
}

// SuppressedSpawners returns a copy of the configured persistent storm suppression names.
func (e *Engine) SuppressedSpawners() []string {
	out := make([]string, len(e.cfg.SuppressedSpawners))
	copy(out, e.cfg.SuppressedSpawners)
	return out
}

func isAFKNeverSuspend(name string) bool {
	low := strings.ToLower(strings.TrimSpace(name))
	if isEssentialInteractive(low) || isProtectedCoreSession0(low) || proc.IsShellOrSystemHost(low) {
		return true
	}
	switch low {
	case "svchost.exe", "taskhostw.exe", "conhost.exe", "dllhost.exe", "runtimebroker.exe",
		"applicationframehost.exe", "systemsettings.exe", "taskmgr.exe", "explorer.exe",
		"hipsdaemon.exe", "hipstray.exe", "usysdiag.exe", "wsctrlsvc.exe", "msmpeng.exe",
		"antigravity.exe", "omnicode.exe", "zcode.exe", "code.exe", "cursor.exe", "windsurf.exe",
		"gemini.exe", "geminiconnector.exe", "geminiapplauncher.exe",
		"msedge.exe", "chrome.exe", "firefox.exe", "brave.exe", "wechat.exe", "weixin.exe",
		"msedgewebview2.exe", "webview2.exe", "wechatappex.exe", "douyin.exe", "douyin_tray.exe",
		"baidunetdisk.exe", "baidunetdiskrender.exe", "qq.exe", "qqex.exe", "videobox.exe",
		"shellexperiencehost.exe", "searchhost.exe", "startmenuexperiencehost.exe", "textinputhost.exe",
		"git.exe", "go.exe", "rg.exe", "node.exe", "python.exe", "pythonw.exe":
		return true
	default:
		return false
	}
}

func isAFKBackgroundPollSpawner(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "language_server.exe", "cockpit-tools.exe", "wetype_update.exe", "ocr.exe":
		return true
	default:
		return false
	}
}

func (e *Engine) stepAFKSpawnFreeze(s Sample, a *Assessment, family map[uint32]bool, guardActive bool) {
	// Undo any suspensions left behind by a previous instance that exited without resuming.
	e.RecoverLeftoverAFKSuspensions()

	idleDur := proc.UserIdleDuration()
	activeFullscreen := a.FullscreenQuiet && idleDur < 5*time.Minute
	if !guardActive || activeFullscreen || !e.cfg.Actions.SuppressSpawnStorm {
		e.resumeAllAFKFrozen()
		a.AFKFrozenCount = 0
		return
	}

	isDeepAFK := idleDur >= 3*time.Minute

	alive := make(map[uint32]proc.Info, len(s.Procs))
	for _, p := range s.Procs {
		alive[p.PID] = p
	}
	familyNames := make(map[string]bool)
	for _, p := range s.Procs {
		if family[p.PID] && p.Name != "" {
			familyNames[strings.ToLower(strings.TrimSpace(p.Name))] = true
		}
	}

	e.afkMu.Lock()
	stateDirty := false
	for pid := range e.afkFrozenPIDs {
		p, ok := alive[pid]
		if !ok {
			e.afkDropTrackingLocked(pid)
			stateDirty = true
			continue
		}
		inFG := family[pid] || family[p.ParentPID]
		if !inFG {
			if par, ok := alive[p.ParentPID]; ok && familyNames[strings.ToLower(strings.TrimSpace(par.Name))] {
				inFG = true
			}
		}
		if inFG && idleDur < 35*time.Second {
			e.afkResumeLocked(pid)
			stateDirty = true
			continue
		}
		if p.SessionID == 0 || e.isProtectedProc(p.PID, p.Name) || isAFKNeverSuspend(p.Name) {
			e.afkResumeLocked(pid)
			stateDirty = true
			continue
		}
		// While the user is at the keyboard (!isDeepAFK) only verified headless background
		// pollers may stay pulse-gated. Every interactive app — and every storm host or
		// auto-learned spawner such as Electron suites (Gemini, etc.) — is released
		// immediately instead of being kept frozen behind 45s heartbeat pulses.
		if !isDeepAFK && !isAFKBackgroundPollSpawner(p.Name) {
			e.afkResumeLocked(pid)
			stateDirty = true
			continue
		}
	}

	if !isDeepAFK && len(e.afkFrozenPIDs) > 0 && (e.afkLastPulseAt.IsZero() || s.At.Sub(e.afkLastPulseAt) >= 45*time.Second) {
		e.afkLastPulseAt = s.At
		pulsed := make([]uint32, 0, len(e.afkFrozenPIDs))
		for pid := range e.afkFrozenPIDs {
			e.afkResumeForPulseLocked(pid)
			pulsed = append(pulsed, pid)
		}
		e.afkMu.Unlock()
		if stateDirty {
			e.persistAFKSuspensionState()
		}
		go func(pids []uint32) {
			time.Sleep(1200 * time.Millisecond)
			userBack := proc.UserIdleDuration() < 2*time.Second
			var fg uint32
			if userBack {
				fg = proc.ForegroundPID()
			}
			e.afkMu.Lock()
			for _, pid := range pids {
				if _, stillTracked := e.afkFrozenPIDs[pid]; !stillTracked {
					continue
				}
				if userBack && (pid == fg || e.afkParentPIDs[pid] == fg) {
					e.afkDropTrackingLocked(pid)
					continue
				}
				e.afkReSuspendLocked(pid)
			}
			e.afkMu.Unlock()
			e.persistAFKSuspensionState()
		}(pulsed)
	} else {
		e.afkMu.Unlock()
		if stateDirty {
			e.persistAFKSuspensionState()
		}
	}

	selfPID := uint32(os.Getpid())
	visibleWin := proc.VisibleWindowPIDs()
	visibleNames := make(map[string]bool)
	for _, p := range s.Procs {
		if visibleWin[p.PID] && p.Name != "" {
			visibleNames[strings.ToLower(strings.TrimSpace(p.Name))] = true
		}
	}
	candidatePIDs := make(map[uint32]string)

	for _, p := range s.Procs {
		if isAFKBackgroundPollSpawner(p.Name) {
			if isDeepAFK || e.lastLeakSuspected || a.SpawnRatePerMin >= 12 {
				candidatePIDs[p.PID] = p.Name
			}
			continue
		}
		// Storm hosts and user-suppressed spawners are frozen only during deep AFK
		// (user away >= 3 minutes) and are always woken the moment the user returns.
		if isDeepAFK && (e.isUserSuppressedSpawner(p.Name) || isKnownStormHost(p.Name)) {
			candidatePIDs[p.PID] = p.Name
		}
	}

	var newlyFrozen []journal.Target
	e.afkMu.Lock()
	for pid, name := range candidatePIDs {
		if pid <= 4 || pid == selfPID {
			continue
		}
		if _, already := e.afkFrozenPIDs[pid]; already {
			continue
		}
		if e.isProtectedProc(pid, name) || isAFKNeverSuspend(name) {
			continue
		}
		p, ok := alive[pid]
		if !ok || p.SessionID == 0 {
			continue
		}
		// Never suspend any process that itself owns a visible/taskbar window or shares an image
		// name with a visible window. Headless background pollers (e.g. language_server.exe) have
		// no UI window of their own and remain eligible for off-foreground/deep-AFK pulse gating
		// even when their parent IDE owns a window (waking in <80ms on foreground switch).
		if visibleWin[pid] || visibleNames[strings.ToLower(strings.TrimSpace(p.Name))] {
			continue
		}
		if visibleWin[p.ParentPID] && !isAFKBackgroundPollSpawner(p.Name) {
			continue
		}
		if !isDeepAFK && e.lastCPUPct[pid] >= 2.0 {
			continue
		}
		inFG := family[pid] || family[p.ParentPID]
		if !inFG {
			if par, ok := alive[p.ParentPID]; ok && familyNames[strings.ToLower(strings.TrimSpace(par.Name))] {
				inFG = true
			}
		}
		if inFG && idleDur < 35*time.Second {
			continue
		}
		if err := e.afkSuspendLocked(pid, p); err == nil {
			if e.afkLastPulseAt.IsZero() {
				e.afkLastPulseAt = s.At
			}
			newlyFrozen = append(newlyFrozen, journal.Target{
				PID:          p.PID,
				Name:         p.Name,
				WorkingSetMB: float64(p.WorkingSet) / (1 << 20),
			})
		}
	}
	frozenTotal := len(e.afkFrozenPIDs)
	nameSet := make(map[string]struct{}, frozenTotal)
	for _, nm := range e.afkFrozenPIDs {
		if nm != "" {
			nameSet[strings.ToLower(strings.TrimSpace(nm))] = struct{}{}
		}
	}
	e.afkMu.Unlock()
	if len(newlyFrozen) > 0 {
		e.persistAFKSuspensionState()
	}

	var frozenNames []string
	for nm := range nameSet {
		frozenNames = append(frozenNames, nm)
	}
	sort.Strings(frozenNames)

	a.AFKFrozenCount = frozenTotal
	a.AFKFrozenNames = frozenNames
	if frozenTotal > 0 {
		e.ensureAFKWatchdog()
	}
	if len(newlyFrozen) > 0 {
		if e.afkLogAt == nil {
			e.afkLogAt = map[string]time.Time{}
		}
		var logTargets []journal.Target
		for _, tgt := range newlyFrozen {
			key := strings.ToLower(strings.TrimSpace(tgt.Name))
			if lastLog, seen := e.afkLogAt[key]; !seen || s.At.Sub(lastLog) >= 10*time.Minute {
				e.afkLogAt[key] = s.At
				logTargets = append(logTargets, tgt)
			}
		}
		if len(logTargets) > 0 {
			modeDesc := "后台离焦脉冲门控（每 45s 放行 1.2s 心跳，削减 97% 僵尸派生）"
			if isDeepAFK {
				modeDesc = fmt.Sprintf("离席满 %.0f 分钟零派生冻结（100%% 阻断夜间僵尸累积）", idleDur.Minutes())
			}
			e.record(journal.Entry{
				Kind:    "storm_throttle",
				Action:  "afk_freeze_spawners",
				Reason:  fmt.Sprintf("全自动派生治理已对 %d 个高频派生源启用%s，切回前台或键鼠活动 80ms 内无感瞬时唤醒", len(logTargets), modeDesc),
				Targets: logTargets,
			})
		}
	}
}

func (e *Engine) ensureAFKWatchdog() {
	e.afkMu.Lock()
	if e.afkWatchdogRunning || len(e.afkFrozenPIDs) == 0 {
		e.afkMu.Unlock()
		return
	}
	e.afkWatchdogRunning = true
	e.afkMu.Unlock()

	go func() {
		ticker := time.NewTicker(80 * time.Millisecond)
		defer ticker.Stop()
		for range ticker.C {
			e.afkMu.Lock()
			if len(e.afkFrozenPIDs) == 0 {
				e.afkWatchdogRunning = false
				e.afkMu.Unlock()
				return
			}
			fg := proc.ForegroundPID()
			idle := proc.UserIdleDuration()
			var wakePIDs []uint32
			for pid := range e.afkFrozenPIDs {
				parentPID := e.afkParentPIDs[pid]
				if fg != 0 && (pid == fg || (parentPID != 0 && parentPID == fg)) && idle < 35*time.Second {
					wakePIDs = append(wakePIDs, pid)
				}
			}
			for _, pid := range wakePIDs {
				e.afkResumeLocked(pid)
			}
			emptyAfter := len(e.afkFrozenPIDs) == 0
			e.afkMu.Unlock()
			if len(wakePIDs) > 0 {
				e.persistAFKSuspensionState()
			}
			if emptyAfter {
				e.afkMu.Lock()
				e.afkWatchdogRunning = false
				e.afkMu.Unlock()
				return
			}
		}
	}()
}

func (e *Engine) resumeAllAFKFrozen() {
	e.afkMu.Lock()
	if len(e.afkFrozenPIDs) == 0 {
		e.afkMu.Unlock()
		return
	}
	toResume := make(map[uint32]string, len(e.afkFrozenPIDs))
	depths := make(map[uint32]int, len(e.afkFrozenPIDs))
	for pid, name := range e.afkFrozenPIDs {
		toResume[pid] = name
		d := e.afkSuspendDepth[pid]
		if d < 1 {
			d = 1
		}
		depths[pid] = d
	}
	e.afkFrozenPIDs = map[uint32]string{}
	e.afkParentPIDs = map[uint32]uint32{}
	e.afkSuspendDepth = map[uint32]int{}
	e.afkFrozenCreate = map[uint32]int64{}
	e.afkMu.Unlock()

	var resumed []journal.Target
	for pid, name := range toResume {
		_ = proc.ResumeProcessTimes(pid, depths[pid])
		resumed = append(resumed, journal.Target{PID: pid, Name: name})
	}
	saveAFKSuspendedState(nil)
	if len(resumed) > 0 {
		e.record(journal.Entry{
			Kind:    "storm_throttle",
			Action:  "afk_resume_spawners",
			Reason:  fmt.Sprintf("检测到前台焦点切回或调度释放，已 80ms 无感唤醒 %d 个脉冲门控派生源", len(resumed)),
			Targets: resumed,
		})
	}
}
