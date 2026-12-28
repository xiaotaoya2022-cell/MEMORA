package main

import (
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var procGetSystemTimes = kernel32.NewProc("GetSystemTimes")

// sysFileTime mirrors the Win32 FILETIME layout used by GetSystemTimes.
type sysFileTime struct {
	Low  uint32
	High uint32
}

func sysFileTimeValue(ft sysFileTime) uint64 {
	return uint64(ft.High)<<32 | uint64(ft.Low)
}

// edgeUsageSampler supplies system-wide CPU and GPU utilization for the Edge Horizon
// telemetry readout when the pointer hovers its text column.
//
//   - CPU: GetSystemTimes() deltas (kernel + user, with idle subtracted) — a single
//     cheap syscall pair, no PDH overhead.
//   - GPU: PDH "\GPU Engine(*)\Utilization Percentage" aggregated like Task Manager —
//     per-process max across its engine instances, summed across processes, clamped 0..100.
//
// Sampling is lazy: nothing runs until Prime() is called (hover enter), and the normal
// 1s edge timer keeps it fresh only while the readout is actually hovered.
type edgeUsageSampler struct {
	mu sync.Mutex

	cpuPrimed bool
	lastIdle  uint64
	lastKern  uint64
	lastUser  uint64
	lastAt    time.Time

	pdhInitTried bool
	pdhQuery     uintptr
	gpuCounter   uintptr
}

func newEdgeUsageSampler() *edgeUsageSampler {
	return &edgeUsageSampler{}
}

func (us *edgeUsageSampler) Close() {
	us.mu.Lock()
	defer us.mu.Unlock()
	if us.pdhQuery != 0 {
		_, _, _ = procPdhCloseQuery.Call(us.pdhQuery)
		us.pdhQuery = 0
		us.gpuCounter = 0
	}
}

func (us *edgeUsageSampler) ensurePDHLocked() bool {
	if us.pdhInitTried {
		return us.pdhQuery != 0
	}
	us.pdhInitTried = true
	if procPdhOpenQueryW.Find() != nil ||
		procPdhAddEnglishCounterW.Find() != nil ||
		procPdhCollectQueryData.Find() != nil ||
		procPdhGetFormattedCounterArray.Find() != nil {
		return false
	}
	var q uintptr
	if r, _, _ := procPdhOpenQueryW.Call(0, 0, uintptr(unsafe.Pointer(&q))); uint32(r) != 0 || q == 0 {
		return false
	}
	path := mustUTF16(`\GPU Engine(*)\Utilization Percentage`)
	var c uintptr
	if r, _, _ := procPdhAddEnglishCounterW.Call(q, uintptr(unsafe.Pointer(path)), 0, uintptr(unsafe.Pointer(&c))); uint32(r) != 0 || c == 0 {
		_, _, _ = procPdhCloseQuery.Call(q)
		return false
	}
	us.pdhQuery = q
	us.gpuCounter = c
	return true
}

func (us *edgeUsageSampler) readSystemTimes() (idle, kern, user uint64, ok bool) {
	var i, k, u sysFileTime
	r, _, _ := procGetSystemTimes.Call(
		uintptr(unsafe.Pointer(&i)),
		uintptr(unsafe.Pointer(&k)),
		uintptr(unsafe.Pointer(&u)),
	)
	if r == 0 {
		return 0, 0, 0, false
	}
	return sysFileTimeValue(i), sysFileTimeValue(k), sysFileTimeValue(u), true
}

// Prime resets the CPU baseline and warms the PDH GPU counter so a Sample() a few
// hundred milliseconds later already returns real numbers.
func (us *edgeUsageSampler) Prime() {
	us.mu.Lock()
	defer us.mu.Unlock()
	if idle, kern, user, ok := us.readSystemTimes(); ok {
		us.lastIdle, us.lastKern, us.lastUser = idle, kern, user
		us.lastAt = time.Now()
		us.cpuPrimed = true
	} else {
		us.cpuPrimed = false
	}
	if us.ensurePDHLocked() {
		_, _, _ = procPdhCollectQueryData.Call(us.pdhQuery)
	}
}

// Sample returns the latest CPU and GPU utilization percentages. CPU needs a recent
// baseline (Prime or a previous Sample within 3s); GPU needs two PDH collects
// (Prime + this call, or any prior call within the PDH cache window).
func (us *edgeUsageSampler) Sample() (cpuPct float64, hasCPU bool, gpuPct float64, hasGPU bool) {
	us.mu.Lock()
	defer us.mu.Unlock()
	cpuPct, hasCPU = us.sampleCPULocked()
	gpuPct, hasGPU = us.sampleGPULocked()
	return cpuPct, hasCPU, gpuPct, hasGPU
}

func (us *edgeUsageSampler) sampleCPULocked() (float64, bool) {
	idle, kern, user, ok := us.readSystemTimes()
	if !ok {
		us.cpuPrimed = false
		return 0, false
	}
	now := time.Now()
	if !us.cpuPrimed || now.Sub(us.lastAt) > 3*time.Second || now.Before(us.lastAt) {
		us.lastIdle, us.lastKern, us.lastUser = idle, kern, user
		us.lastAt = now
		us.cpuPrimed = true
		return 0, false
	}
	dt := now.Sub(us.lastAt)
	di := idle - us.lastIdle
	dk := kern - us.lastKern
	du := user - us.lastUser
	us.lastIdle, us.lastKern, us.lastUser = idle, kern, user
	us.lastAt = now
	// Kernel time includes idle time. Guard against counter wrap / bogus deltas.
	if di > dk+du || dt < 20*time.Millisecond {
		return 0, false
	}
	total := dk + du
	if total == 0 {
		return 0, false
	}
	usage := (1.0 - float64(di)/float64(total)) * 100.0
	if usage < 0 {
		usage = 0
	} else if usage > 100 {
		usage = 100
	}
	return usage, true
}

func (us *edgeUsageSampler) sampleGPULocked() (float64, bool) {
	if !us.ensurePDHLocked() || us.gpuCounter == 0 {
		return 0, false
	}
	if r, _, _ := procPdhCollectQueryData.Call(us.pdhQuery); uint32(r) != 0 {
		return 0, false
	}
	var bufSize, itemCount uint32
	ret, _, _ := procPdhGetFormattedCounterArray.Call(
		us.gpuCounter,
		pdhFmtDouble,
		uintptr(unsafe.Pointer(&bufSize)),
		uintptr(unsafe.Pointer(&itemCount)),
		0,
	)
	if uint32(ret) != pdhMoreData || bufSize == 0 || bufSize > 2*1024*1024 {
		return 0, false
	}
	buf := make([]byte, bufSize)
	ret, _, _ = procPdhGetFormattedCounterArray.Call(
		us.gpuCounter,
		pdhFmtDouble,
		uintptr(unsafe.Pointer(&bufSize)),
		uintptr(unsafe.Pointer(&itemCount)),
		uintptr(unsafe.Pointer(&buf[0])),
	)
	if uint32(ret) != 0 || itemCount == 0 {
		return 0, false
	}
	itemSize := unsafe.Sizeof(pdhFmtCounterValueItemW{})
	if uintptr(itemCount)*itemSize > uintptr(len(buf)) {
		return 0, false
	}
	items := unsafe.Slice((*pdhFmtCounterValueItemW)(unsafe.Pointer(&buf[0])), itemCount)
	perPID := make(map[uint32]float64, 64)
	valid := 0
	for _, it := range items {
		if pid, ok := parseGPUCounterPID(it.SzName); ok {
			valid++
			if it.CStatus != 0 && it.CStatus != 1 {
				continue
			}
			v := it.DoubleValue
			if v < 0 {
				v = 0
			} else if v > 100 {
				v = 100
			}
			if v > perPID[pid] {
				perPID[pid] = v
			}
		}
	}
	runtime.KeepAlive(buf)
	if valid == 0 {
		return 0, false
	}
	total := 0.0
	for _, v := range perPID {
		total += v
	}
	if total > 100 {
		total = 100
	}
	return total, true
}

// parseGPUCounterPID extracts the process id from a GPU Engine counter instance name
// such as "pid_119192_luid_0x00000000_0x00013114_phys_0_eng_0_engtype_3d".
func parseGPUCounterPID(name *uint16) (uint32, bool) {
	if name == nil {
		return 0, false
	}
	n := 0
	for n < 512 {
		c := *(*uint16)(unsafe.Pointer(uintptr(unsafe.Pointer(name)) + uintptr(n)*2))
		if c == 0 {
			break
		}
		n++
	}
	if n == 0 {
		return 0, false
	}
	s := strings.ToLower(syscall.UTF16ToString(unsafe.Slice(name, n)))
	idx := strings.Index(s, "pid_")
	if idx < 0 {
		return 0, false
	}
	rest := s[idx+4:]
	end := strings.IndexByte(rest, '_')
	if end <= 0 {
		end = len(rest)
	}
	v, err := strconv.ParseUint(rest[:end], 10, 32)
	if err != nil {
		return 0, false
	}
	return uint32(v), true
}