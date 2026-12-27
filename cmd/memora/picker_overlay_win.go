package main

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"memora/internal/engine"
	"memora/internal/proc"
)

const (
	smXVirtualScreen  = 76
	smYVirtualScreen  = 77
	smCxVirtualScreen = 78
	smCyVirtualScreen = 79

	idcCross      = 32515
	wmNcHitTest   = 0x0084
	htClient      = 1
	wmRButtonDown = 0x0204
	wmCloseMsg    = 0x0010

	pickerClassName        = "MEMORAWindowPickerOverlay"
	pickerTimeoutTimerID   = 301
	pickerTimeoutMS        = 60 * 1000
	pickerHeartbeatTimerID = 302
	pickerHeartbeatMS      = 250
	pickerStallThreshold   = 4 * time.Second
)

// pickWindowStatus is the precomputed protection state of one pickable window.
// It is resolved during the snapshot phase (before the overlay window exists) so the
// overlay UI thread never performs a cross-process call while hovering/rendering.
type pickWindowStatus struct {
	name  string
	isSys bool
	isWL  bool
	isMgd bool
}

type pickerSession struct {
	hwnd          uintptr
	vx, vy        int32
	vw, vh        int32
	dpi           int32
	lang          string
	wins          []proc.PickableWindow
	statuses      []pickWindowStatus
	procs         []proc.Info
	wsByPID       map[uint32]float64

	hoverIdx  int
	pickedIdx int
	picked    bool
	pickedWin proc.PickableWindow

	alive      atomic.Bool
	heartbeat  atomic.Int64 // unix nanos, refreshed by a 250ms WM_TIMER
	closeAsked atomic.Bool

	memDC  uintptr
	dib    uintptr
	oldBmp uintptr
	bits   unsafe.Pointer
	font1  uintptr
	font2  uintptr
}

type pickerOutcome struct {
	res proc.WindowPickResult
	ok  bool
}

var (
	pickerActive    atomic.Bool
	pickerClassOnce sync.Once
	pickerWndProcCB uintptr
	activePicker    *pickerSession
)

