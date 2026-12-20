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

// ManagedProcessInfo describes one background process currently under MEMORA QoS control.
type ManagedProcessInfo struct {
	PID              uint32  `json:"pid"`
	Name             string  `json:"name"`
	WorkingSetMB     float64 `json:"working_set_mb"`
	PrivateMB        float64 `json:"private_mb"`
	MemoryPriority   string  `json:"memory_priority"`
	EcoQoS           bool    `json:"eco_qos"`
	BelowNormalCPU   bool    `json:"below_normal_cpu"`
	StormThrottled   bool    `json:"storm_throttled"`
	SoftWSCapped     bool    `json:"soft_ws_capped,omitempty"`
	AdaptiveCooldown bool    `json:"adaptive_cooldown"`
	ManagedSeconds   int64   `json:"managed_seconds"`
}

// OptimizeTarget reports how much working set one process released during an optimize pass.
type OptimizeTarget struct {
	PID         uint32  `json:"pid"`
	Name        string  `json:"name"`
	ReclaimedMB float64 `json:"reclaimed_mb"`
}

// OptimizeResult summarizes an on-demand smart optimization sweep.
type OptimizeResult struct {
	Extreme               bool             `json:"extreme"`
	TrimmedCount          int              `json:"trimmed_count"`
	ServiceTrimmedCount   int              `json:"service_trimmed_count"`
	WSShrunkMB            float64          `json:"ws_shrunk_mb"`
	AvailGainMB           float64          `json:"avail_gain_mb"`
	SharedWSDeltaMB       float64          `json:"shared_ws_delta_mb"`
	SysCacheDeltaMB       float64          `json:"syscache_delta_mb"`
	StandbyDeltaMB        float64          `json:"standby_delta_mb"`
	StandbyPurged         bool             `json:"standby_purged"`
	ModifiedFlush         bool             `json:"modified_flushed"`
	CacheTrimmed          bool             `json:"cache_trimmed"`
	AllWorkingSetsEmptied bool             `json:"all_working_sets_emptied"`
	DurationMS            int64            `json:"duration_ms"`
	Targets               []OptimizeTarget `json:"targets,omitempty"`
}

// UpdateConfig mutates configuration atomically inside the engine loop, restores
// controls for any disabled actions, and saves config.json.
func (e *Engine) UpdateConfig(fn func(*config.Config)) error {
	if fn == nil {
		return nil
	}
	prev := e.cfg
	fn(&e.cfg)

	if e.cfg.Mode != "guard" {
		e.RestoreAll()
	} else {
		if prev.Actions.SoftMemoryPriority && !e.cfg.Actions.SoftMemoryPriority {
			e.restoreFeature(true, false, false, false)
		}
		if prev.Actions.EcoQoSBackground && !e.cfg.Actions.EcoQoSBackground {
			e.restoreFeature(false, true, true, false)
		}
		if prev.Actions.SuppressSpawnStorm && !e.cfg.Actions.SuppressSpawnStorm {
			e.restoreFeature(false, false, false, true)
		}
	}
	return config.Save(e.cfg)
}

// ConfigSnapshot returns a copy of the engine's active settings.
func (e *Engine) ConfigSnapshot() config.Config {
	return e.cfg
}

// ManagedProcesses returns a sorted snapshot of processes currently throttled by MEMORA.
func (e *Engine) ManagedProcesses() []ManagedProcessInfo {
	now := time.Now()
	e.softMu.Lock()
	out := make([]ManagedProcessInfo, 0, len(e.softState))
	for pid, st := range e.softState {
		prio := "Normal"
		if st.MemoryPriority == proc.MemoryPriorityVeryLow {
			prio = "VeryLow"
		} else if st.MemoryPriority == proc.MemoryPriorityLow {
			prio = "Low"
		}
		sec := int64(0)
		if !st.ManagedAt.IsZero() && now.After(st.ManagedAt) {
			sec = int64(now.Sub(st.ManagedAt).Seconds())
		}
		out = append(out, ManagedProcessInfo{
			PID:              pid,
			Name:             st.Name,
			WorkingSetMB:     float64(st.WorkingSet) / (1 << 20),
			PrivateMB:        float64(st.Private) / (1 << 20),
			MemoryPriority:   prio,
			EcoQoS:           st.EcoQoS,
			BelowNormalCPU:   st.BelowNormal,
			StormThrottled:   st.StormThrottled,
			SoftWSCapped:     st.SoftWSCapped,
			AdaptiveCooldown: e.isReboundProne(st.Name),
			ManagedSeconds:   sec,
		})
	}
	e.softMu.Unlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].StormThrottled != out[j].StormThrottled {
			return out[i].StormThrottled
		}
		return out[i].WorkingSetMB > out[j].WorkingSetMB
	})
	return out
}

