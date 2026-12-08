package proc

import (
	"encoding/binary"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

const (
	etwSessionName               = "MEMORA-KernelProcessTrace"
	etwWnodeFlagTracedGUID       = 0x00020000
	etwEventTraceRealTimeMode    = 0x00000100
	etwEventTraceControlStop     = 1
	etwProcessTraceModeRealTime  = 0x00000100
	etwProcessTraceModeEventRec  = 0x10000000
	etwEventControlCodeEnable    = 1
	etwTraceLevelInfo            = 4
	etwKeywordProcess            = 0x0000000000000010
	etwInvalidTraceHandle        = ^uintptr(0)
	etwMaxBufferedSpawnEvents    = 4096
	etwEventIDProcessStart       = 1
)

type etwGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

// Microsoft-Windows-Kernel-Process {22FB2CD6-0E7B-422B-A0C7-2FAD1FD0E716}
var guidKernelProcessProvider = etwGUID{
	Data1: 0x22FB2CD6,
	Data2: 0x0E7B,
	Data3: 0x422B,
	Data4: [8]byte{0xA0, 0xC7, 0x2F, 0xAD, 0x1F, 0xD0, 0xE7, 0x16},
}

// Custom stable session GUID for MEMORA ETW session.
var guidMemoraETWSession = etwGUID{
	Data1: 0x7A4E19C2,
	Data2: 0x5B31,
	Data3: 0x4D8A,
	Data4: [8]byte{0x91, 0x6F, 0x2C, 0x84, 0x3E, 0x11, 0xA5, 0x09},
}

type etwWnodeHeader struct {
	BufferSize        uint32
	ProviderID        uint32
	HistoricalContext uint64
	TimeStamp         int64
	GUID              etwGUID
	ClientContext     uint32
	Flags             uint32
}

type etwTraceProperties struct {
	Wnode               etwWnodeHeader
	BufferSize          uint32
	MinimumBuffers      uint32
	MaximumBuffers      uint32
	MaximumFileSize     uint32
	LogFileMode         uint32
	FlushTimer          uint32
	EnableFlags         uint32
	AgeLimit            int32
	NumberOfBuffers     uint32
	FreeBuffers         uint32
	EventsLost          uint32
	BuffersWritten      uint32
	LogBuffersLost      uint32
	RealTimeBuffersLost uint32
	LoggerThreadID      uintptr
	LogFileNameOffset   uint32
	LoggerNameOffset    uint32
}

type etwEventDescriptor struct {
	ID      uint16
	Version uint8
	Channel uint8
	Level   uint8
	Opcode  uint8
	Task    uint16
	Keyword uint64
}

type etwEventHeader struct {
	Size            uint16
	HeaderType      uint16
	Flags           uint16
	EventProperty   uint16
	ThreadID        uint32
	ProcessID       uint32
	TimeStamp       int64
	ProviderID      etwGUID
	EventDescriptor etwEventDescriptor
	KernelTime      uint32
	UserTime        uint32
	ActivityID      etwGUID
}

type etwBufferContext struct {
	ProcessorNumber uint8
	Alignment       uint8
	LoggerID        uint16
}

type etwEventRecord struct {
	EventHeader       etwEventHeader
	BufferContext     etwBufferContext
	ExtendedDataCount uint16
	UserDataLength    uint16
	ExtendedData      uintptr
	UserData          uintptr
	UserContext       uintptr
}

// etwTraceLogfileW matches Windows x64 EVENT_TRACE_LOGFILEW (448 bytes).
type etwTraceLogfileW struct {
	LogFileName         *uint16
	LoggerName          *uint16
	CurrentTime         int64
	BuffersRead         uint32
	ProcessTraceMode    uint32
	CurrentEvent        [88]byte
	LogfileHeader       [280]byte
	BufferCallback      uintptr
	BufferSize          uint32
	Filled              uint32
	EventsLost          uint32
	_pad0               uint32
	EventRecordCallback uintptr
	IsKernelTrace       uint32
	_pad1               uint32
	Context             uintptr
}

var (
	advapi32ETW      = syscall.NewLazyDLL("advapi32.dll")
	procStartTraceW  = advapi32ETW.NewProc("StartTraceW")
	procControlTrace = advapi32ETW.NewProc("ControlTraceW")
	procEnableTrace2 = advapi32ETW.NewProc("EnableTraceEx2")
	procOpenTraceW   = advapi32ETW.NewProc("OpenTraceW")
	procProcessTrace = advapi32ETW.NewProc("ProcessTrace")
	procCloseTrace   = advapi32ETW.NewProc("CloseTrace")

	activeETWMu     sync.RWMutex
	activeETWTracer *ProcessETWTracer
	etwCallbackOnce sync.Once
	etwEventCB      uintptr
)

type etwSpawnRecord struct {
	At        time.Time
	PID       uint32
	ParentPID uint32
	ImageName string
}

// ProcessETWTracer subscribes to Microsoft-Windows-Kernel-Process in real time
// to capture every short-lived (<100ms) process creation with zero polling overhead.
type ProcessETWTracer struct {
	active        atomic.Bool
	closed        atomic.Bool
	sessionHandle uintptr
	traceHandle   uintptr
	sessionName   *uint16

	mu     sync.Mutex
	events []etwSpawnRecord
}

func etwPtr(p uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&p))
}

