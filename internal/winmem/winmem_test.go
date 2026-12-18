package winmem

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCollectAndKernelDiagnostics(t *testing.T) {
	snap, err := Collect()
	if err != nil {
		t.Fatalf("Collect failed: %v", err)
	}
	if snap.TotalPhys == 0 || snap.PageSize == 0 || snap.Commit == 0 {
		t.Fatalf("unexpected zero fields in snapshot: %+v", snap)
	}

	tags, err := ReadPoolTags()
	if err != nil {
		t.Fatalf("ReadPoolTags failed: %v", err)
	}
	if len(tags) < 50 {
		t.Fatalf("expected many pool tags, got %d", len(tags))
	}
	foundProc := false
	for _, pt := range tags {
		if pt.Tag == "Proc" {
			foundProc = true
			break
		}
	}
	if !foundProc {
		t.Fatalf("expected 'Proc' tag in ReadPoolTags")
	}

	objs, err := ReadObjectTypes()
	if err != nil {
		t.Fatalf("ReadObjectTypes failed: %v", err)
	}
	foundProcObj := false
	for _, o := range objs {
		if o.Name == "Process" && o.Objects > 0 {
			foundProcObj = true
			break
		}
	}
	if !foundProcObj {
		t.Fatalf("expected 'Process' object type with Objects > 0")
	}

	drivers, err := ListDrivers()
	if err != nil {
		t.Fatalf("ListDrivers failed: %v", err)
	}
	if len(drivers) < 10 {
		t.Fatalf("expected loaded drivers, got %d", len(drivers))
	}

	extras := ReadSystemExtras(snap.PageSize)
	if extras.HasNUMA && len(extras.NUMANodes) == 0 {
		t.Fatalf("HasNUMA is true but NUMANodes empty")
	}
}

