//go:build windows

// Package notewin shows sticky notes as windows on the Windows desktop.
//
// Each note window is a borderless Win32 window holding a WebView2 that
// loads the note page from the panel (web/note.html); the page edits the
// note through the panel's note API. All windows share one WebView2
// environment (one browser process, one profile in the data directory); a
// closed window's WebView2 is destroyed. The windows follow the server's
// state (notes.Backend): the host opens, closes and pins windows to match
// NoteWindows whenever NoteChanges fires, and reports where the user moved
// them. Everything runs on one UI thread with its own message loop.
package notewin

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"unsafe"

	"github.com/wailsapp/go-webview2/pkg/combridge"
	"github.com/wailsapp/go-webview2/webviewloader"
	"golang.org/x/sys/windows"

	"fdsync/internal/notes"
)

var (
	user32                           = windows.NewLazySystemDLL("user32.dll")
	procRegisterClassExW             = user32.NewProc("RegisterClassExW")
	procCreateWindowExW              = user32.NewProc("CreateWindowExW")
	procDefWindowProcW               = user32.NewProc("DefWindowProcW")
	procDestroyWindow                = user32.NewProc("DestroyWindow")
	procShowWindow                   = user32.NewProc("ShowWindow")
	procSetWindowPos                 = user32.NewProc("SetWindowPos")
	procGetMessageW                  = user32.NewProc("GetMessageW")
	procTranslateMessage             = user32.NewProc("TranslateMessage")
	procDispatchMessageW             = user32.NewProc("DispatchMessageW")
	procPostMessageW                 = user32.NewProc("PostMessageW")
	procPostQuitMessage              = user32.NewProc("PostQuitMessage")
	procGetClientRect                = user32.NewProc("GetClientRect")
	procGetWindowRect                = user32.NewProc("GetWindowRect")
	procReleaseCapture               = user32.NewProc("ReleaseCapture")
	procSetForegroundWindow          = user32.NewProc("SetForegroundWindow")
	procGetForegroundWindow          = user32.NewProc("GetForegroundWindow")
	procLoadCursorW                  = user32.NewProc("LoadCursorW")
	procGetCursorPos                 = user32.NewProc("GetCursorPos")
	procMonitorFromRect              = user32.NewProc("MonitorFromRect")
	procGetMonitorInfoW              = user32.NewProc("GetMonitorInfoW")
	procGetDpiForWindow              = user32.NewProc("GetDpiForWindow")
	procSetThreadDpiAwarenessContext = user32.NewProc("SetThreadDpiAwarenessContext")
	procFillRect                     = user32.NewProc("FillRect")
	procMessageBoxW                  = user32.NewProc("MessageBoxW")

	gdi32                = windows.NewLazySystemDLL("gdi32.dll")
	procCreateSolidBrush = gdi32.NewProc("CreateSolidBrush")
	procDeleteObject     = gdi32.NewProc("DeleteObject")

	shcore               = windows.NewLazySystemDLL("shcore.dll")
	procGetDpiForMonitor = shcore.NewProc("GetDpiForMonitor")

	dwmapi                           = windows.NewLazySystemDLL("dwmapi.dll")
	procDwmSetWindowAttribute        = dwmapi.NewProc("DwmSetWindowAttribute")
	procDwmExtendFrameIntoClientArea = dwmapi.NewProc("DwmExtendFrameIntoClientArea")

	procCoInitializeEx = ole32.NewProc("CoInitializeEx")

	shell32           = windows.NewLazySystemDLL("shell32.dll")
	procShellExecuteW = shell32.NewProc("ShellExecuteW")
)

const (
	wsPopup        = 0x80000000
	wsThickFrame   = 0x00040000
	wsClipChildren = 0x02000000
	wsExToolWindow = 0x00000080
	wsExTopmost    = 0x00000008

	wmDestroy       = 0x0002
	wmMove          = 0x0003
	wmSize          = 0x0005
	wmActivate      = 0x0006
	wmClose         = 0x0010
	wmEraseBkgnd    = 0x0014
	wmGetMinMaxInfo = 0x0024
	wmNCCalcSize    = 0x0083
	wmNCLButtonDown = 0x00A1
	wmExitSizeMove  = 0x0232
	wmDPIChanged    = 0x02E0
	wmApp           = 0x8000

	wmRun       = wmApp + 1 // run queued jobs
	wmReconcile = wmApp + 2 // match the windows to the server's state
	wmQuit      = wmApp + 3

	swShowNormal     = 1
	swShowNoActivate = 4
	swShow           = 5

	swpNoSize       = 0x0001
	swpNoMove       = 0x0002
	swpNoZOrder     = 0x0004
	swpNoActivate   = 0x0010
	swpFrameChanged = 0x0020

	htCaption = 2

	monitorDefaultToNull    = 0
	monitorDefaultToNearest = 2

	mbIconWarning   = 0x30
	mbSetForeground = 0x10000
)

