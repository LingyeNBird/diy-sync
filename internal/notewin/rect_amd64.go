//go:build windows

package notewin

import "unsafe"

// putBounds calls ICoreWebView2Controller::put_Bounds(RECT): on x64, a
// 16-byte struct passed by value goes by reference to a copy.
func putBounds(ctrl uintptr, r rect) uintptr {
	return comCall(ctrl, ctrlPutBounds, uintptr(unsafe.Pointer(&r)))
}