func TestMatchPoolTagsToDrivers(t *testing.T) {
	tmp := t.TempDir()
	fwdPath := filepath.Join(tmp, "drv_fwd.sys")
	revPath := filepath.Join(tmp, "drv_rev.sys")
	// Forward ASCII "AbcD", little-endian immediate of 'XyzW' -> "WzyX"
	if err := os.WriteFile(fwdPath, []byte("xxAbcDyy"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(revPath, []byte("12WzyX34"), 0o644); err != nil {
		t.Fatal(err)
	}

	hits := MatchPoolTagsToDrivers(
		[]string{"AbcD", "XyzW", "None"},
		[]DriverModule{
			{Name: "drv_fwd.sys", Path: fwdPath},
			{Name: "drv_rev.sys", Path: revPath},
			{Name: "ntoskrnl.exe", Path: fwdPath}, // core image skipped
		},
	)
	if len(hits["AbcD"]) != 1 || hits["AbcD"][0] != "drv_fwd.sys" {
		t.Fatalf("unexpected hit for AbcD: %+v", hits["AbcD"])
	}
	if len(hits["XyzW"]) != 1 || hits["XyzW"][0] != "drv_rev.sys" {
		t.Fatalf("unexpected hit for XyzW: %+v", hits["XyzW"])
	}
	if len(hits["None"]) != 0 {
		t.Fatalf("expected no hits for None, got %+v", hits["None"])
	}
}

func TestClassifyHookDriver(t *testing.T) {
	cat, risk := classifyHookDriver("sysdiag.sys", "Beijing Huorong Network Technology Co., Ltd.", []string{"PsSetCreateProcessNotifyRoutine", "PsLookupProcessByProcessId"})
	if cat != "security_hook" || risk != "high" {
		t.Fatalf("sysdiag.sys = (%s, %s), want (security_hook, high)", cat, risk)
	}
	cat, risk = classifyHookDriver("VBoxSup.sys", "Oracle and/or its affiliates", []string{"PsSetCreateProcessNotifyRoutine", "ObRegisterCallbacks"})
	if cat != "vm_hook" || risk != "high" {
		t.Fatalf("VBoxSup.sys = (%s, %s), want (vm_hook, high)", cat, risk)
	}
	cat, risk = classifyHookDriver("nfwfp.sys", "Windows (R) Win 7 DDK provider", []string{"PsLookupProcessByProcessId"})
	if cat != "wfp_hook" || risk != "medium" {
		t.Fatalf("nfwfp.sys = (%s, %s), want (wfp_hook, medium)", cat, risk)
	}
	cat, risk = classifyHookDriver("nvlddmkm.sys", "NVIDIA Corporation", []string{"PsSetCreateProcessNotifyRoutine"})
	if cat != "gpu_driver" || risk != "low" {
		t.Fatalf("nvlddmkm.sys = (%s, %s), want (gpu_driver, low)", cat, risk)
	}
}

func encodeUTF16LE(s string) []byte {
	out := make([]byte, len(s)*2)
	for i := 0; i < len(s); i++ {
		out[i*2] = s[i]
		out[i*2+1] = 0
	}
	return out
}

func TestInspectDriverProcessHooksUTF16AndObRef(t *testing.T) {
	tmp := t.TempDir()

	// 1. UTF-16LE dynamic API strings (MmGetSystemRoutineAddress UNICODE_STRING literals).
	utf16Path := filepath.Join(tmp, "dyn_utf16.sys")
	var buf []byte
	buf = append(buf, []byte("PADDING")...)
	buf = append(buf, encodeUTF16LE("PsSetCreateProcessNotifyRoutineEx")...)
	buf = append(buf, 0, 0)
	buf = append(buf, encodeUTF16LE("PsLookupProcessByProcessId")...)
	if err := os.WriteFile(utf16Path, buf, 0o644); err != nil {
		t.Fatal(err)
	}
	hooks := inspectDriverProcessHooks(utf16Path)
	if len(hooks) != 2 || hooks[0] != "PsSetCreateProcessNotifyRoutine" || hooks[1] != "PsLookupProcessByProcessId" {
		t.Fatalf("utf16 dynamic scan got %+v, want [PsSetCreateProcessNotifyRoutine PsLookupProcessByProcessId]", hooks)
	}

	// 2. ObReferenceObjectByHandleWithTag + PsProcessType must be detected and classified as medium.
	obRefPath := filepath.Join(tmp, "obref_proc.sys")
	var obBuf []byte
	obBuf = append(obBuf, encodeUTF16LE("ObReferenceObjectByHandleWithTag")...)
	obBuf = append(obBuf, 0, 0)
	obBuf = append(obBuf, []byte("PsProcessType")...)
	if err := os.WriteFile(obRefPath, obBuf, 0o644); err != nil {
		t.Fatal(err)
	}
	hooks = inspectDriverProcessHooks(obRefPath)
	if len(hooks) != 2 || hooks[0] != "ObReferenceObjectByHandle" || hooks[1] != "PsProcessType" {
		t.Fatalf("obref+PsProcessType got %+v, want [ObReferenceObjectByHandle PsProcessType]", hooks)
	}
	if _, risk := classifyHookDriver("custom.sys", "Acme", hooks); risk != "medium" {
		t.Fatalf("expected medium risk for ObReferenceObjectByHandle+PsProcessType, got %q", risk)
	}

	// 3. Standalone ObReferenceObjectByHandle WITHOUT PsProcessType must NOT be flagged.
	benignPath := filepath.Join(tmp, "benign_event.sys")
	if err := os.WriteFile(benignPath, []byte("ObReferenceObjectByHandle ExEventObjectType"), 0o644); err != nil {
		t.Fatal(err)
	}
	if hooks := inspectDriverProcessHooks(benignPath); len(hooks) != 0 {
		t.Fatalf("expected nil for standalone ObReferenceObjectByHandle without PsProcessType, got %+v", hooks)
	}

	// 4. PsLookupProcessThreadByCid must be detected and classified as medium.
	cidPath := filepath.Join(tmp, "cid_lookup.sys")
	if err := os.WriteFile(cidPath, encodeUTF16LE("PsLookupProcessThreadByCid"), 0o644); err != nil {
		t.Fatal(err)
	}
	hooks = inspectDriverProcessHooks(cidPath)
	if len(hooks) != 1 || hooks[0] != "PsLookupProcessThreadByCid" {
		t.Fatalf("cid lookup got %+v, want [PsLookupProcessThreadByCid]", hooks)
	}
	if _, risk := classifyHookDriver("helper.sys", "Acme", hooks); risk != "medium" {
		t.Fatalf("expected medium risk for PsLookupProcessThreadByCid, got %q", risk)
	}
}