var (
	hwndTopmost   = ^uintptr(0) // -1
	hwndNoTopmost = ^uintptr(1) // -2
	hwndMessage   = ^uintptr(2) // -3
	dpiPerMonitor = ^uintptr(3) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 (-4)
	resizeEdges   = map[string]uintptr{"w": 10, "e": 11, "n": 12, "nw": 13, "ne": 14, "s": 15, "sw": 16, "se": 17}
)

type rect struct{ Left, Top, Right, Bottom int32 }

type point struct{ X, Y int32 }

type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type msgT struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
	Private uint32
}

type minMaxInfo struct {
	Reserved, MaxSize, MaxPosition, MinTrackSize, MaxTrackSize point
}

type monitorInfo struct {
	Size    uint32
	Monitor rect
	Work    rect
	Flags   uint32
}

type margins struct{ Left, Right, Top, Bottom int32 }

// host owns the note windows. Its fields belong to the UI thread, except
// jobs (mu).
type host struct {
	b       notes.Backend
	log     *slog.Logger
	dataDir string
	hinst   uintptr
	class   *uint16
	msgWnd  uintptr // message-only window: wakes the UI thread

	mu   sync.Mutex
	jobs []func()

	env       uintptr // ICoreWebView2Environment, shared by all windows
	envBusy   bool
	envErr    error
	envDone   *envCompleted // kept alive while the loader holds it
	wins      map[string]*noteWin
	byHwnd    map[uintptr]*noteWin
	creating  *noteWin          // the window inside CreateWindowExW
	seenFocus map[string]uint64 // Focus values already acted on
	quitting  bool
}

// theHost is how the window procedure finds the host (one per process).
var theHost *host

// Start shows the note windows until stop is called.
func Start(b notes.Backend, dataDir string, log *slog.Logger) (stop func()) {
	h := &host{b: b, log: log, dataDir: dataDir, wins: map[string]*noteWin{},
		byHwnd: map[uintptr]*noteWin{}, seenFocus: map[string]uint64{}}
	ready := make(chan error, 1)
	go h.run(ready)
	if err := <-ready; err != nil {
		log.Error("note windows", "err", err)
		return func() {}
	}
	changes, unsubscribe := b.NoteChanges()
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-done:
				return
			case <-changes:
				h.post(wmReconcile)
			}
		}
	}()
	h.post(wmReconcile) // windows that were open when the server stopped
	var once sync.Once
	return func() {
		once.Do(func() {
			unsubscribe()
			close(done)
			h.post(wmQuit)
		})
	}
}

func (h *host) post(msg uintptr) {
	procPostMessageW.Call(h.msgWnd, msg, 0, 0)
}

// do runs f on the UI thread.
func (h *host) do(f func()) {
	h.mu.Lock()
	h.jobs = append(h.jobs, f)
	h.mu.Unlock()
	h.post(wmRun)
}