func initETWCallback() uintptr {
	etwCallbackOnce.Do(func() {
		etwEventCB = syscall.NewCallback(func(recPtr uintptr) uintptr {
			if recPtr == 0 {
				return 0
			}
			activeETWMu.RLock()
			tr := activeETWTracer
			activeETWMu.RUnlock()
			if tr == nil || tr.closed.Load() {
				return 0
			}
			rec := (*etwEventRecord)(etwPtr(recPtr))
			if rec.EventHeader.EventDescriptor.ID != etwEventIDProcessStart {
				return 0
			}
			tr.onProcessStart(rec)
			return 0
		})
	})
	return etwEventCB
}

func makeETWProperties(sessionName string) ([]byte, *uint16) {
	u16, _ := syscall.UTF16FromString(sessionName)
	propSize := int(unsafe.Sizeof(etwTraceProperties{}))
	nameBytes := len(u16) * 2
	totalSize := propSize + nameBytes + 16
	buf := make([]byte, totalSize)
	props := (*etwTraceProperties)(unsafe.Pointer(&buf[0]))
	props.Wnode.BufferSize = uint32(totalSize)
	props.Wnode.GUID = guidMemoraETWSession
	props.Wnode.ClientContext = 1
	props.Wnode.Flags = etwWnodeFlagTracedGUID
	props.BufferSize = 64
	props.MinimumBuffers = 2
	props.MaximumBuffers = 16
	props.LogFileMode = etwEventTraceRealTimeMode
	props.FlushTimer = 1
	props.LoggerNameOffset = uint32(propSize)
	for i, c := range u16 {
		binary.LittleEndian.PutUint16(buf[propSize+i*2:], c)
	}
	return buf, &u16[0]
}

// StartProcessETWTracer attempts to start a real-time kernel process ETW consumer.
// If the process lacks Administrator privileges or ETW is unavailable, it degrades
// cleanly and returns a non-nil tracer with Active() == false.
func StartProcessETWTracer() *ProcessETWTracer {
	tr := &ProcessETWTracer{
		events: make([]etwSpawnRecord, 0, 256),
	}
	if procStartTraceW.Find() != nil || procEnableTrace2.Find() != nil || procOpenTraceW.Find() != nil || procProcessTrace.Find() != nil {
		return tr
	}

	// Clean up any stale session left by an earlier abnormal exit.
	stopBuf, namePtr := makeETWProperties(etwSessionName)
	_, _, _ = procControlTrace.Call(0, uintptr(unsafe.Pointer(namePtr)), uintptr(unsafe.Pointer(&stopBuf[0])), etwEventTraceControlStop)

	startBuf, namePtr := makeETWProperties(etwSessionName)
	var sessHandle uintptr
	r, _, _ := procStartTraceW.Call(
		uintptr(unsafe.Pointer(&sessHandle)),
		uintptr(unsafe.Pointer(namePtr)),
		uintptr(unsafe.Pointer(&startBuf[0])),
	)
	if r != 0 {
		return tr
	}

	r, _, _ = procEnableTrace2.Call(
		sessHandle,
		uintptr(unsafe.Pointer(&guidKernelProcessProvider)),
		etwEventControlCodeEnable,
		etwTraceLevelInfo,
		uintptr(etwKeywordProcess),
		0,
		0,
		0,
	)
	if r != 0 {
		cleanBuf, _ := makeETWProperties(etwSessionName)
		_, _, _ = procControlTrace.Call(sessHandle, 0, uintptr(unsafe.Pointer(&cleanBuf[0])), etwEventTraceControlStop)
		return tr
	}

	var logf etwTraceLogfileW
	logf.LoggerName = namePtr
	logf.ProcessTraceMode = etwProcessTraceModeRealTime | etwProcessTraceModeEventRec
	logf.EventRecordCallback = initETWCallback()

	hTrace, _, _ := procOpenTraceW.Call(uintptr(unsafe.Pointer(&logf)))
	if hTrace == 0 || hTrace == etwInvalidTraceHandle {
		cleanBuf, _ := makeETWProperties(etwSessionName)
		_, _, _ = procControlTrace.Call(sessHandle, 0, uintptr(unsafe.Pointer(&cleanBuf[0])), etwEventTraceControlStop)
		return tr
	}

	tr.sessionHandle = sessHandle
	tr.traceHandle = hTrace
	tr.sessionName = namePtr
	tr.active.Store(true)

	activeETWMu.Lock()
	activeETWTracer = tr
	activeETWMu.Unlock()

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		handles := [1]uintptr{hTrace}
		_, _, _ = procProcessTrace.Call(uintptr(unsafe.Pointer(&handles[0])), 1, 0, 0)
		tr.active.Store(false)
	}()

	return tr
}

