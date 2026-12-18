package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"unsafe"

	"memora/internal/winmem"
)

const (
	hkeyCurrentUser   = uintptr(0x80000001)
	regSubKeyRun      = `Software\Microsoft\Windows\CurrentVersion\Run`
	regSubKeyApproved = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
	regValueMemora    = "MEMORA"
	startupTaskName   = "MEMORA"

	keyQueryValue = 0x0001
	keySetValue   = 0x0002
	regSZ         = 1
)

var (
	startupAdvapi32          = syscall.NewLazyDLL("advapi32.dll")
	procStartupRegOpenKeyEx  = startupAdvapi32.NewProc("RegOpenKeyExW")
	procStartupRegCreateKey  = startupAdvapi32.NewProc("RegCreateKeyExW")
	procStartupRegQueryValue = startupAdvapi32.NewProc("RegQueryValueExW")
	procStartupRegSetValue   = startupAdvapi32.NewProc("RegSetValueExW")
	procStartupRegDeleteVal  = startupAdvapi32.NewProc("RegDeleteValueW")
	procStartupRegCloseKey   = startupAdvapi32.NewProc("RegCloseKey")
)

type startupStatus struct {
	Enabled bool   `json:"enabled"`
	Mode    string `json:"mode,omitempty"` // "task_admin" | "registry" | ""
	Command string `json:"command,omitempty"`
}

func isStartupApprovedDisabled(raw []byte) bool {
	if len(raw) == 0 {
		return false
	}
	// Windows StartupApproved\Run stores 12 bytes; byte 0 == 0x02 means enabled,
	// while 0x03 (or any odd status byte >= 3) means disabled by user in Task Manager.
	return raw[0] != 0x02 && (raw[0]&0x01) == 0x01
}

func readRegSZ(subKey, valueName string) (string, bool) {
	sk, _ := syscall.UTF16PtrFromString(subKey)
	vn, _ := syscall.UTF16PtrFromString(valueName)
	var hKey uintptr
	r, _, _ := procStartupRegOpenKeyEx.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(sk)), 0, keyQueryValue, uintptr(unsafe.Pointer(&hKey)))
	if r != 0 || hKey == 0 {
		return "", false
	}
	defer procStartupRegCloseKey.Call(hKey)

	var typ, cbData uint32
	r, _, _ = procStartupRegQueryValue.Call(hKey, uintptr(unsafe.Pointer(vn)), 0, uintptr(unsafe.Pointer(&typ)), 0, uintptr(unsafe.Pointer(&cbData)))
	if r != 0 || cbData < 2 || cbData > 4096 {
		return "", false
	}
	buf := make([]uint16, (cbData+1)/2)
	r, _, _ = procStartupRegQueryValue.Call(hKey, uintptr(unsafe.Pointer(vn)), 0, uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&cbData)))
	if r != 0 {
		return "", false
	}
	return strings.TrimRight(syscall.UTF16ToString(buf), "\x00"), true
}

func readRegBinary(subKey, valueName string) ([]byte, bool) {
	sk, _ := syscall.UTF16PtrFromString(subKey)
	vn, _ := syscall.UTF16PtrFromString(valueName)
	var hKey uintptr
	r, _, _ := procStartupRegOpenKeyEx.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(sk)), 0, keyQueryValue, uintptr(unsafe.Pointer(&hKey)))
	if r != 0 || hKey == 0 {
		return nil, false
	}
	defer procStartupRegCloseKey.Call(hKey)

	var typ, cbData uint32
	r, _, _ = procStartupRegQueryValue.Call(hKey, uintptr(unsafe.Pointer(vn)), 0, uintptr(unsafe.Pointer(&typ)), 0, uintptr(unsafe.Pointer(&cbData)))
	if r != 0 || cbData == 0 || cbData > 256 {
		return nil, false
	}
	buf := make([]byte, cbData)
	r, _, _ = procStartupRegQueryValue.Call(hKey, uintptr(unsafe.Pointer(vn)), 0, uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&cbData)))
	if r != 0 {
		return nil, false
	}
	return buf[:cbData], true
}