// RunWindowPicker opens a full-virtual-screen spotlight dim overlay using normal
// Win32 window messages (zero global low-level hooks). Hovering any window punches
// a 100% clear cutout with a colored frame and HUD label. Left-click selects;
// right-click, ESC, focus loss, or 60s timeout cleanly cancels.
//
// Robustness contract: a frozen / suspended target process must never be able to
// freeze MEMORA. All per-target inspection happens up-front on the calling goroutine,
// the overlay UI thread only reads precomputed maps, a heartbeat timer watches the
// overlay message loop, and the caller stops waiting after a hard deadline even if the
// overlay thread is wedged inside a blocking Win32 call.
func RunWindowPicker(
	lang string,
	isWhitelisted func(pid uint32, name string) bool,
	isManaged func(pid uint32) bool,
) (proc.WindowPickResult, bool) {
	if !pickerActive.CompareAndSwap(false, true) {
		return proc.WindowPickResult{}, false
	}
	defer pickerActive.Store(false)

	selfPID := uint32(os.Getpid())
	procs, _, _ := proc.ListAll()
	wins := proc.SnapshotPickableWindows(selfPID)

	wsByPID := make(map[uint32]float64, len(procs))
	nameByPID := make(map[uint32]string, len(procs))
	for _, p := range procs {
		wsByPID[p.PID] = float64(p.WorkingSet) / (1 << 20)
		nameByPID[p.PID] = p.Name
	}
	statuses := make([]pickWindowStatus, len(wins))
	for i, w := range wins {
		name := nameByPID[w.PID]
		if name == "" {
			name = proc.ProcessNameByPID(w.PID)
		}
		st := pickWindowStatus{
			name:  name,
			isSys: engine.IsEssentialSystemProcess(name),
		}
		if isWhitelisted != nil {
			st.isWL = isWhitelisted(w.PID, name)
		}
		if isManaged != nil {
			st.isMgd = isManaged(w.PID)
		}
		statuses[i] = st
	}

	outCh := make(chan pickerOutcome, 1)

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		vxRaw, _, _ := procGetSystemMetrics.Call(smXVirtualScreen)
		vyRaw, _, _ := procGetSystemMetrics.Call(smYVirtualScreen)
		vwRaw, _, _ := procGetSystemMetrics.Call(smCxVirtualScreen)
		vhRaw, _, _ := procGetSystemMetrics.Call(smCyVirtualScreen)
		vx := int32(vxRaw)
		vy := int32(vyRaw)
		vw := int32(vwRaw)
		vh := int32(vhRaw)
		if vw <= 0 || vh <= 0 {
			outCh <- pickerOutcome{}
			return
		}

		dpi := int32(96)
		if procGetDpiForSystem.Find() == nil {
			if d, _, _ := procGetDpiForSystem.Call(); d >= 96 {
				dpi = int32(d)
			}
		}

		hInst, _, _ := procGetModuleHandle.Call(0)
		clsName := mustUTF16(pickerClassName)
		pickerClassOnce.Do(func() {
			pickerWndProcCB = syscall.NewCallback(pickerWndProc)
			crossCursor, _, _ := procLoadCursorW.Call(0, idcCross)
			wc := wndClassExW{
				CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
				LpfnWndProc:   pickerWndProcCB,
				HInstance:     hInst,
				HCursor:       crossCursor,
				LpszClassName: clsName,
			}
			_, _, _ = procRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
		})

		s := &pickerSession{
			vx:       vx,
			vy:       vy,
			vw:       vw,
			vh:       vh,
			dpi:      dpi,
			lang:     lang,
			wins:     wins,
			statuses: statuses,
			procs:    procs,
			wsByPID:  wsByPID,
			hoverIdx: -1,
		}
		if !s.initSurface() {
			outCh <- pickerOutcome{}
			return
		}
		defer s.cleanupSurface()

		activePicker = s
		defer func() { activePicker = nil }()

		hwnd, _, _ := procCreateWindowEx.Call(
			wsExLayered|wsExTopmost|wsExToolWin,
			uintptr(unsafe.Pointer(clsName)),
			uintptr(unsafe.Pointer(mustUTF16("MEMORA Window Picker"))),
			wsPopup|wsVisible,
			uintptr(vx), uintptr(vy), uintptr(vw), uintptr(vh),
			0, 0, hInst, 0,
		)
		if hwnd == 0 {
			outCh <- pickerOutcome{}
			return
		}
		s.hwnd = hwnd
		s.heartbeat.Store(time.Now().UnixNano())
		s.alive.Store(true)
		defer s.alive.Store(false)

		_, _, _ = procSetForeground.Call(hwnd)
		_, _, _ = procSetFocus.Call(hwnd)
		_, _, _ = procSetTimer.Call(hwnd, pickerTimeoutTimerID, pickerTimeoutMS, 0)
		_, _, _ = procSetTimer.Call(hwnd, pickerHeartbeatTimerID, pickerHeartbeatMS, 0)

		// Initial hover hit-test under current cursor position.
		var pt winPoint
		if ok, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt))); ok != 0 {
			s.hoverIdx = s.hitTest(pt.X, pt.Y)
		}
		s.render()

		var msg winMsg
		for {
			ret, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if int32(ret) <= 0 {
				break
			}
			_, _, _ = procTranslateMsg.Call(uintptr(unsafe.Pointer(&msg)))
			_, _, _ = procDispatchMsg.Call(uintptr(unsafe.Pointer(&msg)))
		}

		if s.picked {
			res := proc.BuildWindowPickResult(s.pickedWin, procs)
			if s.pickedIdx >= 0 && s.pickedIdx < len(s.statuses) {
				st := s.statuses[s.pickedIdx]
				res.IsSystemCore = st.isSys
				res.AlreadyWhitelisted = st.isWL
				res.CurrentlyManaged = st.isMgd
			}
			outCh <- pickerOutcome{res: res, ok: true}
			return
		}
		outCh <- pickerOutcome{}
	}()

	hardTimeout := time.Duration(pickerTimeoutMS)*time.Millisecond + 5*time.Second
	wall := time.NewTimer(hardTimeout)
	defer wall.Stop()
	watch := time.NewTicker(1 * time.Second)
	defer watch.Stop()
	for {
		select {
		case out := <-outCh:
			return out.res, out.ok
		case <-watch.C:
			s := activePicker
			if s == nil || !s.alive.Load() || s.hwnd == 0 {
				continue
			}
			last := s.heartbeat.Load()
			if last > 0 && time.Since(time.Unix(0, last)) > pickerStallThreshold && s.closeAsked.CompareAndSwap(false, true) {
				// The overlay UI thread stopped pumping messages (e.g. wedged inside a
				// driver/Win32 call on a frozen target). Ask it to close; the hard
				// deadline below guarantees the caller is never trapped.
				_, _, _ = procPostMessage.Call(s.hwnd, wmCloseMsg, 0, 0)
			}
		case <-wall.C:
			if s := activePicker; s != nil && s.hwnd != 0 && s.closeAsked.CompareAndSwap(false, true) {
				_, _, _ = procPostMessage.Call(s.hwnd, wmCloseMsg, 0, 0)
			}
			return proc.WindowPickResult{}, false
		}
	}
}

