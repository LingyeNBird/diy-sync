//go:build windows

package notewin

// A small WebView2 binding: the few methods note windows need, called by
// their place in the vtable (as in WebView2.h, starting after IUnknown's
// QueryInterface 0, AddRef 1, Release 2), and the event handlers we
// implement, through go-webview2's combridge. go-webview2's own Chromium
// type isn't used: it makes an environment per window and exits the
// process on any error.

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"

	"github.com/wailsapp/go-webview2/pkg/combridge"
	"golang.org/x/sys/windows"
)

// Vtable slots.
const (
	slotAddRef  = 1
	slotRelease = 2

	// ICoreWebView2Environment
	envCreateController = 3

	// ICoreWebView2Controller (+ ICoreWebView2Controller2)
	ctrlPutIsVisible                = 4
	ctrlPutBounds                   = 6
	ctrlMoveFocus                   = 12
	ctrlNotifyParentPositionChanged = 23
	ctrlClose                       = 24
	ctrlGetCoreWebView2             = 25
	ctrl2PutDefaultBackgroundColor  = 27

	// ICoreWebView2
	wvGetSettings           = 3
	wvNavigate              = 5
	wvAddNavigationStarting = 7
	wvAddWebMessageReceived = 34
	wvAddNewWindowRequested = 44

	// ICoreWebView2Settings
	setPutIsStatusBarEnabled            = 10
	setPutAreDevToolsEnabled            = 12
	setPutAreDefaultContextMenusEnabled = 14
	setPutIsZoomControlEnabled          = 18
	setPutIsBuiltInErrorPageEnabled     = 20

	// ICoreWebView2WebMessageReceivedEventArgs
	msgTryGetWebMessageAsString = 5

	// ICoreWebView2NavigationStartingEventArgs
	navGetURI    = 3
	navPutCancel = 8

	// ICoreWebView2NewWindowRequestedEventArgs
	nwGetURI     = 3
	nwPutHandled = 6
)

const iidController2 = "{C979903E-D4CA-4228-92EB-47EE3FA96EAB}"

var (
	ole32             = windows.NewLazySystemDLL("ole32.dll")
	procCoTaskMemFree = ole32.NewProc("CoTaskMemFree")
)

// comCall calls method slot of the COM object obj. Pointers converted to
// uintptr in the call's arguments stay put and alive for the call
// (uintptrescapes, as x/sys/windows does for LazyProc.Call).
//
//go:uintptrescapes
func comCall(obj uintptr, slot int, args ...uintptr) uintptr {
	vtbl := *(*uintptr)(unsafe.Pointer(obj))
	fn := *(*uintptr)(unsafe.Pointer(vtbl + uintptr(slot)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{obj}, args...)...)
	return r
}

func hresult(r uintptr, what string) error {
	if int32(r) < 0 {
		return fmt.Errorf("%s: HRESULT 0x%08x", what, uint32(r))
	}
	return nil
}

func addRef(obj uintptr) {
	if obj != 0 {
		comCall(obj, slotAddRef)
	}
}

func release(obj uintptr) {
	if obj != 0 {
		comCall(obj, slotRelease)
	}
}

func queryInterface(obj uintptr, iid string) (uintptr, error) {
	g, err := windows.GUIDFromString(iid)
	if err != nil {
		return 0, err
	}
	var out uintptr
	if err := hresult(comCall(obj, 0, uintptr(unsafe.Pointer(&g)), uintptr(unsafe.Pointer(&out))), "QueryInterface"); err != nil {
		return 0, err
	}
	if out == 0 {
		return 0, errors.New("QueryInterface: no interface")
	}
	return out, nil
}

func putBool(obj uintptr, slot int, v bool) {
	b := uintptr(0)
	if v {
		b = 1
	}
	comCall(obj, slot, b)
}

// getString calls a getter that returns a CoTaskMem string.
func getString(obj uintptr, slot int) string {
	var p *uint16
	if int32(comCall(obj, slot, uintptr(unsafe.Pointer(&p)))) < 0 || p == nil {
		return ""
	}
	s := windows.UTF16PtrToString(p)
	procCoTaskMemFree.Call(uintptr(unsafe.Pointer(p)))
	return s
}

// eventToken is EventRegistrationToken.
type eventToken struct{ value int64 }

// The handlers we implement. Each COM interface needs its own Go
// interface type (combridge keys vtables by type name).
type (
	controllerCompletedHandler interface {
		combridge.IUnknown
		ControllerCompleted(hr, controller uintptr) uintptr
	}
	webMessageHandler interface {
		combridge.IUnknown
		WebMessageReceived(sender, args uintptr) uintptr
	}
	navigationStartingHandler interface {
		combridge.IUnknown
		NavigationStarting(sender, args uintptr) uintptr
	}
	newWindowHandler interface {
		combridge.IUnknown
		NewWindowRequested(sender, args uintptr) uintptr
	}
)

func init() {
	combridge.RegisterVTable[combridge.IUnknown, controllerCompletedHandler](
		"{6C4819F3-C9B7-4260-8127-C9F5BDE7F68C}",
		func(this, hr, controller uintptr) uintptr {
			return combridge.Resolve[controllerCompletedHandler](this).ControllerCompleted(hr, controller)
		},
	)
	combridge.RegisterVTable[combridge.IUnknown, webMessageHandler](
		"{57213F19-00E6-49FA-8E07-898EA01ECBD2}",
		func(this, sender, args uintptr) uintptr {
			return combridge.Resolve[webMessageHandler](this).WebMessageReceived(sender, args)
		},
	)
	combridge.RegisterVTable[combridge.IUnknown, navigationStartingHandler](
		"{9ADBE429-F36D-432B-9DDC-F8881FBD76E3}",
		func(this, sender, args uintptr) uintptr {
			return combridge.Resolve[navigationStartingHandler](this).NavigationStarting(sender, args)
		},
	)
	combridge.RegisterVTable[combridge.IUnknown, newWindowHandler](
		"{D4C185FE-C81C-4989-97AF-2D3FA7AB5651}",
		func(this, sender, args uintptr) uintptr {
			return combridge.Resolve[newWindowHandler](this).NewWindowRequested(sender, args)
		},
	)
}

// colorArg packs COREWEBVIEW2_COLOR {A, R, G, B} (passed by value).
func colorArg(r, g, b uint8) uintptr {
	return uintptr(255) | uintptr(r)<<8 | uintptr(g)<<16 | uintptr(b)<<24
}
