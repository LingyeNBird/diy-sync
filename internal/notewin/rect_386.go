//go:build windows

package notewin

// putBounds calls ICoreWebView2Controller::put_Bounds(RECT): on x86, the
// struct's four fields go on the stack.
func putBounds(ctrl uintptr, r rect) uintptr {
	return comCall(ctrl, ctrlPutBounds, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right), uintptr(r.Bottom))
}