func (s *pickerSession) initSurface() bool {
	screenDC, _, _ := procGetDC.Call(0)
	if screenDC == 0 {
		return false
	}
	memDC, _, _ := procCreateCompatibleDC.Call(screenDC)
	_, _, _ = procReleaseDC.Call(0, screenDC)
	if memDC == 0 {
		return false
	}

	var bi bitmapInfo
	bi.BmiHeader.BiSize = uint32(unsafe.Sizeof(bi.BmiHeader))
	bi.BmiHeader.BiWidth = s.vw
	bi.BmiHeader.BiHeight = -s.vh // top-down DIB so y=0 is top edge
	bi.BmiHeader.BiPlanes = 1
	bi.BmiHeader.BiBitCount = 32
	bi.BmiHeader.BiCompression = biRGB

	var bits unsafe.Pointer
	dib, _, _ := procCreateDIBSection.Call(
		memDC,
		uintptr(unsafe.Pointer(&bi)),
		dibRGBColors,
		uintptr(unsafe.Pointer(&bits)),
		0, 0,
	)
	if dib == 0 || bits == nil {
		_, _, _ = procDeleteDC.Call(memDC)
		return false
	}
	oldBmp, _, _ := procSelectObject.Call(memDC, dib)

	face := "Microsoft YaHei UI"
	if !isFontInstalled(face) {
		face = "Segoe UI"
	}
	f1 := createPickerFont(face, scalePx(14, s.dpi), 700)
	f2 := createPickerFont(face, scalePx(12, s.dpi), 400)

	s.memDC = memDC
	s.dib = dib
	s.oldBmp = oldBmp
	s.bits = bits
	s.font1 = f1
	s.font2 = f2
	return true
}

func (s *pickerSession) cleanupSurface() {
	if s.font1 != 0 {
		_, _, _ = procDeleteObject.Call(s.font1)
		s.font1 = 0
	}
	if s.font2 != 0 {
		_, _, _ = procDeleteObject.Call(s.font2)
		s.font2 = 0
	}
	if s.memDC != 0 {
		if s.oldBmp != 0 {
			_, _, _ = procSelectObject.Call(s.memDC, s.oldBmp)
			s.oldBmp = 0
		}
		if s.dib != 0 {
			_, _, _ = procDeleteObject.Call(s.dib)
			s.dib = 0
		}
		_, _, _ = procDeleteDC.Call(s.memDC)
		s.memDC = 0
	}
	s.bits = nil
}

func createPickerFont(face string, heightPx int32, weight int32) uintptr {
	var lf logFontW
	lf.LfHeight = -heightPx
	lf.LfWeight = weight
	lf.LfCharSet = 1 // DEFAULT_CHARSET
	lf.LfQuality = 5 // CLEARTYPE_QUALITY
	u16, err := syscall.UTF16FromString(face)
	if err == nil {
		copy(lf.LfFaceName[:], u16)
	}
	h, _, _ := procCreateFontW.Call(
		uintptr(lf.LfHeight), 0, 0, 0,
		uintptr(lf.LfWeight), 0, 0, 0,
		uintptr(lf.LfCharSet), 0, 0, uintptr(lf.LfQuality), 0,
		uintptr(unsafe.Pointer(&lf.LfFaceName[0])),
	)
	return h
}

func (s *pickerSession) hitTest(screenX, screenY int32) int {
	for i, w := range s.wins {
		if screenX >= w.Left && screenX < w.Right && screenY >= w.Top && screenY < w.Bottom {
			return i
		}
	}
	return -1
}