func (h *host) run(ready chan<- error) {
	runtime.LockOSThread() // for good: the windows and COM live on this thread
	defer func() {
		if r := recover(); r != nil {
			h.log.Error("note windows stopped", "panic", r)
		}
	}()
	procCoInitializeEx.Call(0, 2) // COINIT_APARTMENTTHREADED, as WebView2 wants
	if procSetThreadDpiAwarenessContext.Find() == nil {
		procSetThreadDpiAwarenessContext.Call(dpiPerMonitor)
	}
	var mod windows.Handle
	if err := windows.GetModuleHandleEx(0, nil, &mod); err != nil {
		ready <- err
		return
	}
	h.hinst = uintptr(mod)
	h.class, _ = windows.UTF16PtrFromString("fdsyncNote")
	cursor, _, _ := procLoadCursorW.Call(0, 32512) // IDC_ARROW
	wc := wndClassEx{WndProc: windows.NewCallback(wndProc), Instance: h.hinst, Cursor: cursor, ClassName: h.class}
	wc.Size = uint32(unsafe.Sizeof(wc))
	if r, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		ready <- fmt.Errorf("RegisterClassEx: %w", err)
		return
	}
	theHost = h
	w, _, err := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(h.class)), 0, 0, 0, 0, 0, 0, hwndMessage, 0, h.hinst, 0)
	if w == 0 {
		ready <- fmt.Errorf("CreateWindowEx: %w", err)
		return
	}
	h.msgWnd = w
	ready <- nil

	var m msgT
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func wndProc(hwnd, msg, wp, lp uintptr) uintptr {
	if h := theHost; h != nil {
		if hwnd == h.msgWnd && h.msgWnd != 0 {
			switch msg {
			case wmRun:
				h.mu.Lock()
				jobs := h.jobs
				h.jobs = nil
				h.mu.Unlock()
				for _, f := range jobs {
					f()
				}
				return 0
			case wmReconcile:
				h.reconcile()
				return 0
			case wmQuit:
				h.quit()
				return 0
			}
		} else {
			w := h.byHwnd[hwnd]
			if w == nil && h.creating != nil {
				w = h.creating // messages sent during CreateWindowExW
				w.hwnd = hwnd
				h.byHwnd[hwnd] = w
			}
			if w != nil {
				if r, ok := w.handle(msg, wp, lp); ok {
					return r
				}
			}
		}
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wp, lp)
	return r
}

// ---------------------------------------------------------------- the shared environment

type envCompleted struct{ h *host }

func (e *envCompleted) EnvironmentCompleted(hr webviewloader.HRESULT, env *webviewloader.ICoreWebView2Environment) webviewloader.HRESULT {
	h := e.h
	h.envBusy = false
	if hr < 0 || env == nil {
		h.envFailed(fmt.Errorf("creating the WebView2 environment: HRESULT 0x%08x", uint32(hr)))
		return 0
	}
	h.env = uintptr(unsafe.Pointer(env))
	addRef(h.env)
	for _, w := range h.wins {
		if w.ctrl == 0 && !w.ctrlPending {
			w.createController()
		}
	}
	return 0
}

// ensureEnv starts creating the environment (once).
func (h *host) ensureEnv() {
	if h.env != 0 || h.envBusy || h.envErr != nil {
		return
	}
	h.envBusy = true
	h.envDone = &envCompleted{h}
	err := func() (err error) {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("%v", r)
			}
		}()
		return webviewloader.CreateCoreWebView2EnvironmentWithOptions(h.envDone,
			webviewloader.WithUserDataFolder(filepath.Join(h.dataDir, "webview2")))
	}()
	if err != nil {
		h.envBusy = false
		h.envFailed(err)
	}
}

// envFailed gives up on note windows until the server restarts (most
// likely the WebView2 Runtime isn't installed) and says so once.
func (h *host) envFailed(err error) {
	h.envErr = err
	h.log.Error("sticky notes need the Microsoft Edge WebView2 Runtime", "err", err)
	for _, w := range h.wins {
		h.destroy(w)
	}
	text, _ := windows.UTF16PtrFromString("便签窗口需要 Microsoft Edge WebView2 Runtime，请安装后重启 fdsync：\n" +
		"Sticky notes need the Microsoft Edge WebView2 Runtime; install it and restart fdsync:\n\n" +
		"https://developer.microsoft.com/microsoft-edge/webview2/\n\n" + err.Error())
	caption, _ := windows.UTF16PtrFromString("fdsync")
	go func() {
		procMessageBoxW.Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(caption)), mbIconWarning|mbSetForeground)
	}()
}

// ---------------------------------------------------------------- matching the server's state

func (h *host) reconcile() {
	if h.quitting {
		return
	}
	want := h.b.NoteWindows()
	if len(want) > 0 {
		h.ensureEnv()
	}
	if h.envErr != nil {
		return
	}
	keep := map[string]bool{}
	for _, win := range want {
		keep[win.ID] = true
		w := h.wins[win.ID]
		if w == nil {
			h.open(win)
			continue
		}
		if w.topmost != win.Topmost {
			w.topmost = win.Topmost
			w.applyTopmost()
		}
		if win.Focus > h.seenFocus[win.ID] {
			h.seenFocus[win.ID] = win.Focus
			w.bringToFront()
		}
	}
	for id, w := range h.wins {
		if !keep[id] {
			h.destroy(w)
		}
	}
}

