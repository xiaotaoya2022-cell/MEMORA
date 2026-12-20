package proc

import (
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

const (
	dwmwaExtendedFrameBounds = 9
	dwmwaCloaked             = 14
	maxExePathCacheEntries   = 512

	gwlExStyle      = ^uintptr(19) // -20 (GWL_EXSTYLE)
	wsExTransparent = 0x00000020
	wsExLayered     = 0x00080000
	lwaAlpha        = 0x00000002
)

var (
	pickerDwmapi = syscall.NewLazyDLL("dwmapi.dll")

	pkProcEnumWindows      = user32.NewProc("EnumWindows")
	pkProcEnumChildWindows = user32.NewProc("EnumChildWindows")
	pkProcIsWindowVisible  = user32.NewProc("IsWindowVisible")
	pkProcIsIconic         = user32.NewProc("IsIconic")
	pkProcGetWindowRect    = user32.NewProc("GetWindowRect")
	pkProcGetWindowTextW   = user32.NewProc("GetWindowTextW")
	pkProcGetClassNameW    = user32.NewProc("GetClassNameW")
	pkProcGetWindowLongPtrW = user32.NewProc("GetWindowLongPtrW")
	pkProcGetLayeredWinAttr = user32.NewProc("GetLayeredWindowAttributes")
	pkProcDwmGetWinAttr     = pickerDwmapi.NewProc("DwmGetWindowAttribute")

	exePathMu    sync.Mutex
	exePathCache = map[uint32]string{}

	pkEnumMu      sync.Mutex
	pkEnumList    []PickableWindow
	pkEnumExclude uint32
	pkEnumNames   map[uint32]string
	pkEnumWinCB   = syscall.NewCallback(enumPickableWindowCB)

	pkChildTargetPID uint32
	pkChildFramePID  uint32
	pkChildCB        = syscall.NewCallback(enumUWPChildCB)
)

type pkWinRect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

// PickableWindow describes one visible, non-cloaked top-level desktop window in Z-order.
type PickableWindow struct {
	HWND      uintptr `json:"hwnd"`
	PID       uint32  `json:"pid"`
	Title     string  `json:"title"`
	ClassName string  `json:"class_name"`
	Left      int32   `json:"left"`
	Top       int32   `json:"top"`
	Right     int32   `json:"right"`
	Bottom    int32   `json:"bottom"`
}

// PickCandidate represents one grouped process name in a window's family/suite.
type PickCandidate struct {
	PID           uint32  `json:"pid"`
	Name          string  `json:"name"`
	ExePath       string  `json:"exe_path,omitempty"`
	WorkingSetMB  float64 `json:"working_set_mb"`
	InstanceCount int     `json:"instance_count"`
	Role          string  `json:"role"` // "target" | "root" | "tree" | "suite"
	Selected      bool    `json:"selected"`
}

// WindowPickResult holds the picked target window and its three-layer family candidates.
type WindowPickResult struct {
	TargetPID          uint32          `json:"target_pid"`
	TargetName         string          `json:"target_name"`
	WindowTitle        string          `json:"window_title"`
	ExePath            string          `json:"exe_path,omitempty"`
	AppDir             string          `json:"app_dir,omitempty"`
	RootPID            uint32          `json:"root_pid"`
	RootName           string          `json:"root_name"`
	TargetWSMB         float64         `json:"target_ws_mb"`
	IsSystemCore       bool            `json:"is_system_core"`
	AlreadyWhitelisted bool            `json:"already_whitelisted"`
	CurrentlyManaged   bool            `json:"currently_managed"`
	Candidates         []PickCandidate `json:"candidates"`
}

// ProcessExePath returns the full executable image path for pid using a bounded cache.
func ProcessExePath(pid uint32) string {
	if pid <= 4 {
		return ""
	}
	exePathMu.Lock()
	if p, ok := exePathCache[pid]; ok {
		exePathMu.Unlock()
		return p
	}
	exePathMu.Unlock()

	h, _, _ := procOpenProcess.Call(uintptr(processQueryLimitedInformation), 0, uintptr(pid))
	if h == 0 {
		return ""
	}
	defer procCloseHandle.Call(h)

	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	r, _, _ := procQueryFullProcessImageName.Call(
		h,
		0,
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
	)
	if r == 0 || size == 0 {
		return ""
	}
	path := syscall.UTF16ToString(buf[:size])

	exePathMu.Lock()
	if len(exePathCache) >= maxExePathCacheEntries {
		exePathCache = map[uint32]string{}
	}
	exePathCache[pid] = path
	exePathMu.Unlock()
	return path
}

// ClearProcessExePathCache frees cached PID->image path entries.
func ClearProcessExePathCache() {
	exePathMu.Lock()
	exePathCache = map[uint32]string{}
	exePathMu.Unlock()
}

func isGenericOrSharedRoot(dir string) bool {
	clean := strings.TrimRight(filepath.Clean(dir), `\/`)
	if clean == "" || len(clean) <= 3 {
		return true
	}
	low := strings.ToLower(clean)
	base := strings.ToLower(filepath.Base(clean))
	switch base {
	case "windows", "system32", "syswow64", "winsxs", "program files", "program files (x86)",
		"programdata", "users", "appdata", "local", "roaming", "programs", "temp", "tmp",
		"common files", "windowsapps", "systemapps", "public", "desktop", "downloads",
		"documents", "microsoft", "tencent", "google", "adobe", "jetbrains":
		return true
	}
	// Reject direct drive roots like "c:" or "c:\".
	if strings.HasSuffix(low, ":") {
		return true
	}
	return false
}

func isNestedAppSubdir(base string) bool {
	low := strings.ToLower(strings.TrimSpace(base))
	switch low {
	case "bin", "resources", "app", "application", "x64", "x86", "win64", "win32",
		"radium", "core", "runtime", "versions", "lib", "libs", "helpers", "plugin", "plugins":
		return true
	}
	if strings.HasPrefix(low, "app-") && len(low) > 4 {
		return true
	}
	if len(low) >= 2 && low[0] == 'v' && low[1] >= '0' && low[1] <= '9' {
		return true
	}
	allDigitsDots := len(low) > 0
	hasDigit := false
	for i := 0; i < len(low); i++ {
		c := low[i]
		if c >= '0' && c <= '9' {
			hasDigit = true
		} else if c != '.' && c != '_' && c != '-' {
			allDigitsDots = false
			break
		}
	}
	return allDigitsDots && hasDigit
}

// AppRootDir derives a dedicated application installation root directory from exePath,
// returning "" if the executable lives directly inside a shared OS or vendor root.
func AppRootDir(exePath string) string {
	clean := strings.TrimSpace(exePath)
	if clean == "" {
		return ""
	}
	dir := strings.TrimRight(filepath.Clean(filepath.Dir(clean)), `\/`)
	if dir == "" || isGenericOrSharedRoot(dir) {
		return ""
	}
	// Reject executables directly under Windows system tree.
	lowDir := strings.ToLower(dir)
	if strings.Contains(lowDir, `\windows\system32`) || strings.Contains(lowDir, `\windows\syswow64`) || strings.HasSuffix(lowDir, `\windows`) {
		return ""
	}
	// Step up out of inner bin/resources/version folders while staying below shared roots.
	for step := 0; step < 3; step++ {
		base := filepath.Base(dir)
		if !isNestedAppSubdir(base) {
			break
		}
		parent := strings.TrimRight(filepath.Clean(filepath.Dir(dir)), `\/`)
		if parent == "" || parent == dir || isGenericOrSharedRoot(parent) {
			break
		}
		dir = parent
	}
	if isGenericOrSharedRoot(dir) {
		return ""
	}
	return dir
}

// SnapshotPickableWindows enumerates visible, non-cloaked top-level desktop windows
// in Z-order (topmost first), excluding excludePID, taskbar chrome, and wallpaper hosts.
func SnapshotPickableWindows(excludePID uint32) []PickableWindow {
	procs, _, _ := ListAll()
	names := make(map[uint32]string, len(procs))
	for _, p := range procs {
		names[p.PID] = p.Name
	}

	pkEnumMu.Lock()
	defer pkEnumMu.Unlock()
	pkEnumList = nil
	pkEnumExclude = excludePID
	pkEnumNames = names

	_, _, _ = pkProcEnumWindows.Call(pkEnumWinCB, 0)
	out := pkEnumList
	pkEnumList = nil
	pkEnumNames = nil
	return out
}

func enumPickableWindowCB(hwnd uintptr, lparam uintptr) uintptr {
	vis, _, _ := pkProcIsWindowVisible.Call(hwnd)
	if vis == 0 {
		return 1
	}
	iconic, _, _ := pkProcIsIconic.Call(hwnd)
	if iconic != 0 {
		return 1
	}
	var pid uint32
	_, _, _ = procGetWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 || pid == pkEnumExclude {
		return 1
	}

	// Skip click-through overlays (WS_EX_TRANSPARENT) and completely invisible alpha=0 ghost windows.
	if pkProcGetWindowLongPtrW.Find() == nil {
		exStyle, _, _ := pkProcGetWindowLongPtrW.Call(hwnd, gwlExStyle)
		if (exStyle & wsExTransparent) != 0 {
			return 1
		}
		if (exStyle&wsExLayered) != 0 && pkProcGetLayeredWinAttr.Find() == nil {
			var crKey uint32
			var bAlpha byte
			var dwFlags uint32
			if ok, _, _ := pkProcGetLayeredWinAttr.Call(
				hwnd,
				uintptr(unsafe.Pointer(&crKey)),
				uintptr(unsafe.Pointer(&bAlpha)),
				uintptr(unsafe.Pointer(&dwFlags)),
			); ok != 0 && (dwFlags&lwaAlpha) != 0 && bAlpha == 0 {
				return 1
			}
		}
	}

	// Skip DWM-cloaked windows (other virtual desktops or suspended UWP apps).
	if pkProcDwmGetWinAttr.Find() == nil {
		var cloaked uint32
		hr, _, _ := pkProcDwmGetWinAttr.Call(
			hwnd,
			dwmwaCloaked,
			uintptr(unsafe.Pointer(&cloaked)),
			unsafe.Sizeof(cloaked),
		)
		if int32(hr) >= 0 && cloaked != 0 {
			return 1
		}
	}

	cls := readWindowClass(hwnd)
	switch cls {
	case "Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd", "Button", "NotifyIconOverflowWindow":
		return 1
	}

	var rc pkWinRect
	gotRect := false
	if pkProcDwmGetWinAttr.Find() == nil {
		hr, _, _ := pkProcDwmGetWinAttr.Call(
			hwnd,
			dwmwaExtendedFrameBounds,
			uintptr(unsafe.Pointer(&rc)),
			unsafe.Sizeof(rc),
		)
		if int32(hr) >= 0 {
			gotRect = true
		}
	}
	if !gotRect {
		if ok, _, _ := pkProcGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rc))); ok == 0 {
			return 1
		}
	}
	if rc.Right-rc.Left < 24 || rc.Bottom-rc.Top < 24 {
		return 1
	}

	// Penetrate UWP / WinUI ApplicationFrameHost.exe to retrieve the real app PID.
	if strings.EqualFold(pkEnumNames[pid], "ApplicationFrameHost.exe") {
		if realPID := resolveUWPChildPID(hwnd, pid); realPID != 0 && realPID != pkEnumExclude {
			pid = realPID
		}
	}

	pkEnumList = append(pkEnumList, PickableWindow{
		HWND:      hwnd,
		PID:       pid,
		Title:     readWindowTitle(hwnd),
		ClassName: cls,
		Left:      rc.Left,
		Top:       rc.Top,
		Right:     rc.Right,
		Bottom:    rc.Bottom,
	})
	return 1
}