func premulBGRA(r, g, b, a uint32) uint32 {
	rp := (r * a) / 255
	gp := (g * a) / 255
	bp := (b * a) / 255
	return (a << 24) | (rp << 16) | (gp << 8) | bp
}

func (s *pickerSession) render() {
	if s.hwnd == 0 || s.bits == nil || s.vw <= 0 || s.vh <= 0 {
		return
	}
	total := int(s.vw) * int(s.vh)
	px := unsafe.Slice((*uint32)(s.bits), total)
	wInt := int(s.vw)
	hInt := int(s.vh)

	// 1. Fill full virtual desktop with ~48% dark slate dim veil.
	dimCol := premulBGRA(10, 15, 28, 122)
	for i := 0; i < total; i++ {
		px[i] = dimCol
	}

	isEn := s.lang == "en-US"
	var pillX, pillY, pillW, pillH int
	var line1, line2 string
	borderColor := premulBGRA(16, 185, 129, 255) // emerald default

	if s.hoverIdx >= 0 && s.hoverIdx < len(s.wins) {
		hw := s.wins[s.hoverIdx]
		var st pickWindowStatus
		if s.hoverIdx < len(s.statuses) {
			st = s.statuses[s.hoverIdx]
		}
		name := st.name
		if name == "" {
			name = fmt.Sprintf("PID %d", hw.PID)
		}
		isSys := st.isSys
		isWL := st.isWL
		isMgd := st.isMgd

		statusTag := ""
		switch {
		case isSys:
			borderColor = premulBGRA(245, 158, 11, 255) // amber
			statusTag = "系统默认永久保护"
			if isEn {
				statusTag = "System Core Protected"
			}
		case isWL:
			borderColor = premulBGRA(56, 189, 248, 255) // sky
			statusTag = "已在白名单"
			if isEn {
				statusTag = "Whitelisted"
			}
		case isMgd:
			borderColor = premulBGRA(16, 185, 129, 255) // emerald
			statusTag = "当前受管中"
			if isEn {
				statusTag = "Currently Managed"
			}
		default:
			borderColor = premulBGRA(16, 185, 129, 255) // emerald
			statusTag = "未保护"
			if isEn {
				statusTag = "Unprotected"
			}
		}

		// Clip window rectangle into DIB coordinates.
		x1 := int(hw.Left - s.vx)
		y1 := int(hw.Top - s.vy)
		x2 := int(hw.Right - s.vx)
		y2 := int(hw.Bottom - s.vy)
		if x1 < 0 {
			x1 = 0
		}
		if y1 < 0 {
			y1 = 0
		}
		if x2 > wInt {
			x2 = wInt
		}
		if y2 > hInt {
			y2 = hInt
		}

		// 2. Spotlight cutout: use alpha=1/255 (visually 100% transparent) so Windows
		// WS_EX_LAYERED hit-testing keeps delivering WM_MOUSEMOVE / WM_LBUTTONDOWN to the
		// overlay instead of falling through Alpha=0 pixels to the window underneath.
		for y := y1; y < y2; y++ {
			row := px[y*wInt:]
			for x := x1; x < x2; x++ {
				row[x] = 0x01000000
			}
		}

		// 3. Draw crisp 3px colored spotlight border around the cutout.
		t := int(scalePx(3, s.dpi))
		if t < 2 {
			t = 2
		}
		fillRectPremul(px, wInt, hInt, x1, y1, x2, y1+t, borderColor)
		fillRectPremul(px, wInt, hInt, x1, y2-t, x2, y2, borderColor)
		fillRectPremul(px, wInt, hInt, x1, y1, x1+t, y2, borderColor)
		fillRectPremul(px, wInt, hInt, x2-t, y1, x2, y2, borderColor)

		// Prepare HUD floating badge text.
		title := strings.TrimSpace(hw.Title)
		titleRunes := []rune(title)
		if len(titleRunes) > 36 {
			title = string(titleRunes[:36]) + "..."
		}
		wsMB := s.wsByPID[hw.PID]
		if name == "" {
			name = fmt.Sprintf("PID %d", hw.PID)
		}
		if title != "" {
			line1 = fmt.Sprintf("%s  ·  %s  ·  %.0f MB  [%s]", name, title, wsMB, statusTag)
		} else {
			line1 = fmt.Sprintf("%s  ·  %.0f MB  [%s]", name, wsMB, statusTag)
		}
		line2 = "左键选中并配置单进程 / 家族连坐  ·  右键或 ESC 取消"
		if isEn {
			line2 = "Left-click to select (Single / Family Suite)  ·  Right-click or ESC to cancel"
		}

		pillW = int(scalePx(540, s.dpi))
		pillH = int(scalePx(56, s.dpi))
		if pillW > x2-x1 && x2-x1 > int(scalePx(280, s.dpi)) {
			// keep readable minimum width
		}
		if pillW > wInt-24 {
			pillW = wInt - 24
		}
		pillX = x1 + int(scalePx(8, s.dpi))
		if pillX+pillW > wInt-12 {
			pillX = wInt - pillW - 12
		}
		if pillX < 12 {
			pillX = 12
		}
		pillY = y1 - pillH - int(scalePx(8, s.dpi))
		if pillY < 12 {
			pillY = y1 + int(scalePx(10, s.dpi))
		}
	} else {
		line1 = "窗口级白名单拾取模式"
		line2 = "将鼠标移至目标窗口上并左键点击  ·  右键或 ESC 取消"
		if isEn {
			line1 = "Window Whitelist Picker"
			line2 = "Hover any window and left-click to select  ·  Right-click or ESC to cancel"
		}
		pillW = int(scalePx(430, s.dpi))
		pillH = int(scalePx(56, s.dpi))
		pillX = (wInt - pillW) / 2
		pillY = int(scalePx(34, s.dpi))
	}

	// Draw solid dark HUD pill background and border.
	pillBg := premulBGRA(15, 23, 42, 240)
	fillRectPremul(px, wInt, hInt, pillX, pillY, pillX+pillW, pillY+pillH, pillBg)
	fillRectPremul(px, wInt, hInt, pillX, pillY, pillX+pillW, pillY+2, borderColor)
	fillRectPremul(px, wInt, hInt, pillX, pillY+pillH-2, pillX+pillW, pillY+pillH, borderColor)
	fillRectPremul(px, wInt, hInt, pillX, pillY, pillX+2, pillY+pillH, borderColor)
	fillRectPremul(px, wInt, hInt, pillX+pillW-2, pillY, pillX+pillW, pillY+pillH, borderColor)

	// Draw crisp text via GDI, then restore non-zero alpha on pixels GDI touched.
	padX := int32(scalePx(14, s.dpi))
	_, _, _ = procSetBkMode.Call(s.memDC, 1) // TRANSPARENT
	if s.font1 != 0 {
		oldF, _, _ := procSelectObject.Call(s.memDC, s.font1)
		_, _, _ = procSetTextColor.Call(s.memDC, 0x00FFFFFF)
		r1 := winRect{
			Left:   int32(pillX) + padX,
			Top:    int32(pillY) + scalePx(8, s.dpi),
			Right:  int32(pillX+pillW) - padX,
			Bottom: int32(pillY) + scalePx(30, s.dpi),
		}
		t1 := mustUTF16(line1)
		_, _, _ = procDrawTextW.Call(s.memDC, uintptr(unsafe.Pointer(t1)), ^uintptr(0), uintptr(unsafe.Pointer(&r1)), dtSingleLine|dtVCenter|dtLeft|dtEndEllipsis)
		_, _, _ = procSelectObject.Call(s.memDC, oldF)
	}
	if s.font2 != 0 {
		oldF, _, _ := procSelectObject.Call(s.memDC, s.font2)
		_, _, _ = procSetTextColor.Call(s.memDC, 0x00E2D5C5) // soft cool slate (BGR)
		r2 := winRect{
			Left:   int32(pillX) + padX,
			Top:    int32(pillY) + scalePx(30, s.dpi),
			Right:  int32(pillX+pillW) - padX,
			Bottom: int32(pillY+pillH) - scalePx(7, s.dpi),
		}
		t2 := mustUTF16(line2)
		_, _, _ = procDrawTextW.Call(s.memDC, uintptr(unsafe.Pointer(t2)), ^uintptr(0), uintptr(unsafe.Pointer(&r2)), dtSingleLine|dtVCenter|dtLeft|dtEndEllipsis)
		_, _, _ = procSelectObject.Call(s.memDC, oldF)
	}

	// GDI writes alpha=0 on text glyphs inside a 32-bit DIB; restore solid alpha inside the pill.
	py1, py2 := pillY, pillY+pillH
	px1, px2 := pillX, pillX+pillW
	if py1 < 0 {
		py1 = 0
	}
	if py2 > hInt {
		py2 = hInt
	}
	if px1 < 0 {
		px1 = 0
	}
	if px2 > wInt {
		px2 = wInt
	}
	for y := py1; y < py2; y++ {
		row := px[y*wInt:]
		for x := px1; x < px2; x++ {
			row[x] |= 0xFF000000
		}
	}

	// Present via UpdateLayeredWindow (AC_SRC_OVER | AC_SRC_ALPHA).
	dstPt := winPoint{X: s.vx, Y: s.vy}
	srcPt := winPoint{X: 0, Y: 0}
	sz := winSize{Cx: s.vw, Cy: s.vh}
	bf := blendFunction{BlendOp: 0, BlendFlags: 0, SourceConstantAlpha: 255, AlphaFormat: 1}
	_, _, _ = procUpdateLayeredWindow.Call(
		s.hwnd,
		0,
		uintptr(unsafe.Pointer(&dstPt)),
		uintptr(unsafe.Pointer(&sz)),
		s.memDC,
		uintptr(unsafe.Pointer(&srcPt)),
		0,
		uintptr(unsafe.Pointer(&bf)),
		ulwAlpha,
	)
}

