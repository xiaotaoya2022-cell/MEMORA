package engine

import (
	"fmt"
	"reflect"

	"memora/internal/config"
	"memora/internal/journal"
	"memora/internal/proc"
)

// ReloadConfigFromDisk re-reads config.json and applies edits that were made outside
// MEMORA's own UI (hand edits, scripts, other tooling) without restarting the daemon.
// It must be called from the engine loop goroutine. Returns true when something
// changed and was applied live.
func (e *Engine) ReloadConfigFromDisk() bool {
	next, err := config.Load()
	if err != nil {
		return false
	}
	prev := e.cfg
	if reflect.DeepEqual(prev, next) {
		return false
	}
	e.cfg = next

	if next.Mode != "guard" {
		e.RestoreAll()
	} else {
		if prev.Actions.SoftMemoryPriority && !next.Actions.SoftMemoryPriority {
			e.restoreFeature(true, false, false, false)
		}
		if prev.Actions.EcoQoSBackground && !next.Actions.EcoQoSBackground {
			e.restoreFeature(false, true, true, false)
		}
		if prev.Actions.SuppressSpawnStorm && !next.Actions.SuppressSpawnStorm {
			e.restoreFeature(false, false, false, true)
		}
	}
	released := e.releaseNewlyProtected()
	e.record(journal.Entry{
		Kind:   "config_reload",
		Action: "hot_reload",
		Reason: fmt.Sprintf("检测到外部配置变更，已热加载：mode=%s，白名单 %d 条，释放受管/挂起进程 %d 个", next.Mode, len(next.Whitelist), released),
	})
	return true
}

// releaseNewlyProtected restores every soft-managed or AFK-frozen process that the
// engine's current whitelist + protected configuration now covers. It mirrors the
// restore side effects of AddWhitelistBatch but works for any config change (e.g. a
// hand-edited whitelist or mode switched from guard to observe).
func (e *Engine) releaseNewlyProtected() int {
	restores := 0
	type restoreItem struct {
		pid uint32
		st  softControl
	}
	var toRestore []restoreItem
	e.softMu.Lock()
	for pid, st := range e.softState {
		if e.isProtectedProc(pid, st.Name) {
			toRestore = append(toRestore, restoreItem{pid: pid, st: st})
			delete(e.softState, pid)
		}
	}
	e.softMu.Unlock()
	for _, item := range toRestore {
		restoreProcessControls(item.pid, item.st)
		restores++
	}

	type resumeItem struct {
		pid   uint32
		depth int
	}
	var toResume []resumeItem
	e.afkMu.Lock()
	for pid, name := range e.afkFrozenPIDs {
		if e.isProtectedProc(pid, name) {
			d := e.afkSuspendDepth[pid]
			if d < 1 {
				d = 1
			}
			toResume = append(toResume, resumeItem{pid: pid, depth: d})
			e.afkDropTrackingLocked(pid)
		}
	}
	e.afkMu.Unlock()
	for _, it := range toResume {
		_ = proc.ResumeProcessTimes(it.pid, it.depth)
		restores++
	}
	if len(toResume) > 0 {
		e.persistAFKSuspensionState()
	}
	if e.lg != nil && restores > 0 {
		e.lg.RecordSoft(0, restores)
	}
	return restores
}