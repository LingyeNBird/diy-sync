//go:build windows

package notewin

// putBounds calls ICoreWebView2Controller::put_Bounds(RECT): on ARM64, a
// 16-byte struct passed by value goes in two registers.
func putBounds(ctrl uintptr, r rect) uintptr {
	return comCall(ctrl, ctrlPutBounds,
		uintptr(uint32(r.Left))|uintptr(uint32(r.Top))<<32,
		uintptr(uint32(r.Right))|uintptr(uint32(r.Bottom))<<32)
}