func resolveUWPChildPID(frameHWND uintptr, framePID uint32) uint32 {
	pkChildTargetPID = 0
	pkChildFramePID = framePID
	_, _, _ = pkProcEnumChildWindows.Call(frameHWND, pkChildCB, 0)
	return pkChildTargetPID
}

func enumUWPChildCB(hwnd uintptr, lparam uintptr) uintptr {
	var pid uint32
	_, _, _ = procGetWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid != 0 && pid != pkChildFramePID {
		pkChildTargetPID = pid
		return 0
	}
	return 1
}

func readWindowTitle(hwnd uintptr) string {
	buf := make([]uint16, 256)
	n, _, _ := pkProcGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return strings.TrimSpace(syscall.UTF16ToString(buf[:n]))
}

func readWindowClass(hwnd uintptr) string {
	buf := make([]uint16, 128)
	n, _, _ := pkProcGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return strings.TrimSpace(syscall.UTF16ToString(buf[:n]))
}

func isGenericSuiteTool(name string) bool {
	low := strings.ToLower(strings.TrimSpace(name))
	if IsShellOrSystemHost(low) {
		return true
	}
	switch low {
	case "git.exe", "node.exe", "npm.exe", "pnpm.exe", "python.exe", "pythonw.exe",
		"rg.exe", "fd.exe", "bash.exe", "sh.exe", "ssh.exe", "curl.exe", "go.exe":
		return true
	default:
		return false
	}
}