// Active reports whether the real-time ETW consumer is currently receiving events.
func (t *ProcessETWTracer) Active() bool {
	if t == nil {
		return false
	}
	return t.active.Load() && !t.closed.Load()
}

// Close stops the ETW session and consumer goroutine cleanly.
func (t *ProcessETWTracer) Close() {
	if t == nil || !t.closed.CompareAndSwap(false, true) {
		return
	}
	t.active.Store(false)

	activeETWMu.Lock()
	if activeETWTracer == t {
		activeETWTracer = nil
	}
	activeETWMu.Unlock()

	if t.sessionHandle != 0 {
		buf, _ := makeETWProperties(etwSessionName)
		_, _, _ = procControlTrace.Call(t.sessionHandle, 0, uintptr(unsafe.Pointer(&buf[0])), etwEventTraceControlStop)
		t.sessionHandle = 0
	}
	if t.traceHandle != 0 && t.traceHandle != etwInvalidTraceHandle {
		_, _, _ = procCloseTrace.Call(t.traceHandle)
		t.traceHandle = 0
	}
}

func (t *ProcessETWTracer) onProcessStart(rec *etwEventRecord) {
	if rec.UserData == 0 || rec.UserDataLength < 16 {
		return
	}
	data := unsafe.Slice((*byte)(etwPtr(rec.UserData)), rec.UserDataLength)
	pid := binary.LittleEndian.Uint32(data[0:4])
	if pid <= 4 {
		return
	}
	// EventHeader.ProcessID is the creator/parent PID; fall back to payload field if header is 0.
	ppid := rec.EventHeader.ProcessID
	ver := rec.EventHeader.EventDescriptor.Version
	if ver >= 3 && len(data) >= 24 {
		if p := binary.LittleEndian.Uint32(data[20:24]); p > 0 {
			ppid = p
		}
	} else if len(data) >= 16 {
		if p := binary.LittleEndian.Uint32(data[12:16]); p > 0 {
			ppid = p
		}
	}
	img := extractETWImageName(data)
	now := time.Now()

	t.mu.Lock()
	if len(t.events) >= etwMaxBufferedSpawnEvents {
		copy(t.events, t.events[etwMaxBufferedSpawnEvents/4:])
		t.events = t.events[:len(t.events)-etwMaxBufferedSpawnEvents/4]
	}
	t.events = append(t.events, etwSpawnRecord{
		At:        now,
		PID:       pid,
		ParentPID: ppid,
		ImageName: img,
	})
	t.mu.Unlock()
}