func (h *host) quit() {
	h.quitting = true
	for _, w := range h.wins {
		h.destroy(w)
	}
	release(h.env)
	h.env = 0
	procPostQuitMessage.Call(0)
}

// open creates a window for a note.
func (h *host) open(win notes.Window) {
	w := &noteWin{h: h, id: win.ID, topmost: win.Topmost, color: parseColor(win.Color)}
	b, placed := h.place(win)
	w.brush, _, _ = procCreateSolidBrush.Call(uintptr(w.color[0]) | uintptr(w.color[1])<<8 | uintptr(w.color[2])<<16)
	ex := uintptr(wsExToolWindow) // not in the taskbar or Alt+Tab
	if win.Topmost {
		ex |= wsExTopmost
	}
	title, _ := windows.UTF16PtrFromString("fdsync note")
	h.creating = w
	hwnd, _, err := procCreateWindowExW.Call(ex, uintptr(unsafe.Pointer(h.class)), uintptr(unsafe.Pointer(title)),
		wsPopup|wsThickFrame|wsClipChildren, uintptr(b.X), uintptr(b.Y), uintptr(b.W), uintptr(b.H), 0, 0, h.hinst, 0)
	h.creating = nil
	if hwnd == 0 {
		h.log.Error("note window", "note", win.ID, "err", err)
		procDeleteObject.Call(w.brush)
		return
	}
	w.hwnd = hwnd
	h.byHwnd[hwnd] = w
	h.wins[win.ID] = w

	// Rounded corners on Windows 11, and the shadow of a framed window.
	corner := int32(2) // DWMWCP_ROUND
	procDwmSetWindowAttribute.Call(hwnd, 33, uintptr(unsafe.Pointer(&corner)), 4)
	m := margins{1, 1, 1, 1}
	procDwmExtendFrameIntoClientArea.Call(hwnd, uintptr(unsafe.Pointer(&m)))
	procSetWindowPos.Call(hwnd, 0, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoZOrder|swpNoActivate|swpFrameChanged)

	if !placed {
		h.b.SetNoteBounds(win.ID, b)
	}
	if win.Focus > h.seenFocus[win.ID] {
		h.seenFocus[win.ID] = win.Focus
		w.bringToFront()
	} else {
		procShowWindow.Call(hwnd, swShowNoActivate)
	}
	if h.env != 0 {
		w.createController()
	}
}

// workArea is a monitor's screen without the taskbar.
func workArea(mon uintptr) rect {
	mi := monitorInfo{}
	mi.Size = uint32(unsafe.Sizeof(mi))
	procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi)))
	return mi.Work
}