// RecentJournal returns up to n most recent journal entries cleanly from disk.
func (e *Engine) RecentJournal(n int) []journal.Entry {
	if e.jr == nil {
		return nil
	}
	entries, err := journal.Tail(e.jr.Path(), n)
	if err != nil {
		return nil
	}
	for i, j := 0, len(entries)-1; i < j; i, j = i+1, j-1 {
		entries[i], entries[j] = entries[j], entries[i]
	}
	return entries
}

// computeSmartTier selects Tier 1 (cruise), Tier 2 (active balance), or Tier 3 (urgent)
// from physical memory availability and NUMA disparity.
func computeSmartTier(availPct float64, tightNUMA bool) (int, string) {
	return computeSmartTierWithCommit(availPct, 0, tightNUMA)
}

// computeSmartTierWithCommit evaluates both physical RAM availability and virtual Commit
// charge ratio so approaching Commit exhaustion (>=85% warn, >=92% critical) escalates
// protection before Windows triggers OOM process termination.
func computeSmartTierWithCommit(availPct, commitPct float64, tightNUMA bool) (int, string) {
	inUsePct := 100 - availPct
	switch {
	case inUsePct > 86 || commitPct >= 92 || (tightNUMA && availPct < 28):
		return 3, "三级 · 高压急救"
	case inUsePct >= 78 || commitPct >= 85:
		return 2, "二级 · 主动平衡"
	default:
		return 1, "一级 · 轻度巡航"
	}
}

