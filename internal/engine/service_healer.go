package engine

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"memora/internal/journal"
	"memora/internal/proc"
	"memora/internal/winmem"
)

// stepAutonomousServiceHealer implements a zero-touch circuit breaker for known leaky
// third-party background daemon services (strictly whitelisted: ESurfingSvr >= 15k handles,
// LenovoSmartService >= 8k handles). It only triggers when the user has been idle >= 2 minutes
// and not in fullscreen, with a 4-hour per-service cooldown, and never touches OS core services.
func (e *Engine) stepAutonomousServiceHealer(s Sample, canAct, fullscreenQuiet bool) {
	if !canAct || fullscreenQuiet || !winmem.IsAdmin() {
		return
	}
	if proc.UserIdleDuration() < 2*time.Minute {
		return
	}

	type healCandidate struct {
		svcName string
		proc    proc.Info
	}
	var target *healCandidate
	for _, p := range s.Procs {
		low := strings.ToLower(strings.TrimSpace(p.Name))
		switch low {
		case "esurfingsvr.exe":
			if p.Handles >= 15000 {
				target = &healCandidate{svcName: "ESurfingSvr", proc: p}
			}
		case "lenovosmartservice.exe":
			if p.Handles >= 8000 {
				target = &healCandidate{svcName: "LenovoSmartService", proc: p}
			}
		}
		if target != nil {
			break
		}
	}
	if target == nil {
		return
	}

	e.svcHealMu.Lock()
	if e.svcHealInFlight {
		e.svcHealMu.Unlock()
		return
	}
	if last, ok := e.lastServiceHealAt[target.svcName]; ok && time.Since(last) < 4*time.Hour {
		e.svcHealMu.Unlock()
		return
	}
	e.svcHealInFlight = true
	e.lastServiceHealAt[target.svcName] = time.Now()
	e.svcHealMu.Unlock()

	go func(c healCandidate) {
		defer func() {
			e.svcHealMu.Lock()
			e.svcHealInFlight = false
			e.svcHealMu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		stopCmd := exec.CommandContext(ctx, "sc.exe", "stop", c.svcName)
		stopCmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
		_ = stopCmd.Run()

		time.Sleep(1500 * time.Millisecond)

		startCmd := exec.CommandContext(ctx, "sc.exe", "start", c.svcName)
		startCmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
		err := startCmd.Run()

		resStr := "ok"
		if err != nil {
			resStr = "partial"
		}
		e.record(journal.Entry{
			Kind:   "action",
			Action: "auto_heal_service",
			Reason: fmt.Sprintf("全自动高句柄熔断自愈：检测到第三方后台服务 %s(%d) 句柄泄漏达 %d 个，已在用户闲置期间静默重启归零", c.svcName, c.proc.PID, c.proc.Handles),
			Targets: []journal.Target{{
				PID:          c.proc.PID,
				Name:         c.proc.Name,
				WorkingSetMB: float64(c.proc.WorkingSet) / (1 << 20),
			}},
			Result: resStr,
		})
	}(*target)
}

// RestartExplorer gracefully restarts Windows Explorer (explorer.exe) to reclaim long-uptime
// Shell private commit / handle leaks without closing any open application windows.
func RestartExplorer(ctx context.Context) (string, error) {
	const script = `
$ErrorActionPreference = 'Continue'
$before = Get-Process -Name explorer -ErrorAction SilentlyContinue
$beforeMB = 0; $beforeH = 0
if ($before) {
  $beforeMB = [math]::Round((($before | Measure-Object -Property PrivateMemorySize64 -Sum).Sum) / 1MB, 0)
  $beforeH = ($before | Measure-Object -Property Handles -Sum).Sum
}
Stop-Process -Name explorer -Force -ErrorAction SilentlyContinue
Start-Sleep -Milliseconds 600
$alive = Get-Process -Name explorer -ErrorAction SilentlyContinue
if (-not $alive) {
  Start-Process -FilePath 'explorer.exe'
  Start-Sleep -Milliseconds 800
}
$after = Get-Process -Name explorer -ErrorAction SilentlyContinue
$afterMB = 0; $afterH = 0
if ($after) {
  $afterMB = [math]::Round((($after | Measure-Object -Property PrivateMemorySize64 -Sum).Sum) / 1MB, 0)
  $afterH = ($after | Measure-Object -Property Handles -Sum).Sum
}
Write-Output ("已无损重启资源管理器 explorer.exe：私有提交 " + $beforeMB + " MB -> " + $afterMB + " MB，句柄 " + $beforeH + " -> " + $afterH)
`
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000,
	}
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}