// place returns where a window goes (placed = false: somewhere else than
// win.Bounds, to be saved): where it was, kept inside the screen; if it is
// on no screen or has no place yet, at the mouse pointer, at the default size.
func (h *host) place(win notes.Window) (b notes.Bounds, placed bool) {
	if b = win.Bounds; b.W > 0 && b.H > 0 {
		r := rect{int32(b.X), int32(b.Y), int32(b.X + b.W), int32(b.Y + b.H)}
		mon, _, _ := procMonitorFromRect.Call(uintptr(unsafe.Pointer(&r)), monitorDefaultToNearest)
		work := workArea(mon)
		if work.Right > work.Left && b.X+b.W > int(work.Right) {
			// A note made with another's + goes to its right (internal/server,
			// apiNoteCreate); no room there: to its left.
			for _, o := range h.wins {
				if or, ok := o.windowRect(); ok && int(or.Right)+12 == b.X && int(or.Top) == b.Y {
					b.X = int(or.Left) - 12 - b.W
				}
			}
		}
		r = rect{int32(b.X), int32(b.Y), int32(b.X + b.W), int32(b.Y + b.H)}
		if mon, _, _ = procMonitorFromRect.Call(uintptr(unsafe.Pointer(&r)), monitorDefaultToNull); mon != 0 {
			if work = workArea(mon); work.Right > work.Left {
				b.W, b.H = min(b.W, int(work.Right-work.Left)), min(b.H, int(work.Bottom-work.Top))
				b.X = max(int(work.Left), min(b.X, int(work.Right)-b.W))
				b.Y = max(int(work.Top), min(b.Y, int(work.Bottom)-b.H))
			}
			return b, b == win.Bounds
		}
		b = notes.Bounds{}
	}
	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	at := rect{pt.X, pt.Y, pt.X + 1, pt.Y + 1}
	mon, _, _ := procMonitorFromRect.Call(uintptr(unsafe.Pointer(&at)), monitorDefaultToNearest)
	dpi := uint32(96)
	if procGetDpiForMonitor.Find() == nil {
		var dx, dy uint32
		if r, _, _ := procGetDpiForMonitor.Call(mon, 0, uintptr(unsafe.Pointer(&dx)), uintptr(unsafe.Pointer(&dy))); r == 0 && dx > 0 {
			dpi = dx
		}
	}
	dw, dh := h.b.NoteDefaultSize()
	b.W, b.H = dw*int(dpi)/96, dh*int(dpi)/96
	b.X, b.Y = int(pt.X)-b.W/2, int(pt.Y)-b.H/2
	step := 28 * int(dpi) / 96
	for range 20 { // cascade over windows at the same place
		taken := false
		for _, o := range h.wins {
			if r, ok := o.windowRect(); ok && int(r.Left) == b.X && int(r.Top) == b.Y {
				taken = true
			}
		}
		if !taken {
			break
		}
		b.X += step
		b.Y += step
	}
	if work := workArea(mon); work.Right > work.Left {
		b.X = max(int(work.Left), min(b.X, int(work.Right)-b.W))
		b.Y = max(int(work.Top), min(b.Y, int(work.Bottom)-b.H))
	}
	return b, false
}

func (h *host) destroy(w *noteWin) {
	if w.destroyed {
		return
	}
	w.destroyed = true
	delete(h.wins, w.id)
	if w.ctrl != 0 {
		comCall(w.ctrl, ctrlClose)
		release(w.view)
		release(w.ctrl)
		w.ctrl, w.view = 0, 0
	}
	for _, c := range w.handlers {
		_ = c.Close()
	}
	w.handlers = nil
	if !w.ctrlPending && w.ctrlDone != nil {
		_ = w.ctrlDone.Close()
		w.ctrlDone = nil
	}
	procDestroyWindow.Call(w.hwnd)
	delete(h.byHwnd, w.hwnd)
	procDeleteObject.Call(w.brush)
}

// ---------------------------------------------------------------- one window

type noteWin struct {
	h       *host
	id      string
	hwnd    uintptr
	topmost bool
	color   [3]uint8
	brush   uintptr

	ctrl        uintptr // ICoreWebView2Controller
	view        uintptr // ICoreWebView2
	ctrlPending bool
	ctrlDone    *combridge.ComObject[controllerCompletedHandler]
	handlers    []io.Closer
	origin      string // the panel: navigation stays there
	destroyed   bool
}

func parseColor(s string) [3]uint8 {
	if v, err := strconv.ParseUint(strings.TrimPrefix(s, "#"), 16, 32); err == nil && len(s) == 7 {
		return [3]uint8{uint8(v >> 16), uint8(v >> 8), uint8(v)}
	}
	return [3]uint8{0xff, 0xf6, 0xbf}
}

func (w *noteWin) windowRect() (rect, bool) {
	var r rect
	ok, _, _ := procGetWindowRect.Call(w.hwnd, uintptr(unsafe.Pointer(&r)))
	return r, ok != 0
}