func (e *Engine) stepSmartSchedule(opts Options, s Sample, a *Assessment, family map[uint32]bool, tightNUMA bool) bool {
	tier, label := computeSmartTierWithCommit(a.AvailPct, a.CommitPct, tightNUMA)
	a.SmartTier = tier
	a.SmartLabel = label

	// Tier 1+: Soft memory priority & EcoQoS & BelowNormal CPU on idle background processes.
	e.applySoftQoS(s, opts.TargetPID, family, a.Orphans, tier)

	t := e.cfg.Thresholds
	minWS := t.TrimMinWorkingSetMB
	if minWS <= 0 {
		minWS = 35
	}
	idleReq := time.Duration(t.IdleMinutes * float64(time.Minute))
	if idleReq <= 0 {
		idleReq = 4 * time.Minute
	}
	procCooldown := time.Duration(t.CooldownMinutes * float64(time.Minute))
	if procCooldown <= 0 {
		procCooldown = 2 * time.Minute
	}
	globalInterval := 45 * time.Second
	maxBatch := 6

	if tier < 2 {
		if a.AvailPct >= 35 {
			if minWS < 180 {
				minWS = 180
			}
			if idleReq < 5*time.Minute {
				idleReq = 5 * time.Minute
			}
			if procCooldown < 8*time.Minute {
				procCooldown = 8 * time.Minute
			}
			globalInterval = 60 * time.Second
			maxBatch = 6
		} else {
			if minWS < 64 {
				minWS = 64
			}
			if idleReq < 150*time.Second {
				idleReq = 150 * time.Second
			}
			if procCooldown < 4*time.Minute {
				procCooldown = 4 * time.Minute
			}
			globalInterval = 40 * time.Second
			maxBatch = 6
		}
	} else if tier >= 3 {
		if minWS > 20 {
			minWS = 20
		}
		if idleReq > 90*time.Second {
			idleReq = 90 * time.Second
		}
		if procCooldown > 90*time.Second {
			procCooldown = 90 * time.Second
		}
		globalInterval = 30 * time.Second
		maxBatch = 12
	}

	numaUrgent := tightNUMA && a.AvailPct < 28
	if e.lastLeakSuspected && s.Snap.TotalPhys > 0 && e.lastZombieLeakBytes >= s.Snap.TotalPhys/4 && !numaUrgent && a.AvailPct >= 12 {
		a.KernelLeakBackoff = true
		if tier >= 3 {
			if minWS < 64 {
				minWS = 64
			}
			if idleReq < 2*time.Minute {
				idleReq = 2 * time.Minute
			}
			backoffCD := 4 * time.Minute
			if e.lastZombieLeakBytes >= (s.Snap.TotalPhys*2)/5 {
				backoffCD = 6 * time.Minute
			}
			if procCooldown < backoffCD {
				procCooldown = backoffCD
			}
			if globalInterval < 45*time.Second {
				globalInterval = 45 * time.Second
			}
			if maxBatch > 8 {
				maxBatch = 8
			}
		}
	}

	if !e.lastSmartTrim.IsZero() && s.At.Sub(e.lastSmartTrim) < globalInterval && !numaUrgent {
		return false
	}

	var trimmedTargets []journal.Target
	var shrunkBytes uint64
	if e.cfg.Actions.TrimIdleWorkingSets {
		cands := e.trimCandidates(s.Procs, opts.TargetPID, family, s.At, minWS, idleReq, procCooldown, maxBatch)
		if len(cands) > 0 {
			MarkSelfMemoryAction()
		}
		for _, p := range cands {
			if delta, err := proc.TrimWorkingSetMeasured(p.PID); err == nil {
				e.trimmedPIDs[p.PID] = s.At
				if p.SessionID != 0 {
					e.recordTrimObservation(p, delta, s.At)
				}
				shrunkBytes += delta
				trimmedTargets = append(trimmedTargets, journal.Target{
					PID:          p.PID,
					Name:         p.Name,
					WorkingSetMB: float64(p.WorkingSet) / (1 << 20),
				})
			}
		}
	}

	purged := false
	flushed := false
	sysWSEmptied := false

	// Autonomous Foreground-Safe System Cache & Page List Thermostat:
	// Reserve EmptyAllWorkingSets strictly for severe NUMA starvation (<12% avail) when idle >=60s.
	// When RAM is abundant (Tier 1 & AvailPct >= 35%), keep Windows file cache warm instead of
	// trimming it every 3 minutes and spamming empty journal entries.
	if tightNUMA && a.AvailPct < 12 &&
		(e.lastSystemWSFlush.IsZero() || s.At.Sub(e.lastSystemWSFlush) >= 10*time.Minute) &&
		proc.UserIdleDuration() >= 60*time.Second {
		MarkSelfMemoryAction()
		if err := winmem.EmptyAllWorkingSets(); err == nil {
			sysWSEmptied = true
			e.lastSystemWSFlush = s.At
		}
		if err := winmem.TrimSystemFileCache(); err == nil {
			flushed = true
		}
		if err := winmem.FlushModified(); err == nil {
			flushed = true
		}
		if err := winmem.PurgeLowPriorityStandby(); err == nil {
			purged = true
			e.lastPurge = s.At
		}
	} else if tier >= 2 || numaUrgent || a.AvailPct < 35 {
		cacheInterval := 3 * time.Minute
		if tier >= 3 || numaUrgent {
			cacheInterval = 90 * time.Second
		}
		if e.lastPurge.IsZero() || s.At.Sub(e.lastPurge) >= cacheInterval {
			MarkSelfMemoryAction()
			if err := winmem.TrimSystemFileCache(); err == nil {
				flushed = true
			}
			if s.Snap.HasPages && s.Snap.Pages.Modified >= 48<<20 {
				if err := winmem.FlushModified(); err == nil {
					flushed = true
				}
			}
			if (tier >= 2 || numaUrgent) && e.cfg.Actions.PurgeStandby && s.Snap.HasPages &&
				float64(s.Snap.Pages.Standby)/(1<<20) >= t.StandbyPurgeMinMB {
				_ = winmem.FlushModified()
				if err := winmem.PurgeLowPriorityStandby(); err == nil {
					purged = true
				}
			}
			if flushed || purged {
				e.lastPurge = s.At
			}
		}
	} else if s.Snap.HasPages && s.Snap.Pages.Modified >= 128<<20 &&
		(e.lastPurge.IsZero() || s.At.Sub(e.lastPurge) >= 5*time.Minute) {
		// In abundant Tier-1 Cruise (>=35% avail), only quietly flush heavy dirty pages (>=128 MB).
		if err := winmem.FlushModified(); err == nil {
			e.lastPurge = s.At
		}
	}

	// Avoid empty no-op journal spam when no user/service process was trimmed and no standby/system WS purge ran.
	if len(trimmedTargets) == 0 && !purged && !sysWSEmptied {
		return false
	}
	e.lastSmartTrim = s.At

	shrunkMB := float64(shrunkBytes) / (1 << 20)
	availGainMB := 0.0
	if afterSnap, err := winmem.Collect(); err == nil && afterSnap.AvailPhys > s.Snap.AvailPhys {
		availGainMB = float64(afterSnap.AvailPhys-s.Snap.AvailPhys) / (1 << 20)
	}
	totalGainMB := availGainMB
	if shrunkMB > totalGainMB {
		totalGainMB = shrunkMB
	}

	b := statsOf(*a)
	action := "smart_schedule"
	if sysWSEmptied {
		action += "+empty_system_ws"
	}
	if purged {
		action += "+purge_low_priority_standby"
	}
	reasonText := fmt.Sprintf("%s（可用 %.1f%%），动态收敛 %d 个后台进程工作集", label, a.AvailPct, len(trimmedTargets))
	if sysWSEmptied {
		reasonText = fmt.Sprintf("%s（可用 %.1f%%），自动收紧内核系统工作集与 %d 个后台/服务工作集（净增可用 %.0f MB）", label, a.AvailPct, len(trimmedTargets), availGainMB)
	} else if len(trimmedTargets) == 0 && purged {
		reasonText = fmt.Sprintf("%s（可用 %.1f%%），清理低优先级待机缓存（净增可用 %.0f MB）", label, a.AvailPct, availGainMB)
	}
	e.record(journal.Entry{
		Kind:        "action",
		Action:      action,
		Reason:      reasonText,
		Before:      &b,
		Targets:     trimmedTargets,
		ReclaimedMB: totalGainMB,
		Result:      "ok",
	})
	if e.lg != nil {
		e.lg.RecordDynamicReclaim(totalGainMB)
		if purged || tier >= 3 {
			e.lg.RecordTrim(availGainMB, true)
		}
	}
	return true
}

