package winmem

import (
	"os"
	"syscall"
	"unsafe"
)

var (
	procCreateMutexW  = kernel32.NewProc("CreateMutexW")
	procFreeConsole   = kernel32.NewProc("FreeConsole")
	procAttachConsole = kernel32.NewProc("AttachConsole")
	procGetStdHandle  = kernel32.NewProc("GetStdHandle")
	procGetFileType   = kernel32.NewProc("GetFileType")
	procCloseHandle   = kernel32.NewProc("CloseHandle")
)

const (
	errorAlreadyExists  = 183
	attachParentProcess = ^uintptr(0)  // (DWORD)-1
	stdOutputHandle     = ^uintptr(10) // (DWORD)-11
	invalidHandleValue  = ^uintptr(0)
	fileTypeDisk        = 0x0001
	fileTypeChar        = 0x0002
	fileTypePipe        = 0x0003
)

// HideConsole detaches the process from its console window. Used when MEMORA
// starts from the Run key, where a visible console would be noise.
func HideConsole() {
	procFreeConsole.Call()
}

// AttachParentConsole attaches a -H=windowsgui binary to its parent terminal console
// when invoked as a CLI command, while preserving existing redirected/piped stdout.
func AttachParentConsole() {
	hOut, _, _ := procGetStdHandle.Call(stdOutputHandle)
	if hOut != 0 && hOut != invalidHandleValue {
		ft, _, _ := procGetFileType.Call(hOut)
		if ft == fileTypeDisk || ft == fileTypeChar || ft == fileTypePipe {
			return
		}
	}
	r, _, _ := procAttachConsole.Call(attachParentProcess)
	if r == 0 {
		return
	}
	if conOut, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
		os.Stdout = conOut
		os.Stderr = conOut
	}
	if conIn, err := os.OpenFile("CONIN$", os.O_RDONLY, 0); err == nil {
		os.Stdin = conIn
	}
}

// AcquireSingleInstance takes a named mutex. The returned release function
// must be called on exit; ok is false when another instance already owns it.
func AcquireSingleInstance(name string) (release func(), ok bool) {
	ptr, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return func() {}, false
	}
	h, _, callErr := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(ptr)))
	if h == 0 {
		return func() {}, false
	}
	if errno, isErrno := callErr.(syscall.Errno); isErrno && uintptr(errno) == errorAlreadyExists {
		procCloseHandle.Call(h)
		return func() {}, false
	}
	return func() { procCloseHandle.Call(h) }, true
}