func (w *noteWin) applyTopmost() {
	after := hwndNoTopmost
	if w.topmost {
		after = hwndTopmost
	}
	procSetWindowPos.Call(w.hwnd, after, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
}

func (w *noteWin) bringToFront() {
	procShowWindow.Call(w.hwnd, swShow)
	procSetForegroundWindow.Call(w.hwnd)
	if !w.topmost { // to the top of the normal windows
		procSetWindowPos.Call(w.hwnd, 0, 0, 0, 0, 0, swpNoMove|swpNoSize)
	}
	w.focusView()
}

func (w *noteWin) focusView() {
	if w.ctrl != 0 {
		comCall(w.ctrl, ctrlMoveFocus, 0) // COREWEBVIEW2_MOVE_FOCUS_REASON_PROGRAMMATIC
	}
}

func (w *noteWin) resizeView() {
	if w.ctrl == 0 {
		return
	}
	var r rect
	procGetClientRect.Call(w.hwnd, uintptr(unsafe.Pointer(&r)))
	putBounds(w.ctrl, r)
}

func (w *noteWin) saveBounds() {
	if r, ok := w.windowRect(); ok {
		w.h.b.SetNoteBounds(w.id, notes.Bounds{X: int(r.Left), Y: int(r.Top), W: int(r.Right - r.Left), H: int(r.Bottom - r.Top)})
	}
}

func (w *noteWin) handle(msg, wp, lp uintptr) (uintptr, bool) {
	switch msg {
	case wmNCCalcSize:
		if wp != 0 {
			return 0, true // no frame: the page draws everything (resizing still works)
		}
	case wmEraseBkgnd:
		var r rect
		procGetClientRect.Call(w.hwnd, uintptr(unsafe.Pointer(&r)))
		procFillRect.Call(wp, uintptr(unsafe.Pointer(&r)), w.brush)
		return 1, true
	case wmSize:
		w.resizeView()
		return 0, true
	case wmMove:
		if w.ctrl != 0 {
			comCall(w.ctrl, ctrlNotifyParentPositionChanged)
		}
	case wmExitSizeMove:
		w.saveBounds()
	case wmDPIChanged:
		r := (*rect)(unsafe.Pointer(lp))
		procSetWindowPos.Call(w.hwnd, 0, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top),
			swpNoZOrder|swpNoActivate)
		w.saveBounds()
		return 0, true
	case wmGetMinMaxInfo:
		dpi, _, _ := procGetDpiForWindow.Call(w.hwnd)
		if dpi == 0 {
			dpi = 96
		}
		mmi := (*minMaxInfo)(unsafe.Pointer(lp))
		mmi.MinTrackSize = point{int32(180 * dpi / 96), int32(120 * dpi / 96)}
		return 0, true
	case wmActivate:
		if wp&0xffff != 0 {
			w.focusView()
		}
	case wmClose: // Alt+F4: close (hide) the note, as its × button does
		id := w.id
		go w.h.b.HideNote(id)
		return 0, true
	}
	return 0, false
}

// createController puts a WebView2 into the window.
func (w *noteWin) createController() {
	w.ctrlPending = true
	w.ctrlDone = combridge.New[controllerCompletedHandler](w)
	if err := hresult(comCall(w.h.env, envCreateController, w.hwnd, w.ctrlDone.Ref()), "CreateCoreWebView2Controller"); err != nil {
		w.ctrlPending = false
		w.h.log.Error("note window", "note", w.id, "err", err)
	}
}

// ControllerCompleted implements controllerCompletedHandler.
func (w *noteWin) ControllerCompleted(hr, ctrl uintptr) uintptr {
	w.ctrlPending = false
	if done := w.ctrlDone; done != nil {
		w.ctrlDone = nil
		w.h.do(func() { _ = done.Close() }) // not from inside its own callback
	}
	if w.destroyed {
		if int32(hr) >= 0 && ctrl != 0 {
			comCall(ctrl, ctrlClose)
		}
		return 0
	}
	if int32(hr) < 0 || ctrl == 0 {
		w.h.log.Error("note window: WebView2", "note", w.id, "hresult", fmt.Sprintf("0x%08x", uint32(hr)))
		return 0
	}
	if err := w.setUp(ctrl); err != nil {
		w.h.log.Error("note window: WebView2", "note", w.id, "err", err)
	}
	return 0
}