func shouldDefaultUnchecked(name string) bool {
	low := strings.ToLower(strings.TrimSpace(name))
	return strings.Contains(low, "crashpad") || strings.Contains(low, "_update") || strings.HasSuffix(low, "updater.exe")
}

// BuildWindowPickResult analyzes a picked window's bounded process tree and
// same-install-directory application suite, returning deduplicated candidates.
func BuildWindowPickResult(win PickableWindow, procs []Info) WindowPickResult {
	return buildWindowPickResultWithPath(win, procs, ProcessExePath)
}

func buildWindowPickResultWithPath(win PickableWindow, procs []Info, pathFn func(uint32) string) WindowPickResult {
	byPID := make(map[uint32]Info, len(procs))
	children := make(map[uint32][]uint32, len(procs))
	for _, p := range procs {
		byPID[p.PID] = p
		if p.ParentPID > 4 && p.ParentPID != p.PID {
			children[p.ParentPID] = append(children[p.ParentPID], p.PID)
		}
	}

	targetInfo := byPID[win.PID]
	targetName := targetInfo.Name
	if targetName == "" {
		targetName = ProcessNameByPID(win.PID)
	}
	var targetExe string
	if pathFn != nil && win.PID > 4 {
		targetExe = pathFn(win.PID)
	}
	appDir := AppRootDir(targetExe)

	// Layer 1: bounded upward walk to non-shell root process, then downward BFS subtree.
	rootPID := win.PID
	visitedUp := map[uint32]bool{win.PID: true}
	for {
		cur, ok := byPID[rootPID]
		if !ok || cur.ParentPID <= 4 || visitedUp[cur.ParentPID] {
			break
		}
		parent, pok := byPID[cur.ParentPID]
		if !pok || IsShellOrSystemHost(parent.Name) || isGenericSuiteTool(parent.Name) {
			break
		}
		// Guard against PID reuse.
		if parent.CreateTime > 0 && cur.CreateTime > 0 && parent.CreateTime > cur.CreateTime {
			break
		}
		rootPID = parent.PID
		visitedUp[rootPID] = true
	}
	rootName := targetName
	if rInfo, ok := byPID[rootPID]; ok && rInfo.Name != "" {
		rootName = rInfo.Name
	}

	roleByPID := map[uint32]string{}
	queue := []uint32{rootPID}
	seenTree := map[uint32]bool{rootPID: true}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur == win.PID {
			roleByPID[cur] = "target"
		} else if cur == rootPID {
			roleByPID[cur] = "root"
		} else {
			roleByPID[cur] = "tree"
		}
		for _, ch := range children[cur] {
			if !seenTree[ch] {
				seenTree[ch] = true
				queue = append(queue, ch)
			}
		}
	}

	// Layer 2: same install-directory suite members (handles detached helpers/updaters).
	if appDir != "" && pathFn != nil {
		prefix := strings.ToLower(strings.TrimRight(filepath.Clean(appDir), `\/`)) + `\`
		for _, p := range procs {
			if p.SessionID == 0 || p.PID <= 4 {
				continue
			}
			if _, already := roleByPID[p.PID]; already {
				continue
			}
			if isGenericSuiteTool(p.Name) {
				continue
			}
			ep := pathFn(p.PID)
			if ep != "" && strings.HasPrefix(strings.ToLower(filepath.Clean(ep)), prefix) {
				roleByPID[p.PID] = "suite"
			}
		}
	}

	// Layer 3: group by lowercase process name and filter generic tools unless clicked target.
	roleRank := func(r string) int {
		switch r {
		case "target":
			return 4
		case "root":
			return 3
		case "tree":
			return 2
		default:
			return 1
		}
	}

	type aggEntry struct {
		cand PickCandidate
	}
	byName := map[string]*aggEntry{}
	var targetWS uint64
	if targetInfo.PID != 0 {
		targetWS = targetInfo.WorkingSet
	}

	for pid, role := range roleByPID {
		p, ok := byPID[pid]
		if !ok {
			if pid == win.PID && targetName != "" {
				p = Info{PID: pid, Name: targetName}
			} else {
				continue
			}
		}
		if pid != win.PID && isGenericSuiteTool(p.Name) {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(p.Name))
		if key == "" {
			continue
		}
		ent, exists := byName[key]
		if !exists {
			ep := ""
			if pathFn != nil {
				ep = pathFn(pid)
			}
			sel := true
			if pid != win.PID && shouldDefaultUnchecked(p.Name) {
				sel = false
			}
			byName[key] = &aggEntry{
				cand: PickCandidate{
					PID:           pid,
					Name:          p.Name,
					ExePath:       ep,
					WorkingSetMB:  float64(p.WorkingSet) / (1 << 20),
					InstanceCount: 1,
					Role:          role,
					Selected:      sel,
				},
			}
			continue
		}
		ent.cand.InstanceCount++
		ent.cand.WorkingSetMB += float64(p.WorkingSet) / (1 << 20)
		if roleRank(role) > roleRank(ent.cand.Role) {
			ent.cand.Role = role
			ent.cand.PID = pid
			ent.cand.Selected = true
		}
	}

	cands := make([]PickCandidate, 0, len(byName))
	for _, ent := range byName {
		cands = append(cands, ent.cand)
	}
	sort.Slice(cands, func(i, j int) bool {
		ri, rj := roleRank(cands[i].Role), roleRank(cands[j].Role)
		if ri != rj {
			return ri > rj
		}
		if cands[i].WorkingSetMB != cands[j].WorkingSetMB {
			return cands[i].WorkingSetMB > cands[j].WorkingSetMB
		}
		return strings.ToLower(cands[i].Name) < strings.ToLower(cands[j].Name)
	})

	return WindowPickResult{
		TargetPID:   win.PID,
		TargetName:  targetName,
		WindowTitle: win.Title,
		ExePath:     targetExe,
		AppDir:      appDir,
		RootPID:     rootPID,
		RootName:    rootName,
		TargetWSMB:  float64(targetWS) / (1 << 20),
		Candidates:  cands,
	}
}