func fillRectPremul(px []uint32, w, h, x1, y1, x2, y2 int, col uint32) {
	if x1 < 0 {
		x1 = 0
	}
	if y1 < 0 {
		y1 = 0
	}
	if x2 > w {
		x2 = w
	}
	if y2 > h {
		y2 = h
	}
	for y := y1; y < y2; y++ {
		row := px[y*w:]
		for x := x1; x < x2; x++ {
			row[x] = col
		}
	}
}

func pickerWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	s := activePicker
	switch msg {
	case wmNcHitTest:
		return htClient

	case wmSetCursor:
		crossCursor, _, _ := procLoadCursorW.Call(0, idcCross)
		_, _, _ = procSetCursorWin.Call(crossCursor)
		return 1

	case wmMouseMove:
		if s != nil {
			var pt winPoint
			if ok, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt))); ok != 0 {
				idx := s.hitTest(pt.X, pt.Y)
				if idx != s.hoverIdx {
					s.hoverIdx = idx
					s.render()
				}
			}
		}
		return 0

	case wmLButtonDown:
		if s != nil && s.hoverIdx >= 0 && s.hoverIdx < len(s.wins) {
			s.picked = true
			s.pickedIdx = s.hoverIdx
			s.pickedWin = s.wins[s.hoverIdx]
			_, _, _ = procKillTimer.Call(hwnd, pickerTimeoutTimerID)
			_, _, _ = procDestroyWindow.Call(hwnd)
		}
		return 0

	case wmRButtonDown:
		_, _, _ = procKillTimer.Call(hwnd, pickerTimeoutTimerID)
		_, _, _ = procDestroyWindow.Call(hwnd)
		return 0

	case wmKeyDown:
		if wParam == vkEscape {
			_, _, _ = procKillTimer.Call(hwnd, pickerTimeoutTimerID)
			_, _, _ = procDestroyWindow.Call(hwnd)
			return 0
		}

	case wmKillFocus:
		_, _, _ = procKillTimer.Call(hwnd, pickerTimeoutTimerID)
		_, _, _ = procDestroyWindow.Call(hwnd)
		return 0

	case wmTimer:
		if s != nil && wParam == pickerHeartbeatTimerID {
			s.heartbeat.Store(time.Now().UnixNano())
			return 0
		}
		if wParam == pickerTimeoutTimerID {
			_, _, _ = procKillTimer.Call(hwnd, pickerTimeoutTimerID)
			_, _, _ = procDestroyWindow.Call(hwnd)
			return 0
		}

	case wmDestroy:
		_, _, _ = procKillTimer.Call(hwnd, pickerTimeoutTimerID)
		_, _, _ = procKillTimer.Call(hwnd, pickerHeartbeatTimerID)
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	}

	ret, _, _ := procDefWindowProc.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}