func writeRegSZ(subKey, valueName, val string) error {
	sk, _ := syscall.UTF16PtrFromString(subKey)
	vn, _ := syscall.UTF16PtrFromString(valueName)
	var hKey uintptr
	var disp uint32
	r, _, _ := procStartupRegCreateKey.Call(
		hkeyCurrentUser,
		uintptr(unsafe.Pointer(sk)),
		0, 0, 0,
		keySetValue,
		0,
		uintptr(unsafe.Pointer(&hKey)),
		uintptr(unsafe.Pointer(&disp)),
	)
	if r != 0 || hKey == 0 {
		return fmt.Errorf("RegCreateKeyExW(%s) error %d", subKey, r)
	}
	defer procStartupRegCloseKey.Call(hKey)

	u16, err := syscall.UTF16FromString(val)
	if err != nil {
		return err
	}
	r, _, _ = procStartupRegSetValue.Call(
		hKey,
		uintptr(unsafe.Pointer(vn)),
		0,
		regSZ,
		uintptr(unsafe.Pointer(&u16[0])),
		uintptr(len(u16)*2),
	)
	if r != 0 {
		return fmt.Errorf("RegSetValueExW(%s) error %d", valueName, r)
	}
	return nil
}

func deleteRegValue(subKey, valueName string) {
	sk, _ := syscall.UTF16PtrFromString(subKey)
	vn, _ := syscall.UTF16PtrFromString(valueName)
	var hKey uintptr
	r, _, _ := procStartupRegOpenKeyEx.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(sk)), 0, keySetValue, uintptr(unsafe.Pointer(&hKey)))
	if r != 0 || hKey == 0 {
		return
	}
	defer procStartupRegCloseKey.Call(hKey)
	_, _, _ = procStartupRegDeleteVal.Call(hKey, uintptr(unsafe.Pointer(vn)))
}

func runHiddenSchtasks(args ...string) ([]byte, error) {
	cmd := exec.Command("schtasks.exe", args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000,
	}
	return cmd.CombinedOutput()
}

func hasStartupScheduledTask() (bool, string) {
	out, err := runHiddenSchtasks("/Query", "/TN", startupTaskName, "/FO", "LIST", "/V")
	if err != nil {
		return false, ""
	}
	text := string(out)
	for _, line := range strings.Split(text, "\n") {
		low := strings.ToLower(strings.TrimSpace(line))
		if strings.HasPrefix(low, "status:") && strings.Contains(low, "disabled") {
			return false, ""
		}
		if strings.HasPrefix(low, "task to run:") {
			return true, strings.TrimSpace(line[strings.Index(line, ":")+1:])
		}
	}
	return true, "ScheduledTask (Admin/Highest)"
}

func createStartupScheduledTask(exePath string) error {
	tr := fmt.Sprintf(`"%s" tray --hidden`, exePath)
	out, err := runHiddenSchtasks("/Create", "/TN", startupTaskName, "/TR", tr, "/SC", "ONLOGON", "/RL", "HIGHEST", "/F")
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func deleteStartupScheduledTask() {
	_, _ = runHiddenSchtasks("/Delete", "/TN", startupTaskName, "/F")
}

func queryStartupStatus() startupStatus {
	if ok, cmdLine := hasStartupScheduledTask(); ok {
		return startupStatus{
			Enabled: true,
			Mode:    "task_admin",
			Command: cmdLine,
		}
	}
	if cmdLine, ok := readRegSZ(regSubKeyRun, regValueMemora); ok && strings.TrimSpace(cmdLine) != "" {
		if raw, hasApp := readRegBinary(regSubKeyApproved, regValueMemora); hasApp && isStartupApprovedDisabled(raw) {
			return startupStatus{Enabled: false}
		}
		return startupStatus{
			Enabled: true,
			Mode:    "registry",
			Command: cmdLine,
		}
	}
	return startupStatus{Enabled: false}
}

func setStartupEnabled(enable bool) (startupStatus, error) {
	if !enable {
		deleteRegValue(regSubKeyRun, regValueMemora)
		deleteRegValue(regSubKeyApproved, regValueMemora)
		deleteStartupScheduledTask()
		return queryStartupStatus(), nil
	}

	exe, err := os.Executable()
	if err != nil {
		return startupStatus{}, err
	}
	if winmem.IsAdmin() {
		if err := createStartupScheduledTask(exe); err == nil {
			// Remove Run key so Windows won't launch MEMORA twice at logon.
			deleteRegValue(regSubKeyRun, regValueMemora)
			deleteRegValue(regSubKeyApproved, regValueMemora)
			return queryStartupStatus(), nil
		}
	}

	value := fmt.Sprintf(`"%s" tray --hidden`, exe)
	if err := writeRegSZ(regSubKeyRun, regValueMemora, value); err != nil {
		return startupStatus{}, err
	}
	deleteRegValue(regSubKeyApproved, regValueMemora)
	return queryStartupStatus(), nil
}
