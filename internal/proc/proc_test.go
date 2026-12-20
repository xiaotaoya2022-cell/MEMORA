package proc

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestListAllFindsSelfAndSystem(t *testing.T) {
	procs, complete, err := ListAll()
	if err != nil {
		t.Fatalf("ListAll failed: %v", err)
	}
	if !complete {
		t.Fatalf("expected SystemProcessInformation complete=true on Windows")
	}
	if len(procs) < 10 {
		t.Fatalf("expected at least 10 processes, got %d", len(procs))
	}

	selfPID := uint32(os.Getpid())
	self, ok := Find(procs, selfPID)
	if !ok {
		t.Fatalf("current process PID %d not found in ListAll", selfPID)
	}
	if self.WorkingSet == 0 || self.Private == 0 || self.Handles == 0 {
		t.Fatalf("unexpected zero counters for self: %+v", self)
	}
	if self.PrivateWS > self.WorkingSet {
		t.Fatalf("PrivateWS (%d) should not exceed WorkingSet (%d)", self.PrivateWS, self.WorkingSet)
	}

	// Cross-check against OpenProcess + GetProcessMemoryInfo for self.
	direct, ok := read(selfPID)
	if !ok {
		t.Fatalf("direct read(%d) failed", selfPID)
	}
	if !strings.EqualFold(self.Name, direct.Name) {
		t.Fatalf("process name mismatch: %q vs %q", self.Name, direct.Name)
	}

	// System (PID 4) should also be visible via SystemProcessInformation.
	sys, ok := Find(procs, 4)
	if !ok {
		t.Fatalf("System (PID 4) not returned by ListAll")
	}
	if sys.Handles == 0 {
		t.Fatalf("expected System (PID 4) to have handles > 0")
	}
}

func TestQoSAndFamilyHelpers(t *testing.T) {
	pid := uint32(os.Getpid())
	orig, err := GetMemoryPriority(pid)
	if err != nil {
		t.Fatalf("GetMemoryPriority failed: %v", err)
	}
	if orig == 0 {
		t.Fatalf("expected non-zero original memory priority")
	}
	if err := SetMemoryPriority(pid, MemoryPriorityLow); err != nil {
		t.Fatalf("SetMemoryPriority(Low) failed: %v", err)
	}
	got, err := GetMemoryPriority(pid)
	if err != nil || got != MemoryPriorityLow {
		t.Fatalf("expected MemoryPriorityLow (%d), got %d (err=%v)", MemoryPriorityLow, got, err)
	}
	if err := SetMemoryPriority(pid, orig); err != nil {
		t.Fatalf("restore MemoryPriority failed: %v", err)
	}

	if err := SetEcoQoS(pid, true); err != nil {
		t.Fatalf("SetEcoQoS(true) failed: %v", err)
	}
	if err := SetEcoQoS(pid, false); err != nil {
		t.Fatalf("SetEcoQoS(false) failed: %v", err)
	}
	if err := SetBelowNormalPriority(pid, true); err != nil {
		t.Fatalf("SetBelowNormalPriority(true) failed: %v", err)
	}
	if err := SetBelowNormalPriority(pid, false); err != nil {
		t.Fatalf("SetBelowNormalPriority(false) failed: %v", err)
	}

	if _, err := TrimWorkingSetMeasured(pid); err != nil {
		t.Fatalf("TrimWorkingSetMeasured(self) failed: %v", err)
	}
	if !isFullscreenBusyExempt(0, "") || !isFullscreenBusyExempt(123, "wallpaper64.exe") || !isFullscreenBusyExempt(124, "explorer.exe") {
		t.Fatalf("expected desktop/wallpaper hosts to be exempt from QUNS_BUSY lock")
	}
	if isFullscreenBusyExempt(456, "cs2.exe") {
		t.Fatalf("did not expect game executable to be exempt from QUNS_BUSY")
	}

	state, _ := IsFullscreenOrBusy()
	if state == 0 {
		t.Log("SHQueryUserNotificationState returned 0 (desktop session not active or unavailable)")
	}
	_ = VisibleWindowPIDs()

	procs := []Info{
		{PID: 10, ParentPID: 4, Name: "explorer.exe"},
		{PID: 20, ParentPID: 10, Name: "steam.exe"},
		{PID: 30, ParentPID: 20, Name: "game.exe"},
		{PID: 40, ParentPID: 30, Name: "anticheat.exe"},
		{PID: 50, ParentPID: 40, Name: "crashhandler.exe"},
		{PID: 60, ParentPID: 10, Name: "background.exe"},
	}
	fam := FamilyPIDs(procs, 30)
	for _, want := range []uint32{20, 30, 40, 50} {
		if !fam[want] {
			t.Fatalf("expected PID %d inside foreground family: %+v", want, fam)
		}
	}
	if fam[10] || fam[60] {
		t.Fatalf("shell host or unrelated child should not be protected: %+v", fam)
	}
}

