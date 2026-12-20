package proc

import (
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	eventSystemForeground  = 0x0003
	eventSystemSwitchStart = 0x0014
	wineventOutOfContext   = 0x0000
	wineventSkipOwnProcess = 0x0002
	wmQuit                 = 0x0012
)

type fgHookEvent struct {
	pid         uint32
	switchStart bool
}

var (
	fgProcSetWinEventHook  = user32.NewProc("SetWinEventHook")
	fgProcUnhookWinEvent   = user32.NewProc("UnhookWinEvent")
	fgProcGetMessageW      = user32.NewProc("GetMessageW")
	fgProcTranslateMessage = user32.NewProc("TranslateMessage")
	fgProcDispatchMessageW = user32.NewProc("DispatchMessageW")
	fgProcPostThreadMsgW   = user32.NewProc("PostThreadMessageW")
	fgProcGetCurrentTID    = kernel32.NewProc("GetCurrentThreadId")

	fgHookRegMu    sync.Mutex
	fgHookActiveCh chan fgHookEvent
	fgHookCB       = syscall.NewCallback(func(hWinEventHook uintptr, event uint32, hwnd uintptr, idObject, idChild int32, idEventThread, dwmsEventTime uint32) uintptr {
		var ev fgHookEvent
		switch event {
		case eventSystemSwitchStart:
			ev.switchStart = true
		case eventSystemForeground:
			if hwnd == 0 || idObject != 0 {
				return 0
			}
			var pid uint32
			_, _, _ = procGetWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
			if pid == 0 {
				return 0
			}
			ev.pid = pid
		default:
			return 0
		}
		fgHookRegMu.Lock()
		ch := fgHookActiveCh
		if ch != nil {
			select {
			case ch <- ev:
			default:
			}
		}
		fgHookRegMu.Unlock()
		return 0
	})
)

type fgWinMsg struct {
	HWnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      struct {
		X int32
		Y int32
	}
}

// ForegroundHook listens for Win32 EVENT_SYSTEM_FOREGROUND and EVENT_SYSTEM_SWITCHSTART
// transitions on a dedicated message-pump thread and invokes callbacks asynchronously
// within ~1ms of Alt+Tab or window activation.
type ForegroundHook struct {
	stopOnce   sync.Once
	tid        uint32
	ch         chan fgHookEvent
	loopDone   chan struct{}
	workerDone chan struct{}
}

// StartForegroundHook installs the system foreground and Alt+Tab switch WinEvent hooks
// and starts dispatching events asynchronously. Returns nil if the OS hook fails.
func StartForegroundHook(onFocus func(pid uint32), onAltTab func()) *ForegroundHook {
	if onFocus == nil && onAltTab == nil {
		return nil
	}
	ch := make(chan fgHookEvent, 16)
	loopDone := make(chan struct{})
	workerDone := make(chan struct{})
	ready := make(chan bool, 1)

	h := &ForegroundHook{
		ch:         ch,
		loopDone:   loopDone,
		workerDone: workerDone,
	}

	go func() {
		defer close(workerDone)
		for ev := range ch {
			if ev.switchStart {
				if onAltTab != nil {
					onAltTab()
				}
			} else if onFocus != nil {
				onFocus(ev.pid)
			}
		}
	}()

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(loopDone)

		tidRaw, _, _ := fgProcGetCurrentTID.Call()
		h.tid = uint32(tidRaw)

		fgHookRegMu.Lock()
		fgHookActiveCh = ch
		fgHookRegMu.Unlock()

		hook, _, _ := fgProcSetWinEventHook.Call(
			eventSystemForeground,
			eventSystemForeground,
			0,
			fgHookCB,
			0,
			0,
			wineventOutOfContext|wineventSkipOwnProcess,
		)
		if hook == 0 {
			fgHookRegMu.Lock()
			if fgHookActiveCh == ch {
				fgHookActiveCh = nil
			}
			close(ch)
			fgHookRegMu.Unlock()
			ready <- false
			return
		}
		switchHook, _, _ := fgProcSetWinEventHook.Call(
			eventSystemSwitchStart,
			eventSystemSwitchStart,
			0,
			fgHookCB,
			0,
			0,
			wineventOutOfContext|wineventSkipOwnProcess,
		)
		ready <- true

		var msg fgWinMsg
		for {
			r, _, _ := fgProcGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if int32(r) <= 0 {
				break
			}
			_, _, _ = fgProcTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
			_, _, _ = fgProcDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
		}

		if switchHook != 0 {
			_, _, _ = fgProcUnhookWinEvent.Call(switchHook)
		}
		_, _, _ = fgProcUnhookWinEvent.Call(hook)
		fgHookRegMu.Lock()
		if fgHookActiveCh == ch {
			fgHookActiveCh = nil
		}
		close(ch)
		fgHookRegMu.Unlock()
	}()

	if !<-ready {
		<-loopDone
		<-workerDone
		return nil
	}
	return h
}

// Close unhooks the foreground listener and waits for its thread and worker to exit.
func (h *ForegroundHook) Close() {
	if h == nil {
		return
	}
	h.stopOnce.Do(func() {
		if h.tid != 0 {
			_, _, _ = fgProcPostThreadMsgW.Call(uintptr(h.tid), wmQuit, 0, 0)
		}
		select {
		case <-h.loopDone:
		case <-time.After(2 * time.Second):
		}
		select {
		case <-h.workerDone:
		case <-time.After(2 * time.Second):
		}
	})
}