// extractETWImageName extracts the executable basename from a UTF-16LE NT device path
// inside the Kernel-Process ProcessStart UserData payload.
func extractETWImageName(data []byte) string {
	// Scan for UTF-16LE ".exe" (2e 00 65 00 78 00 65 00, case-insensitive) and walk back to '\'.
	n := len(data)
	for i := 16; i+8 <= n; i += 2 {
		c0 := binary.LittleEndian.Uint16(data[i : i+2])
		if c0 != '.' {
			continue
		}
		c1 := binary.LittleEndian.Uint16(data[i+2 : i+4])
		c2 := binary.LittleEndian.Uint16(data[i+4 : i+6])
		c3 := binary.LittleEndian.Uint16(data[i+6 : i+8])
		if (c1 == 'e' || c1 == 'E') && (c2 == 'x' || c2 == 'X') && (c3 == 'e' || c3 == 'E') {
			end := i + 8
			start := i
			for start >= 2 {
				prev := binary.LittleEndian.Uint16(data[start-2 : start])
				if prev == '\\' || prev == '/' || prev == 0 || prev < 32 || prev > 126 {
					break
				}
				start -= 2
			}
			if end > start {
				u16 := make([]uint16, (end-start)/2)
				for j := range u16 {
					u16[j] = binary.LittleEndian.Uint16(data[start+j*2 : start+j*2+2])
				}
				base := strings.TrimSpace(filepath.Base(syscall.UTF16ToString(u16)))
				if base != "" {
					return base
				}
			}
		}
	}
	return ""
}

// RatePerMin returns the observed real-time process creation rate per minute over window.
func (t *ProcessETWTracer) RatePerMin(window time.Duration) float64 {
	if !t.Active() || window <= 0 {
		return 0
	}
	cutoff := time.Now().Add(-window)
	t.mu.Lock()
	cnt := 0
	for i := len(t.events) - 1; i >= 0; i-- {
		if t.events[i].At.Before(cutoff) {
			break
		}
		cnt++
	}
	t.mu.Unlock()
	return float64(cnt) / window.Minutes()
}

// RecentSpawners aggregates real-time ETW process creations over window grouped by (ParentPID, ChildName).
func (t *ProcessETWTracer) RecentSpawners(window time.Duration, leakKBPerProc float64, procs []Info) []BurstSpawnerStat {
	if !t.Active() || window <= 0 {
		return nil
	}
	now := time.Now()
	cutoff := now.Add(-window)

	nameByPID := make(map[uint32]string, len(procs))
	for _, p := range procs {
		nameByPID[p.PID] = p.Name
	}

	type aggKey struct {
		ppid  uint32
		child string
	}
	counts := make(map[aggKey]*BurstSpawnerStat)

	t.mu.Lock()
	// Prune events older than 10 minutes while reading.
	pruneCut := now.Add(-10 * time.Minute)
	firstKeep := 0
	for firstKeep < len(t.events) && t.events[firstKeep].At.Before(pruneCut) {
		firstKeep++
	}
	if firstKeep > 0 {
		copy(t.events, t.events[firstKeep:])
		t.events = t.events[:len(t.events)-firstKeep]
	}

	var earliest time.Time
	for _, ev := range t.events {
		if ev.At.Before(cutoff) {
			continue
		}
		if earliest.IsZero() {
			earliest = ev.At
		}
		child := ev.ImageName
		if child == "" {
			child = nameByPID[ev.PID]
		}
		if child == "" {
			child = "(short-lived)"
		}
		pName := nameByPID[ev.ParentPID]
		if pName == "" && ev.ParentPID != 0 {
			pName = "(exited)"
		}
		k := aggKey{ppid: ev.ParentPID, child: strings.ToLower(child)}
		st, ok := counts[k]
		if !ok {
			st = &BurstSpawnerStat{
				ParentPID:  ev.ParentPID,
				ParentName: pName,
				ChildName:  child,
			}
			counts[k] = st
		}
		st.CapturedCount++
	}
	t.mu.Unlock()

	if len(counts) == 0 {
		return nil
	}
	elapsed := window.Seconds()
	if !earliest.IsZero() {
		if span := now.Sub(earliest).Seconds(); span > 10 && span < elapsed {
			elapsed = span
		}
	}
	if elapsed < 1 {
		elapsed = 1
	}

	out := make([]BurstSpawnerStat, 0, len(counts))
	for _, st := range counts {
		st.WindowSeconds = elapsed
		st.EstRatePerHour = float64(st.CapturedCount) * 3600.0 / elapsed
		if leakKBPerProc > 0 {
			st.EstLeakMBPerHour = st.EstRatePerHour * leakKBPerProc / 1024.0
		}
		out = append(out, *st)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CapturedCount != out[j].CapturedCount {
			return out[i].CapturedCount > out[j].CapturedCount
		}
		return strings.ToLower(out[i].ParentName) < strings.ToLower(out[j].ParentName)
	})
	if len(out) > 10 {
		out = out[:10]
	}
	return out
}