func TestCaptureBurstSpawners10ms(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = CaptureBurstSpawners(ctx, 150*time.Millisecond, 10*time.Millisecond, 0)
}

func TestProcessETWTracerLifecycle(t *testing.T) {
	tr := StartProcessETWTracer()
	if tr == nil {
		t.Fatalf("StartProcessETWTracer must never return nil")
	}
	defer tr.Close()
	// Works cleanly whether running elevated (Active()==true) or standard user (Active()==false).
	_ = tr.RatePerMin(time.Minute)
	_ = tr.RecentSpawners(time.Minute, 150, nil)
	tr.Close()
	if tr.Active() {
		t.Fatalf("expected tracer inactive after Close()")
	}
}

func TestForegroundHookStartStop(t *testing.T) {
	hk := StartForegroundHook(func(pid uint32) {}, func() {})
	if hk == nil {
		t.Skip("SetWinEventHook unavailable in current desktop session")
	}
	hk.Close()
	hk.Close() // idempotent
}

func TestAppRootDirAndFamilyAnalyzer(t *testing.T) {
	cases := []struct {
		exe  string
		want string
	}{
		{`C:\Windows\System32\notepad.exe`, ""},
		{`C:\Program Files\helper.exe`, ""},
		{`C:\Program Files\Tencent\Weixin\Weixin.exe`, `C:\Program Files\Tencent\Weixin`},
		{`C:\Users\demo\AppData\Local\Programs\Antigravity\resources\bin\language_server.exe`, `C:\Users\demo\AppData\Local\Programs\Antigravity`},
		{`C:\Users\demo\AppData\Local\Discord\app-1.0.9168\Discord.exe`, `C:\Users\demo\AppData\Local\Discord`},
	}
	for _, tc := range cases {
		if got := AppRootDir(tc.exe); got != tc.want {
			t.Fatalf("AppRootDir(%q) = %q, want %q", tc.exe, got, tc.want)
		}
	}

	procs := []Info{
		{PID: 10, ParentPID: 4, SessionID: 1, Name: "explorer.exe", WorkingSet: 100 << 20},
		{PID: 100, ParentPID: 10, SessionID: 1, Name: "AppA.exe", WorkingSet: 120 << 20},
		{PID: 101, ParentPID: 100, SessionID: 1, Name: "AppA1.exe", WorkingSet: 80 << 20},
		{PID: 102, ParentPID: 100, SessionID: 1, Name: "AppA2.exe", WorkingSet: 60 << 20},
		{PID: 103, ParentPID: 101, SessionID: 1, Name: "conhost.exe", WorkingSet: 10 << 20},
		{PID: 200, ParentPID: 10, SessionID: 1, Name: "AppADaemon.exe", WorkingSet: 40 << 20},
		{PID: 300, ParentPID: 10, SessionID: 1, Name: "Other.exe", WorkingSet: 200 << 20},
	}
	paths := map[uint32]string{
		10:  `C:\Windows\explorer.exe`,
		100: `D:\Apps\AppA\AppA.exe`,
		101: `D:\Apps\AppA\bin\AppA1.exe`,
		102: `D:\Apps\AppA\AppA2.exe`,
		103: `C:\Windows\System32\conhost.exe`,
		200: `D:\Apps\AppA\AppADaemon.exe`,
		300: `D:\Apps\Other\Other.exe`,
	}
	res := buildWindowPickResultWithPath(
		PickableWindow{PID: 101, Title: "AppA Window"},
		procs,
		func(pid uint32) string { return paths[pid] },
	)
	if res.RootPID != 100 || res.RootName != "AppA.exe" {
		t.Fatalf("expected root AppA.exe(100), got %s(%d)", res.RootName, res.RootPID)
	}
	if res.AppDir != `D:\Apps\AppA` {
		t.Fatalf("expected AppDir D:\\Apps\\AppA, got %q", res.AppDir)
	}
	gotNames := map[string]string{}
	for _, c := range res.Candidates {
		gotNames[c.Name] = c.Role
	}
	if gotNames["AppA1.exe"] != "target" || gotNames["AppA.exe"] != "root" || gotNames["AppA2.exe"] != "tree" || gotNames["AppADaemon.exe"] != "suite" {
		t.Fatalf("unexpected candidates: %+v", res.Candidates)
	}
	if _, bad := gotNames["explorer.exe"]; bad {
		t.Fatalf("explorer.exe must not be included in family: %+v", res.Candidates)
	}
	if _, bad := gotNames["conhost.exe"]; bad {
		t.Fatalf("conhost.exe must be filtered out: %+v", res.Candidates)
	}
	if _, bad := gotNames["Other.exe"]; bad {
		t.Fatalf("Other.exe must not be included: %+v", res.Candidates)
	}
}