func (e *Engine) trimCandidates(
	procs []proc.Info,
	targetPID uint32,
	family map[uint32]bool,
	now time.Time,
	minWSMB float64,
	idleReq time.Duration,
	procCooldown time.Duration,
	limit int,
) []proc.Info {
	self := uint32(os.Getpid())
	selfFamily := proc.FamilyPIDs(procs, self)
	minBytes := uint64(minWSMB * (1 << 20))
	cands := make([]proc.Info, 0, len(procs))
	for _, p := range procs {
		if targetPID != 0 && p.PID != targetPID {
			continue
		}
		if p.PID == self || selfFamily[p.PID] || p.PID <= 4 || family[p.PID] || proc.IsShellOrSystemHost(p.Name) || e.isProtectedProc(p.PID, p.Name) {
			continue
		}
		if p.SessionID == 0 {
			if isProtectedCoreSession0(p.Name) || p.WorkingSet < 64<<20 {
				continue
			}
		}
		if p.WorkingSet < minBytes {
			continue
		}
		if e.lastCPUPct[p.PID] >= 2.0 {
			continue
		}
		rebounds := e.reboundCount(p.Name)
		effIdleReq := idleReq
		if rebounds == 0 && e.procYieldMB[strings.ToLower(strings.TrimSpace(p.Name))] >= 120 {
			effIdleReq = (idleReq * 65) / 100
			if effIdleReq < 75*time.Second {
				effIdleReq = 75 * time.Second
			}
		}
		since, ok := e.idleSince[p.PID]
		if !ok || now.Sub(since) < effIdleReq {
			continue
		}
		effCooldown := computeReboundCooldown(procCooldown, rebounds)
		if rebounds >= 30 && minWSMB >= 60 && p.WorkingSet < 120<<20 {
			continue
		}
		e.softMu.Lock()
		st, hasSoft := e.softState[p.PID]
		e.softMu.Unlock()
		if hasSoft && st.MemoryPriority == proc.MemoryPriorityVeryLow && minWSMB >= 50 {
			if rebounds >= 2 || now.Sub(e.trimmedPIDs[p.PID]) < 30*time.Minute {
				continue
			}
		}
		if last, ok := e.trimmedPIDs[p.PID]; ok && now.Sub(last) < effCooldown {
			continue
		}
		cands = append(cands, p)
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].WorkingSet != cands[j].WorkingSet {
			return cands[i].WorkingSet > cands[j].WorkingSet
		}
		return e.idleSince[cands[i].PID].Before(e.idleSince[cands[j].PID])
	})
	if limit > 0 && len(cands) > limit {
		cands = cands[:limit]
	}
	return cands
}

