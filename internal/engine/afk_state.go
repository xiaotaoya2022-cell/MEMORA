package engine

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"memora/internal/config"
	"memora/internal/journal"
	"memora/internal/proc"
)

// afkSuspendedRecord is one persisted entry describing a process whose threads still
// carry a suspend count owned by MEMORA's AFK freeze logic. Persisting the accounting
// lets a later MEMORA instance undo leftover suspensions even after a crash or a force
// kill, instead of leaving the victim process forever suspended.
type afkSuspendedRecord struct {
	PID        uint32 `json:"pid"`
	Name       string `json:"name"`
	Depth      int    `json:"depth"`
	CreateTime int64  `json:"create_time"`
}

type afkSuspendedFile struct {
	Items []afkSuspendedRecord `json:"items"`
}

// afkSuspendedStatePath returns the file that persists AFK suspension accounting.
func afkSuspendedStatePath() string {
	return filepath.Join(config.Dir(), "afk_suspended.json")
}

func loadAFKSuspendedState() []afkSuspendedRecord {
	data, err := os.ReadFile(afkSuspendedStatePath())
	if err != nil {
		return nil
	}
	var f afkSuspendedFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil
	}
	return f.Items
}

func saveAFKSuspendedState(items []afkSuspendedRecord) {
	path := afkSuspendedStatePath()
	if len(items) == 0 {
		_ = os.Remove(path)
		return
	}
	sort.Slice(items, func(i, j int) bool { return items[i].PID < items[j].PID })
	data, err := json.MarshalIndent(afkSuspendedFile{Items: items}, "", "  ")
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err == nil {
		_ = os.Rename(tmp, path)
	}
}

// persistAFKSuspensionState snapshots the current AFK-frozen accounting to disk.
// PIDs sitting inside an active pulse window (owned depth == 0, thread running) are
// intentionally skipped: if MEMORA dies mid-pulse those processes are already awake.
func (e *Engine) persistAFKSuspensionState() {
	e.afkMu.Lock()
	items := make([]afkSuspendedRecord, 0, len(e.afkFrozenPIDs))
	for pid, name := range e.afkFrozenPIDs {
		depth := e.afkSuspendDepth[pid]
		if depth < 1 {
			continue
		}
		items = append(items, afkSuspendedRecord{
			PID:        pid,
			Name:       name,
			Depth:      depth,
			CreateTime: e.afkFrozenCreate[pid],
		})
	}
	e.afkMu.Unlock()
	saveAFKSuspendedState(items)
}

// RecoverLeftoverAFKSuspensions restores processes still suspended by a previous
// MEMORA instance that exited without resuming them (crash, force kill, power event).
// Only the first call performs work. The process identity (PID + image name + create
// time) is verified before resuming so a recycled PID is never touched.
func (e *Engine) RecoverLeftoverAFKSuspensions() int {
	e.afkMu.Lock()
	if e.afkRecoveredOnce {
		e.afkMu.Unlock()
		return 0
	}
	e.afkRecoveredOnce = true
	e.afkMu.Unlock()

	items := loadAFKSuspendedState()
	if len(items) == 0 {
		return 0
	}
	procs, _, _ := proc.ListAll()
	byPID := make(map[uint32]proc.Info, len(procs))
	for _, p := range procs {
		byPID[p.PID] = p
	}
	resumed := 0
	var targets []journal.Target
	for _, it := range items {
		p, ok := byPID[it.PID]
		if !ok || p.PID <= 4 {
			continue
		}
		if it.CreateTime != 0 && p.CreateTime != 0 && p.CreateTime != it.CreateTime {
			continue // PID was recycled by an unrelated process
		}
		if it.Name != "" && p.Name != "" && !strings.EqualFold(p.Name, it.Name) {
			continue
		}
		_ = proc.ResumeProcessTimes(it.PID, it.Depth)
		resumed++
		targets = append(targets, journal.Target{PID: it.PID, Name: it.Name})
	}
	saveAFKSuspendedState(nil)
	if resumed > 0 {
		e.record(journal.Entry{
			Kind:    "storm_throttle",
			Action:  "afk_recover_suspended",
			Reason:  fmt.Sprintf("检测到上次运行遗留的挂起记录，已按记录深度恢复 %d 个进程并清零挂起计数", resumed),
			Targets: targets,
		})
	}
	return resumed
}

// afkResumeLocked undoes every SuspendProcess call MEMORA issued for pid and removes
// its tracking entries. Caller must hold e.afkMu.
func (e *Engine) afkResumeLocked(pid uint32) {
	depth := e.afkSuspendDepth[pid]
	if depth < 1 {
		depth = 1
	}
	delete(e.afkFrozenPIDs, pid)
	delete(e.afkParentPIDs, pid)
	delete(e.afkSuspendDepth, pid)
	delete(e.afkFrozenCreate, pid)
	_ = proc.ResumeProcessTimes(pid, depth)
}

// afkResumeForPulseLocked wakes a pulse-gated pid for the 1.2s heartbeat window.
// The tracked entry is kept so the pulse goroutine can re-suspend it afterwards.
// Caller must hold e.afkMu.
func (e *Engine) afkResumeForPulseLocked(pid uint32) {
	depth := e.afkSuspendDepth[pid]
	if depth < 1 {
		depth = 1
	}
	e.afkSuspendDepth[pid] = 0
	_ = proc.ResumeProcessTimes(pid, depth)
}

// afkReSuspendLocked puts a pulse-gated pid back to sleep, recording owned depth 1.
// Caller must hold e.afkMu.
func (e *Engine) afkReSuspendLocked(pid uint32) {
	if err := proc.SuspendProcess(pid); err == nil {
		e.afkSuspendDepth[pid] = 1
	}
}

// afkSuspendLocked suspends pid and records owned depth 1 for it. The pid must
// currently have an owned depth of 0 (fresh candidate or just resumed by a pulse).
// Caller must hold e.afkMu.
func (e *Engine) afkSuspendLocked(pid uint32, p proc.Info) error {
	if err := proc.SuspendProcess(pid); err != nil {
		return err
	}
	e.afkFrozenPIDs[pid] = p.Name
	e.afkParentPIDs[pid] = p.ParentPID
	e.afkSuspendDepth[pid] = 1
	e.afkFrozenCreate[pid] = p.CreateTime
	return nil
}

// afkDropTrackingLocked forgets a pid without touching its suspend count (used when
// the process already exited or was already resumed).
func (e *Engine) afkDropTrackingLocked(pid uint32) {
	delete(e.afkFrozenPIDs, pid)
	delete(e.afkParentPIDs, pid)
	delete(e.afkSuspendDepth, pid)
	delete(e.afkFrozenCreate, pid)
}