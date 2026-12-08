package engine

import (
	"fmt"
	"os"
	"sort"

	"memora/internal/proc"
	"memora/internal/winmem"
)

// MemoryBreakdown decomposes TotalPhys into non-overlapping buckets summing to TotalPhys.
type MemoryBreakdown struct {
	TotalBytes        uint64   `json:"total_bytes"`
	InUseBytes        uint64   `json:"in_use_bytes"`
	AvailBytes        uint64   `json:"avail_bytes"`
	AppPrivateWSBytes uint64   `json:"app_private_ws_bytes"`
	ActiveAppWSBytes  uint64   `json:"active_app_ws_bytes"`
	IdleAppWSBytes    uint64   `json:"idle_app_ws_bytes"`
	VidBytes          uint64   `json:"vid_bytes"`
	ZombieLeakBytes   uint64   `json:"zombie_leak_bytes"`
	KernelDriverBytes uint64   `json:"kernel_driver_bytes"`
	Slot2Mode         string   `json:"slot2_mode"` // "vid" | "idle_bg"
	TopIdleApps       []string `json:"top_idle_apps,omitempty"`
}

// ComputeBreakdown partitions physical RAM into mutually exclusive buckets.
func ComputeBreakdown(snap winmem.Snapshot, privWS uint64, deep DeepDiagnosis) MemoryBreakdown {
	total := snap.TotalPhys
	avail := snap.AvailPhys
	if avail > total {
		avail = total
	}
	inUse := total - avail

	apps := privWS
	if apps > inUse {
		apps = inUse
	}
	rem := inUse - apps

	vid := deep.Extras.VidBytes
	if vid > rem {
		vid = rem
	}
	rem -= vid

	kernelTotal := snap.KernelTotal
	var zombie, kernel uint64
	if rem > kernelTotal {
		// Isolate dark physical RAM locked by dead Ring-0 EPROCESS stubs:
		// subtract real SharedWSBytes (mapped DLLs/code) from (rem - kernelTotal),
		// bounded smoothly by a physical upper ceiling of 145 KB per excess object
		// (matching empirical PFN/PageDirectory/Token/KernelStack footprint across
		// 10k..250k+ zombie regimes without arbitrary mid-range discontinuities).
		unaccountedInUse := rem - kernelTotal
		if deep.Leak.Suspected {
			var excessObjs int64
			if deep.Leak.ProcessObjects > 0 {
				excessObjs = int64(deep.Leak.ProcessObjects) - int64(deep.Leak.ActiveProcesses)
				if excessObjs < 0 {
					excessObjs = 0
				}
			}
			if deep.SharedWSBytes > 0 {
				effShared := deep.SharedWSBytes
				if effShared > 6<<30 {
					effShared = 6 << 30
				}
				var darkInUse uint64
				if rem > kernelTotal+effShared {
					darkInUse = rem - kernelTotal - effShared
				}
				if deep.Leak.ProcessObjects > 0 && excessObjs > 0 {
					estMaxDark := uint64(excessObjs) * 145 * 1024
					if darkInUse > estMaxDark {
						darkInUse = estMaxDark
					}
				}
				unaccountedInUse = darkInUse
			} else if deep.Leak.ProcessObjects > 0 {
				estUnaccounted := uint64(excessObjs) * 4 * 1024
				if unaccountedInUse > estUnaccounted {
					unaccountedInUse = estUnaccounted
				}
			}
			leakPool := deep.Leak.RelatedPoolByte
			if leakPool > kernelTotal {
				leakPool = kernelTotal
			}
			zombie = leakPool + unaccountedInUse
			if zombie > rem {
				zombie = rem
			}
			kernel = rem - zombie
		} else {
			kernel = rem
		}
	} else {
		if deep.Leak.Suspected {
			leakPool := deep.Leak.RelatedPoolByte
			if leakPool > rem {
				leakPool = rem
			}
			zombie = leakPool
			kernel = rem - zombie
		} else {
			kernel = rem
		}
	}

	slot2Mode := "idle_bg"
	if vid >= 64<<20 {
		slot2Mode = "vid"
	}

	return MemoryBreakdown{
		TotalBytes:        total,
		InUseBytes:        inUse,
		AvailBytes:        avail,
		AppPrivateWSBytes: apps,
		ActiveAppWSBytes:  apps,
		IdleAppWSBytes:    0,
		VidBytes:          vid,
		ZombieLeakBytes:   zombie,
		KernelDriverBytes: kernel,
		Slot2Mode:         slot2Mode,
	}
}

// ComputeAdaptiveBreakdown enriches ComputeBreakdown with workload-aware Slot 2 partitioning:
// when WSL2/Hyper-V Vid locks >= 64 MB, Slot 2 surfaces virtualization lock pages; otherwise
// Slot 2 automatically adapts to show idle non-foreground background PrivateWS so all 5 cards
// remain high-signal on standard gaming/office/creative Windows machines.
func (e *Engine) ComputeAdaptiveBreakdown(snap winmem.Snapshot, privWS uint64, procs []proc.Info, deep DeepDiagnosis) MemoryBreakdown {
	bd := ComputeBreakdown(snap, privWS, deep)
	if bd.Slot2Mode == "vid" || len(procs) == 0 || bd.AppPrivateWSBytes == 0 {
		return bd
	}

	fgPID := proc.ForegroundPID()
	family := proc.FamilyPIDs(procs, fgPID)
	selfPID := uint32(os.Getpid())

	var idleSum uint64
	idleByName := make(map[string]uint64, 32)
	for _, p := range procs {
		if p.SessionID == 0 || p.PID <= 4 || p.PID == selfPID || family[p.PID] || e.isProtected(p.Name) {
			continue
		}
		if e.lastCPUPct[p.PID] >= 2.5 {
			continue
		}
		idleSum += p.PrivateWS
		if p.PrivateWS >= 16<<20 && p.Name != "" {
			idleByName[p.Name] += p.PrivateWS
		}
	}
	if idleSum > bd.AppPrivateWSBytes {
		idleSum = bd.AppPrivateWSBytes
	}
	bd.IdleAppWSBytes = idleSum
	bd.ActiveAppWSBytes = bd.AppPrivateWSBytes - idleSum

	if len(idleByName) > 0 {
		type kv struct {
			name string
			ws   uint64
		}
		ranked := make([]kv, 0, len(idleByName))
		for k, v := range idleByName {
			ranked = append(ranked, kv{name: k, ws: v})
		}
		sort.Slice(ranked, func(i, j int) bool { return ranked[i].ws > ranked[j].ws })
		limit := 3
		if len(ranked) < limit {
			limit = len(ranked)
		}
		top := make([]string, 0, limit)
		for i := 0; i < limit; i++ {
			gb := float64(ranked[i].ws) / (1 << 30)
			if gb >= 0.1 {
				top = append(top, fmt.Sprintf("%s (%.1f GB)", ranked[i].name, gb))
			} else {
				top = append(top, fmt.Sprintf("%s (%.0f MB)", ranked[i].name, float64(ranked[i].ws)/(1<<20)))
			}
		}
		bd.TopIdleApps = top
	}
	return bd
}