func isProtectedCoreSession0(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "system", "idle", "system idle process", "registry", "secure system",
		"memory compression", "smss.exe", "csrss.exe", "wininit.exe", "services.exe",
		"lsass.exe", "lsaiso.exe", "winlogon.exe", "dwm.exe", "audiodg.exe",
		"memora.exe", "fontdrvhost.exe", "sihost.exe", "vmmem", "vmmemwsl":
		return true
	default:
		return false
	}
}

// OptimizeNow executes an immediate safe smart-scheduling pass on non-foreground idle processes
// and safe Session 0 services, trimming system cache and low-priority standby pages.
func (e *Engine) OptimizeNow() (OptimizeResult, error) {
	return e.OptimizeWithMode(false)
}

// OptimizeWithMode executes either standard deep reclamation (extreme=false) or RAMMap-grade
// system-wide working set / cache / standby reclamation (extreme=true, manual-only).
func (e *Engine) OptimizeWithMode(extreme bool) (OptimizeResult, error) {
	started := time.Now()
	MarkSelfMemoryAction()
	s, err := e.collect(Options{})
	if err != nil {
		return OptimizeResult{}, err
	}
	beforeMetrics := CaptureProbeMetrics(s, false)
	a := e.assess(s)
	fgPID := proc.ForegroundPID()
	family := proc.FamilyPIDs(s.Procs, fgPID)
	familyNames := make(map[string]bool)
	for _, p := range s.Procs {
		if family[p.PID] && p.Name != "" {
			familyNames[strings.ToLower(strings.TrimSpace(p.Name))] = true
		}
	}
	selfPID := uint32(os.Getpid())
	selfFamily := proc.FamilyPIDs(s.Procs, selfPID)
	const minBytes = 8 << 20

	var targets []proc.Info
	for _, p := range s.Procs {
		if p.PID == selfPID || selfFamily[p.PID] || p.PID <= 4 || p.WorkingSet < minBytes {
			continue
		}
		lowerName := strings.ToLower(strings.TrimSpace(p.Name))
		if p.SessionID == 0 {
			if isProtectedCoreSession0(lowerName) || e.isProtectedProc(p.PID, p.Name) || e.lastCPUPct[p.PID] >= 3.0 {
				continue
			}
		} else {
			if family[p.PID] || familyNames[lowerName] || proc.IsShellOrSystemHost(p.Name) || e.isProtectedProc(p.PID, p.Name) || e.lastCPUPct[p.PID] >= 2.0 {
				continue
			}
		}
		targets = append(targets, p)
	}
	sort.Slice(targets, func(i, j int) bool { return targets[i].WorkingSet > targets[j].WorkingSet })

	res := OptimizeResult{Extreme: extreme}
	var jTargets []journal.Target
	var totalShrunk uint64

	for _, p := range targets {
		if p.SessionID != 0 {
			e.softMu.Lock()
			st := e.softState[p.PID]
			st.Name = p.Name
			st.ParentPID = p.ParentPID
			st.WorkingSet = p.WorkingSet
			st.Private = p.Private
			if st.ManagedAt.IsZero() {
				st.ManagedAt = started
			}
			if e.cfg.Actions.SoftMemoryPriority && st.MemoryPriority != proc.MemoryPriorityVeryLow {
				if err := proc.SetMemoryPriority(p.PID, proc.MemoryPriorityVeryLow); err == nil {
					st.MemoryPriority = proc.MemoryPriorityVeryLow
				}
			}
			if e.cfg.Actions.EcoQoSBackground {
				if !st.EcoQoS {
					if err := proc.SetEcoQoS(p.PID, true); err == nil {
						st.EcoQoS = true
					}
				}
				if !st.BelowNormal && !proc.VisibleWindowPIDs()[p.PID] {
					if err := proc.SetBelowNormalPriority(p.PID, true); err == nil {
						st.BelowNormal = true
					}
				}
			}
			if st.MemoryPriority != 0 || st.EcoQoS || st.BelowNormal {
				e.softState[p.PID] = st
			}
			e.softMu.Unlock()
		}

		if delta, err := proc.TrimWorkingSetMeasured(p.PID); err == nil {
			e.trimmedPIDs[p.PID] = started
			if p.SessionID != 0 {
				e.recordTrimObservation(p, delta, started)
			} else {
				res.ServiceTrimmedCount++
			}
			res.TrimmedCount++
			totalShrunk += delta
			mb := float64(delta) / (1 << 20)
			if len(res.Targets) < 20 && mb >= 1 {
				res.Targets = append(res.Targets, OptimizeTarget{
					PID:         p.PID,
					Name:        p.Name,
					ReclaimedMB: mb,
				})
			}
			if len(jTargets) < 12 {
				jTargets = append(jTargets, journal.Target{
					PID:          p.PID,
					Name:         p.Name,
					WorkingSetMB: float64(p.WorkingSet) / (1 << 20),
				})
			}
		}
	}

	if extreme {
		if err := winmem.EmptyAllWorkingSets(); err == nil {
			res.AllWorkingSetsEmptied = true
			e.lastSystemWSFlush = started
		}
	}
	if err := winmem.TrimSystemFileCache(); err == nil {
		res.CacheTrimmed = true
	}
	if err := winmem.FlushModified(); err == nil {
		res.ModifiedFlush = true
	}
	if extreme || a.AvailPct < 18 {
		if err := winmem.PurgeStandby(); err == nil {
			res.StandbyPurged = true
			e.lastPurge = started
		} else if err := winmem.PurgeLowPriorityStandby(); err == nil {
			res.StandbyPurged = true
			e.lastPurge = started
		}
	} else if err := winmem.PurgeLowPriorityStandby(); err == nil {
		res.StandbyPurged = true
		e.lastPurge = started
	}
	MarkSelfMemoryAction()

	afterSample, afterErr := e.collect(Options{})
	var afterSnap winmem.Snapshot
	if afterErr == nil {
		afterSnap = afterSample.Snap
		afterMetrics := CaptureProbeMetrics(afterSample, false)
		if afterSnap.AvailPhys > s.Snap.AvailPhys {
			res.AvailGainMB = float64(afterSnap.AvailPhys-s.Snap.AvailPhys) / (1 << 20)
		}
		res.SharedWSDeltaMB = float64(int64(afterMetrics.SharedWSBytes)-int64(beforeMetrics.SharedWSBytes)) / (1 << 20)
		res.SysCacheDeltaMB = float64(int64(afterMetrics.SystemCacheBytes)-int64(beforeMetrics.SystemCacheBytes)) / (1 << 20)
		res.StandbyDeltaMB = float64(int64(afterMetrics.StandbyBytes)-int64(beforeMetrics.StandbyBytes)) / (1 << 20)
		RecordProbeEvent(ProbeRecord{
			At:              time.Now(),
			Kind:            "memora_optimize",
			Note:            fmt.Sprintf("manual_optimize extreme=%v trimmed=%d svc=%d cacheTrimmed=%v allWS=%v", extreme, res.TrimmedCount, res.ServiceTrimmedCount, res.CacheTrimmed, res.AllWorkingSetsEmptied),
			Before:          &beforeMetrics,
			After:           &afterMetrics,
			AvailDeltaMB:    res.AvailGainMB,
			SharedWSDeltaMB: res.SharedWSDeltaMB,
			PrivWSDeltaMB:   float64(int64(afterMetrics.PrivateWSBytes)-int64(beforeMetrics.PrivateWSBytes)) / (1 << 20),
			StandbyDeltaMB:  res.StandbyDeltaMB,
			SysCacheDeltaMB: res.SysCacheDeltaMB,
			TopShrunkProcs:  diffShrunkProcesses(s.Procs, afterSample.Procs, 15),
			Extra: map[string]any{
				"extreme":                  extreme,
				"trimmed_count":            res.TrimmedCount,
				"service_trimmed_count":    res.ServiceTrimmedCount,
				"all_working_sets_emptied": res.AllWorkingSetsEmptied,
				"cache_trimmed":            res.CacheTrimmed,
				"standby_purged":           res.StandbyPurged,
			},
		})
	} else if cs, cErr := winmem.Collect(); cErr == nil {
		afterSnap = cs
		afterErr = nil
		if cs.AvailPhys > s.Snap.AvailPhys {
			res.AvailGainMB = float64(cs.AvailPhys-s.Snap.AvailPhys) / (1 << 20)
		}
	}

	res.WSShrunkMB = float64(totalShrunk) / (1 << 20)
	res.DurationMS = time.Since(started).Milliseconds()

	recordedMB := res.AvailGainMB
	if res.WSShrunkMB > recordedMB {
		recordedMB = res.WSShrunkMB
	}
	b := statsOf(a)
	var af *journal.Stats
	if afterErr == nil {
		afVal := statsOf(Assessment{Snap: afterSnap, AvailPct: afterSnap.AvailablePercent()})
		af = &afVal
	}
	actionName := "manual_smart_optimize"
	reasonPrefix := "用户手动触发一键深度释压"
	if extreme {
		actionName = "manual_extreme_optimize"
		reasonPrefix = "用户手动触发强力全域释压"
	}
	e.record(journal.Entry{
		Kind:        "action",
		Action:      actionName,
		Reason:      fmt.Sprintf("%s（压缩 %d 个工作集 %.0f MB [含系统服务 %d 个]，系统可用净增 %.0f MB）", reasonPrefix, res.TrimmedCount, res.WSShrunkMB, res.ServiceTrimmedCount, res.AvailGainMB),
		Before:      &b,
		After:       af,
		Targets:     jTargets,
		ReclaimedMB: recordedMB,
		Result:      "ok",
	})
	if e.lg != nil {
		e.lg.RecordDynamicReclaim(recordedMB)
		e.lg.RecordTrim(res.AvailGainMB, a.AvailPct < e.cfg.Thresholds.AvailableLowPercent)
		_ = e.lg.Flush()
	}
	return res, nil
}

