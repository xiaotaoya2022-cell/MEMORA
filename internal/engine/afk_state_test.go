package engine

import (
	"os"
	"testing"

	"memora/internal/config"
)

func TestGeminiFamilyNeverSuspendedByAFK(t *testing.T) {
	for _, name := range []string{"Gemini.exe", "geminiconnector.exe", "GeminiAppLauncher.exe"} {
		if !isAFKNeverSuspend(name) {
			t.Fatalf("expected %s to be blocked by isAFKNeverSuspend", name)
		}
	}
}

func TestAFKResumeClearsAllSuspendAccounting(t *testing.T) {
	eng := New(config.Default(), nil)
	const pid = uint32(999991)
	eng.afkFrozenPIDs[pid] = "fake-app.exe"
	eng.afkParentPIDs[pid] = 123
	eng.afkSuspendDepth[pid] = 3
	eng.afkFrozenCreate[pid] = 42

	eng.afkMu.Lock()
	eng.afkResumeLocked(pid)
	eng.afkMu.Unlock()

	for name, m := range map[string]map[uint32]bool{
		"frozen":  pidIn(eng.afkFrozenPIDs),
		"parents": pidIn(eng.afkParentPIDs),
		"depth":   pidIn(eng.afkSuspendDepth),
		"create":  pidIn(eng.afkFrozenCreate),
	} {
		if m[pid] {
			t.Fatalf("expected %s map entry to be removed after afkResumeLocked", name)
		}
	}
}

func pidIn[V any](m map[uint32]V) map[uint32]bool {
	out := make(map[uint32]bool, len(m))
	for k := range m {
		out[k] = true
	}
	return out
}

func TestPersistAndRecoverLeftoverAFKSuspensions(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("LOCALAPPDATA", tmp)

	myPID := uint32(os.Getpid())
	// A stale record for a non-existent PID (skipped) plus a record for our own live
	// PID with a matching identity (CreateTime unknown so only the name is checked).
	saveAFKSuspendedState([]afkSuspendedRecord{
		{PID: 999992, Name: "gone.exe", Depth: 2, CreateTime: 12345},
		{PID: myPID, Name: "", Depth: 2, CreateTime: 0},
	})
	if _, err := os.Stat(afkSuspendedStatePath()); err != nil {
		t.Fatalf("expected state file to exist: %v", err)
	}

	eng := New(config.Default(), nil)
	if got := eng.RecoverLeftoverAFKSuspensions(); got != 1 {
		t.Fatalf("expected exactly 1 leftover process resumed, got %d", got)
	}
	if _, err := os.Stat(afkSuspendedStatePath()); !os.IsNotExist(err) {
		t.Fatalf("expected state file to be removed after recovery, err=%v", err)
	}
	if got := eng.RecoverLeftoverAFKSuspensions(); got != 0 {
		t.Fatalf("expected recovery to run only once, got %d on second call", got)
	}
}

func TestReloadConfigFromDiskReleasesNewlyWhitelisted(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("LOCALAPPDATA", tmp)

	cfg := config.Default()
	cfg.Mode = "guard"
	if err := config.Save(cfg); err != nil {
		t.Fatalf("save initial config: %v", err)
	}
	eng := New(cfg, nil)

	// Fake a soft-managed and an AFK-frozen Gemini process.
	eng.softState[4242] = softControl{Name: "Gemini.exe"}
	eng.afkFrozenPIDs[4343] = "Gemini.exe"
	eng.afkSuspendDepth[4343] = 2

	next := cfg
	next.Mode = "observe"
	next.Whitelist = []string{"gemini.exe"}
	if err := config.Save(next); err != nil {
		t.Fatalf("save modified config: %v", err)
	}

	if !eng.ReloadConfigFromDisk() {
		t.Fatalf("expected ReloadConfigFromDisk to detect the external change")
	}
	if eng.Mode() != "observe" {
		t.Fatalf("expected mode observe after reload, got %q", eng.Mode())
	}
	if len(eng.cfg.Whitelist) != 1 || eng.cfg.Whitelist[0] != "gemini.exe" {
		t.Fatalf("expected whitelist to contain gemini.exe, got %v", eng.cfg.Whitelist)
	}
	if _, still := eng.softState[4242]; still {
		t.Fatalf("soft-managed gemini.exe should be released after whitelist reload")
	}
	if _, still := eng.afkFrozenPIDs[4343]; still {
		t.Fatalf("afk-frozen gemini.exe should be released after whitelist reload")
	}
	if eng.ReloadConfigFromDisk() {
		t.Fatalf("second reload without file change must be a no-op")
	}
}