func (w *noteWin) setUp(ctrl uintptr) error {
	addRef(ctrl)
	w.ctrl = ctrl
	var view uintptr
	if err := hresult(comCall(ctrl, ctrlGetCoreWebView2, uintptr(unsafe.Pointer(&view))), "get_CoreWebView2"); err != nil {
		return err
	}
	if view == 0 {
		return errors.New("get_CoreWebView2: nil")
	}
	w.view = view

	var set uintptr
	if comCall(view, wvGetSettings, uintptr(unsafe.Pointer(&set))) == 0 && set != 0 {
		putBool(set, setPutAreDevToolsEnabled, false)
		putBool(set, setPutIsStatusBarEnabled, false)
		putBool(set, setPutIsZoomControlEnabled, false)
		putBool(set, setPutIsBuiltInErrorPageEnabled, true)
		release(set)
	}
	if c2, err := queryInterface(ctrl, iidController2); err == nil {
		comCall(c2, ctrl2PutDefaultBackgroundColor, colorArg(w.color[0], w.color[1], w.color[2]))
		release(c2)
	}

	var tok eventToken
	msg := combridge.New[webMessageHandler](w)
	nav := combridge.New[navigationStartingHandler](w)
	nw := combridge.New[newWindowHandler](w)
	w.handlers = append(w.handlers, msg, nav, nw)
	if err := hresult(comCall(view, wvAddWebMessageReceived, msg.Ref(), uintptr(unsafe.Pointer(&tok))), "add_WebMessageReceived"); err != nil {
		return err
	}
	if err := hresult(comCall(view, wvAddNavigationStarting, nav.Ref(), uintptr(unsafe.Pointer(&tok))), "add_NavigationStarting"); err != nil {
		return err
	}
	if err := hresult(comCall(view, wvAddNewWindowRequested, nw.Ref(), uintptr(unsafe.Pointer(&tok))), "add_NewWindowRequested"); err != nil {
		return err
	}

	w.resizeView()
	putBool(ctrl, ctrlPutIsVisible, true)
	if fg, _, _ := procGetForegroundWindow.Call(); fg == w.hwnd {
		w.focusView()
	}
	return w.navigate()
}

// navigate loads the note page, signing the window in again.
func (w *noteWin) navigate() error {
	u, err := w.h.b.NoteWindowURL(w.id)
	if err != nil {
		return err
	}
	if pu, err := url.Parse(u); err == nil {
		w.origin = pu.Scheme + "://" + pu.Host
	}
	p, err := windows.UTF16PtrFromString(u)
	if err != nil {
		return err
	}
	return hresult(comCall(w.view, wvNavigate, uintptr(unsafe.Pointer(p))), "Navigate")
}

// WebMessageReceived implements webMessageHandler: what the page asks of
// its window (window.chrome.webview.postMessage(JSON string)).
func (w *noteWin) WebMessageReceived(_, args uintptr) uintptr {
	var m struct {
		T    string `json:"t"`
		Edge string `json:"edge"`
		URL  string `json:"url"`
	}
	if json.Unmarshal([]byte(getString(args, msgTryGetWebMessageAsString)), &m) != nil {
		return 0
	}
	switch m.T {
	case "drag": // the mouse went down on the title bar
		procReleaseCapture.Call()
		procPostMessageW.Call(w.hwnd, wmNCLButtonDown, htCaption, 0)
	case "resize": // ... on an edge
		if ht, ok := resizeEdges[m.Edge]; ok {
			procReleaseCapture.Call()
			procPostMessageW.Call(w.hwnd, wmNCLButtonDown, ht, 0)
		}
	case "reauth": // the session ended (e.g. the panel password changed)
		w.h.do(func() {
			if !w.destroyed && w.view != 0 {
				if err := w.navigate(); err != nil {
					w.h.log.Error("note window", "note", w.id, "err", err)
				}
			}
		})
	case "open":
		openExternal(m.URL)
	}
	return 0
}

// NavigationStarting implements navigationStartingHandler: the window
// stays on the panel; links open in the browser.
func (w *noteWin) NavigationStarting(_, args uintptr) uintptr {
	u := getString(args, navGetURI)
	if u == "about:blank" || (w.origin != "" && (u == w.origin || strings.HasPrefix(u, w.origin+"/"))) {
		return 0
	}
	putBool(args, navPutCancel, true)
	openExternal(u)
	return 0
}

// NewWindowRequested implements newWindowHandler: links meant for a new
// window (a note's links) open in the browser.
func (w *noteWin) NewWindowRequested(_, args uintptr) uintptr {
	u := getString(args, nwGetURI)
	putBool(args, nwPutHandled, true)
	openExternal(u)
	return 0
}

// openExternal opens web and mail links with the default program; nothing
// else (no files, no other schemes).
func openExternal(raw string) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "mailto") {
		return
	}
	verb, _ := windows.UTF16PtrFromString("open")
	target, err := windows.UTF16PtrFromString(u.String())
	if err != nil {
		return
	}
	go func() { // the closure keeps the strings alive for the call
		procShellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(target)), 0, 0, swShowNormal)
	}()
}