func (e *Engine) recordTrimObservation(p proc.Info, shrunkBytes uint64, at time.Time) {
	if shrunkBytes < 8<<20 || p.PID == 0 {
		return
	}
	if e.lastTrimObs == nil {
		e.lastTrimObs = map[uint32]trimObservation{}
	}
	postWS := uint64(0)
	if p.WorkingSet > shrunkBytes {
		postWS = p.WorkingSet - shrunkBytes
	}
	e.lastTrimObs[p.PID] = trimObservation{
		At:          at,
		Name:        p.Name,
		PostTrimWS:  postWS,
		ShrunkBytes: shrunkBytes,
	}
	if key := strings.ToLower(strings.TrimSpace(p.Name)); key != "" {
		if e.procYieldMB == nil {
			e.procYieldMB = map[string]float64{}
		}
		e.procYieldMB[key] += float64(shrunkBytes) / (1 << 20)
	}
}

func (e *Engine) evaluateTrimRebounds(s Sample) {
	if len(e.lastTrimObs) == 0 {
		return
	}
	if e.reboundCounts == nil {
		e.reboundCounts = map[string]int{}
	}
	alive := make(map[uint32]proc.Info, len(s.Procs))
	for _, p := range s.Procs {
		alive[p.PID] = p
	}
	for pid, obs := range e.lastTrimObs {
		p, ok := alive[pid]
		if !ok {
			delete(e.lastTrimObs, pid)
			continue
		}
		dt := s.At.Sub(obs.At)
		if dt > 5*time.Minute {
			delete(e.lastTrimObs, pid)
			continue
		}
		if obs.Checked {
			continue
		}
		if dt > 2*time.Minute {
			obs.Checked = true
			e.lastTrimObs[pid] = obs
			continue
		}
		if dt < 8*time.Second || e.lastCPUPct[pid] >= 2.0 {
			continue
		}
		reboundThreshold := obs.PostTrimWS + uint64(float64(obs.ShrunkBytes)*0.65)
		if p.WorkingSet >= reboundThreshold {
			obs.Checked = true
			e.lastTrimObs[pid] = obs
			key := strings.ToLower(strings.TrimFunc(p.Name, func(r rune) bool {
				return r < 32 || r == ' ' || r == '\t'
			}))
			if key == "" {
				continue
			}
			e.reboundCounts[key]++
			if e.lg != nil {
				e.lg.RecordReboundProc(key, e.reboundCounts[key])
			}
			if e.reboundCounts[key] == 2 {
				e.record(journal.Entry{
					Kind:   "adaptive_calib",
					Action: "rebound_cooldown_calibrated",
					Reason: fmt.Sprintf("检测到 %s(%d) 在工作集收紧后 2 分钟内自动反扑回涨，已自动延长其硬 Trim 冷静期 4 倍并转为仅 EcoQoS + VeryLow 软约束，消除无效磁盘换页", p.Name, p.PID),
					Targets: []journal.Target{{
						PID:          p.PID,
						Name:         p.Name,
						WorkingSetMB: float64(p.WorkingSet) / (1 << 20),
					}},
				})
			}
		}
	}
}

func (e *Engine) reboundCount(name string) int {
	if len(e.reboundCounts) == 0 || name == "" {
		return 0
	}
	return e.reboundCounts[strings.ToLower(strings.TrimSpace(name))]
}

func computeReboundCooldown(base time.Duration, rebounds int) time.Duration {
	if rebounds < 2 {
		return base
	}
	var mult time.Duration = 4
	minFloor := 30 * time.Minute
	switch {
	case rebounds >= 30:
		mult = 8
		minFloor = 60 * time.Minute
	case rebounds >= 10:
		mult = 6
		minFloor = 45 * time.Minute
	}
	eff := base * mult
	if eff < minFloor {
		eff = minFloor
	}
	return eff
}

func (e *Engine) isReboundProne(name string) bool {
	return e.reboundCount(name) >= 2
}

// AdaptiveCooldownNames returns sorted process names that tripped automatic rebound calibration.
func (e *Engine) AdaptiveCooldownNames() []string {
	if len(e.reboundCounts) == 0 {
		return nil
	}
	var out []string
	for name, cnt := range e.reboundCounts {
		if cnt >= 2 {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}
