// Package notes holds what the server and the desktop window host
// (internal/notewin) share about sticky note windows. The notes themselves,
// their API and storage are in internal/server; the host only shows windows.
package notes

// Bounds is a window's position and size in physical pixels (W == 0: not
// placed yet, the host picks a place and reports it back).
type Bounds struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

// Window is a note window that should be on the screen: a note or a group
// that is open and not in a group.
type Window struct {
	ID      string
	Topmost bool
	Bounds  Bounds
	Color   string // background as "#rrggbb", shown until the page has loaded
	// Focus increases whenever the window should come to the front and
	// take the keyboard (a new note, "show" in the panel).
	Focus uint64
}

// Backend is the server side of the window host.
type Backend interface {
	// NoteWindows lists the windows that should be open.
	NoteWindows() []Window
	// NoteChanges signals (coalesced) whenever NoteWindows may have changed;
	// call the func to stop.
	NoteChanges() (<-chan struct{}, func())
	// NoteWindowURL is the page to load for a window (it signs the window
	// in to the panel's note API).
	NoteWindowURL(id string) (string, error)
	// SetNoteBounds records where the user put a window.
	SetNoteBounds(id string, b Bounds)
	// HideNote closes a window (the note stays): Alt+F4.
	HideNote(id string)
	// NoteDefaultSize is the size of a new window, in DIPs.
	NoteDefaultSize() (w, h int)
}
