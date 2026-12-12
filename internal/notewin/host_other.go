//go:build !windows

// Package notewin shows sticky notes as windows on the Windows desktop
// (WebView2). Elsewhere there are no windows; the notes still work through
// the panel and the client API.
package notewin

import (
	"log/slog"

	"fdsync/internal/notes"
)

// Start shows the note windows until stop is called (nothing here).
func Start(notes.Backend, string, *slog.Logger) (stop func()) { return func() {} }
