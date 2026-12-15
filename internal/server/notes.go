package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"fdsync/internal/notes"
	"fdsync/internal/protocol"
)

// Sticky notes: notes and groups of notes shown as small windows on the
// Windows desktop (internal/notewin), edited there and managed in the panel.
// Clients read them on request and create or write their own and the ones
// the user assigned. Kept in notes/notes.json (+ notes/images/*.png).

const (
	maxNotes          = 1000
	maxNoteTextBytes  = 1 << 20
	maxNoteImages     = 30
	maxNoteImageBytes = maxClipboardImageBytes
	maxNoteTitleRunes = 200
	notePreviewRunes  = 160
)

var (
	errNoteNotFound  = errors.New("no such note")
	errNoteForbidden = errors.New("this note is not yours and not assigned to clients")
	errNoteConflict  = errors.New("the note changed in the meantime")
	errNoteStale     = errors.New("the note changed since this client last read it")
)

// noteColors are the window backgrounds (light, dark) shown until a note's
// page has loaded; the page uses the same palette (web/src/note).
var noteColors = map[string][2]string{
	"yellow": {"#fff6bf", "#3b3720"},
	"green":  {"#dcf3d2", "#243425"},
	"blue":   {"#d7eafc", "#1f2f3f"},
	"pink":   {"#fbdcea", "#3b2430"},
	"purple": {"#e8dffa", "#2e2640"},
	"gray":   {"#ececec", "#2b2b2b"},
}

// NotesConfig is the note settings in config.json (zero values = defaults).
type NotesConfig struct {
	FontFamily    string  `json:"fontFamily,omitempty"`
	MonoFamily    string  `json:"monoFamily,omitempty"`
	TitleFamily   string  `json:"titleFontFamily,omitempty"` // "" = the text's font
	TitleSize     int     `json:"titleFontSize,omitempty"`
	FontSize      int     `json:"fontSize,omitempty"`
	LineHeight    float64 `json:"lineHeight,omitempty"`
	Theme         string  `json:"theme,omitempty"` // system | light | dark
	Color         string  `json:"color,omitempty"`
	View          string  `json:"view,omitempty"`
	Width         int     `json:"width,omitempty"`  // DIPs
	Height        int     `json:"height,omitempty"` // DIPs
	NotOnTop      bool    `json:"notOnTop,omitempty"`
	NoClientRead  bool    `json:"noClientRead,omitempty"`
	NoClientWrite bool    `json:"noClientWrite,omitempty"`
}

// NoteSettings is NotesConfig as the panel sees it, defaults filled in.
type NoteSettings struct {
	FontFamily  string  `json:"fontFamily"`
	MonoFamily  string  `json:"monoFamily"`
	TitleFamily string  `json:"titleFontFamily"`
	TitleSize   int     `json:"titleFontSize"`
	FontSize    int     `json:"fontSize"`
	LineHeight  float64 `json:"lineHeight"`
	Theme       string  `json:"theme"`
	Color       string  `json:"color"`
	View        string  `json:"view"`
	Width       int     `json:"width"`
	Height      int     `json:"height"`
	Topmost     bool    `json:"topmost"`     // new notes stay on top
	ClientRead  bool    `json:"clientRead"`  // clients may list and read notes
	ClientWrite bool    `json:"clientWrite"` // clients may create notes and write theirs and assigned ones
}

func (c NotesConfig) settings() NoteSettings {
	s := NoteSettings{
		FontFamily: c.FontFamily, MonoFamily: c.MonoFamily, TitleFamily: c.TitleFamily, TitleSize: c.TitleSize,
		FontSize: c.FontSize, LineHeight: c.LineHeight,
		Theme: c.Theme, Color: c.Color, View: c.View, Width: c.Width, Height: c.Height,
		Topmost: !c.NotOnTop, ClientRead: !c.NoClientRead, ClientWrite: !c.NoClientWrite,
	}
	if s.FontSize == 0 {
		s.FontSize = 14
	}
	if s.TitleSize == 0 {
		s.TitleSize = 15
	}
	if s.LineHeight == 0 {
		s.LineHeight = 1.5
	}
	if s.Theme == "" {
		s.Theme = "system"
	}
	if s.Color == "" {
		s.Color = "yellow"
	}
	if s.View == "" {
		s.View = protocol.NoteViewPlain
	}
	if s.Width == 0 {
		s.Width = 320
	}
	if s.Height == 0 {
		s.Height = 300
	}
	return s
}

func validNoteView(v string) bool {
	return v == protocol.NoteViewPlain || v == protocol.NoteViewMarkdown || v == protocol.NoteViewHTML
}

func noteScope(scope string) string {
	if scope == protocol.NoteScopeInstance {
		return protocol.NoteScopeInstance
	}
	return protocol.NoteScopeGlobal
}

func validNoteScope(scope string) bool {
	return scope == "" || scope == protocol.NoteScopeGlobal || scope == protocol.NoteScopeInstance
}

// cleanFont keeps a CSS font-family list harmless: it ends up in style sheets.
func cleanFont(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || strings.ContainsRune(";{}<>\\@", r) {
			return -1
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > 200 {
		s = string([]rune(s)[:200])
	}
	return s
}

func (s NoteSettings) config() (NotesConfig, error) {
	if s.Theme != "system" && s.Theme != "light" && s.Theme != "dark" {
		return NotesConfig{}, fmt.Errorf("theme %q: want system, light or dark", s.Theme)
	}
	if _, ok := noteColors[s.Color]; !ok {
		return NotesConfig{}, fmt.Errorf("unknown color %q", s.Color)
	}
	if !validNoteView(s.View) {
		return NotesConfig{}, fmt.Errorf("view %q: want plain, markdown or html", s.View)
	}
	c := NotesConfig{
		FontFamily: cleanFont(s.FontFamily), MonoFamily: cleanFont(s.MonoFamily),
		TitleFamily: cleanFont(s.TitleFamily), TitleSize: clampInt(s.TitleSize, 10, 32),
		FontSize: clampInt(s.FontSize, 10, 32), Theme: s.Theme, Color: s.Color, View: s.View,
		Width: clampInt(s.Width, 160, 1600), Height: clampInt(s.Height, 120, 1600),
		LineHeight: min(max(s.LineHeight, 1), 2.5),
		NotOnTop:   !s.Topmost, NoClientRead: !s.ClientRead, NoClientWrite: !s.ClientWrite,
	}
	if c.Theme == "system" {
		c.Theme = ""
	}
	return c, nil
}

// noteRec is a note as stored, with its window.
type noteRec struct {
	protocol.Note
	Open    bool         `json:"open,omitempty"` // the window is shown (top-level notes)
	Topmost bool         `json:"topmost,omitempty"`
	Color   string       `json:"color,omitempty"`
	Bounds  notes.Bounds `json:"bounds,omitzero"`
}

func (r *noteRec) clone() noteRec {
	c := *r
	c.Children = slices.Clone(r.Children)
	c.Images = slices.Clone(r.Images)
	c.Items = nil
	return c
}

func (r *noteRec) touch() {
	r.Rev++
	r.Updated = time.Now().UTC()
	r.Size = len(r.Text)
	for _, im := range r.Images {
		r.Size += im.Size
	}
}

// noteEvent tells the panel and note windows which notes changed. Editor is
// the window or page that made the change, so it can ignore its own echo.
type noteEvent struct {
	IDs    []string `json:"ids"`
	Editor string   `json:"editor,omitempty"`
}

// noteChange is a change from the panel or a note window.
type noteChange struct {
	protocol.NoteUpdate
	Private     *bool   `json:"private,omitempty"`
	Assigned    *bool   `json:"assigned,omitempty"`
	Open        *bool   `json:"open,omitempty"`
	Topmost     *bool   `json:"topmost,omitempty"`
	Color       *string `json:"color,omitempty"`
	Scope       *string `json:"scope,omitempty"`
	OwnerDevice *string `json:"ownerDevice,omitempty"`
	Focus       bool    `json:"focus,omitempty"` // bring the window to the front
}

// notePNG is a checked image, stored as PNG.
type notePNG struct {
	png  []byte
	w, h int
}

// decodeNoteImage accepts PNG, JPEG or GIF and returns it as PNG.
func decodeNoteImage(raw []byte) (notePNG, error) {
	if len(raw) == 0 {
		return notePNG{}, errors.New("empty image")
	}
	if len(raw) > maxNoteImageBytes {
		return notePNG{}, fmt.Errorf("image exceeds %d MB", maxNoteImageBytes>>20)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return notePNG{}, fmt.Errorf("unsupported or invalid image: %w", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > maxClipboardPixels {
		return notePNG{}, errors.New("image dimensions out of range")
	}
	if format == "png" {
		return notePNG{png: append([]byte(nil), raw...), w: cfg.Width, h: cfg.Height}, nil
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return notePNG{}, fmt.Errorf("decode image: %w", err)
	}
	b, err := encodePNG(img, false)
	if err != nil {
		return notePNG{}, err
	}
	return notePNG{png: b, w: cfg.Width, h: cfg.Height}, nil
}

// noteCheck decides whether a change is allowed (clients); nil = the panel.
type noteCheck func(rec, parent *noteRec) error

type noteStore struct {
	mu     sync.Mutex
	dir    string // "" = in memory only
	log    *slog.Logger
	seq    uint64
	notes  map[string]*noteRec
	order  []string          // creation order
	mem    map[string][]byte // images when dir == ""
	focus  map[string]uint64
	fseq   uint64
	subs   map[chan noteEvent]struct{}
	hosts  map[chan struct{}]struct{}
	tokens map[string]time.Time // one-time window sign-in tickets
	// seen: per client device, the revision of each note it last read in
	// full or wrote. A write that replaces content (or a delete) must come
	// from a client that has the current revision, so it can't overwrite
	// what the user changed without having seen it. In memory: after a
	// restart, clients read again before they write.
	seen map[string]map[string]uint64
	// suspended: device IDs whose WSL instance is currently stopped; their
	// instance-scoped desktop sticky note windows are hidden until resumed.
	suspended map[string]bool
	onChange  func(ids []string)
}

type noteFile struct {
	Seq   uint64     `json:"seq"`
	Notes []*noteRec `json:"notes"`
}

func openNoteStore(dir string, log *slog.Logger) *noteStore {
	n := &noteStore{dir: dir, log: log, notes: map[string]*noteRec{}, mem: map[string][]byte{},
		focus: map[string]uint64{}, subs: map[chan noteEvent]struct{}{}, hosts: map[chan struct{}]struct{}{},
		tokens: map[string]time.Time{}, seen: map[string]map[string]uint64{}, suspended: map[string]bool{}}
	if dir == "" {
		return n
	}
	if err := os.MkdirAll(filepath.Join(dir, "images"), 0o700); err != nil {
		log.Error("notes folder", "err", err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "notes.json"))
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.Error("read notes", "err", err)
		}
		return n
	}
	var f noteFile
	if err := json.Unmarshal(b, &f); err != nil {
		log.Error("read notes", "err", err)
		_ = os.Rename(filepath.Join(dir, "notes.json"), filepath.Join(dir, "notes.json.bad"))
		return n
	}
	n.seq = f.Seq
	for _, r := range f.Notes {
		if r == nil || r.ID == "" || n.notes[r.ID] != nil {
			continue
		}
		n.notes[r.ID] = r
		n.order = append(n.order, r.ID)
	}
	return n
}

func (n *noteStore) saveLocked() {
	if n.dir == "" {
		return
	}
	f := noteFile{Seq: n.seq, Notes: make([]*noteRec, 0, len(n.order))}
	for _, id := range n.order {
		f.Notes = append(f.Notes, n.notes[id])
	}
	b, err := json.MarshalIndent(f, "", " ")
	if err == nil {
		p := filepath.Join(n.dir, "notes.json")
		if err = os.WriteFile(p+".tmp", b, 0o600); err == nil {
			err = os.Rename(p+".tmp", p)
		}
	}
	if err != nil {
		n.log.Error("save notes", "err", err)
	}
}

func (n *noteStore) nextID(prefix string) string {
	n.seq++
	return prefix + strconv.FormatUint(n.seq, 10)
}

// notifyLocked tells subscribers that notes changed.
func (n *noteStore) notifyLocked(editor string, ids ...string) {
	ev := noteEvent{IDs: ids, Editor: editor}
	for ch := range n.subs {
		select {
		case ch <- ev:
		default: // a slow page: it refetches on the next event anyway
		}
	}
	for ch := range n.hosts {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	if fn := n.onChange; fn != nil {
		cp := slices.Clone(ids)
		go fn(cp)
	}
}

// setDeviceSuspended hides or restores instance-scoped desktop sticky note
// windows belonging to deviceID without changing each note's persisted Open state.
func (n *noteStore) setDeviceSuspended(deviceID string, suspended bool) bool {
	if deviceID == "" {
		return false
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	prev := n.suspended[deviceID]
	if prev == suspended {
		return false
	}
	if suspended {
		n.suspended[deviceID] = true
	} else {
		delete(n.suspended, deviceID)
	}
	var ids []string
	for _, id := range n.order {
		r := n.notes[id]
		if r.Parent == "" && noteScope(r.Scope) == protocol.NoteScopeInstance && r.OwnerDevice == deviceID {
			ids = append(ids, id)
		}
	}
	if len(ids) > 0 {
		n.notifyLocked("", ids...)
	}
	return true
}

func (n *noteStore) subscribe() (chan noteEvent, func()) {
	ch := make(chan noteEvent, 64)
	n.mu.Lock()
	n.subs[ch] = struct{}{}
	n.mu.Unlock()
	return ch, func() {
		n.mu.Lock()
		if _, ok := n.subs[ch]; ok {
			delete(n.subs, ch)
			close(ch)
		}
		n.mu.Unlock()
	}
}

// closeSubs ends every event stream (the panel is shutting down).
func (n *noteStore) closeSubs() {
	n.mu.Lock()
	defer n.mu.Unlock()
	for ch := range n.subs {
		close(ch)
		delete(n.subs, ch)
	}
}

func (n *noteStore) subscribeHost() (chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	n.mu.Lock()
	n.hosts[ch] = struct{}{}
	n.mu.Unlock()
	return ch, func() {
		n.mu.Lock()
		delete(n.hosts, ch)
		n.mu.Unlock()
	}
}

func (n *noteStore) parentOf(r *noteRec) *noteRec {
	if r.Parent == "" {
		return nil
	}
	return n.notes[r.Parent]
}

func (n *noteStore) get(id string) (noteRec, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	r := n.notes[id]
	if r == nil {
		return noteRec{}, false
	}
	return r.clone(), true
}

// getWith returns a note and, for a group, its notes in tab order.
func (n *noteStore) getWith(id string) (noteRec, []noteRec, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	r := n.notes[id]
	if r == nil {
		return noteRec{}, nil, false
	}
	var kids []noteRec
	for _, c := range r.Children {
		if k := n.notes[c]; k != nil {
			kids = append(kids, k.clone())
		}
	}
	return r.clone(), kids, true
}

// list returns all notes, newest change first.
func (n *noteStore) list() []noteRec {
	n.mu.Lock()
	defer n.mu.Unlock()
	out := make([]noteRec, 0, len(n.order))
	for _, id := range n.order {
		out = append(out, n.notes[id].clone())
	}
	slices.SortStableFunc(out, func(a, b noteRec) int { return b.Updated.Compare(a.Updated) })
	return out
}

func trimTitle(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	if utf8.RuneCountInString(s) > maxNoteTitleRunes {
		s = string([]rune(s)[:maxNoteTitleRunes])
	}
	return s
}

// create makes a note. check (clients) vets the group it goes into.
func (n *noteStore) create(origin string, c protocol.NoteCreate, imgs []notePNG, set NoteSettings, check noteCheck, editor string) (noteRec, error) {
	return n.createAt(origin, c, imgs, set, check, editor, notes.Bounds{})
}

// createAt is create with the new window's place (zero: the host picks one).
func (n *noteStore) createAt(origin string, c protocol.NoteCreate, imgs []notePNG, set NoteSettings, check noteCheck, editor string, at notes.Bounds) (noteRec, error) {
	kind := c.Kind
	if kind == "" {
		kind = protocol.NoteText
		if len(imgs) > 0 {
			kind = protocol.NoteImages
		}
	}
	switch kind {
	case protocol.NoteText, protocol.NoteImages, protocol.NoteGroup:
	default:
		return noteRec{}, fmt.Errorf("kind %q: want text, images or group", kind)
	}
	if kind != protocol.NoteImages && len(imgs) > 0 {
		return noteRec{}, errors.New("a note holds either text or images")
	}
	if kind != protocol.NoteText && c.Text != "" {
		return noteRec{}, errors.New("only a text note has text")
	}
	if len(c.Text) > maxNoteTextBytes {
		return noteRec{}, fmt.Errorf("text exceeds %d KB", maxNoteTextBytes>>10)
	}
	if len(imgs) > maxNoteImages {
		return noteRec{}, fmt.Errorf("at most %d images per note", maxNoteImages)
	}
	view := c.View
	if view == "" {
		view = set.View
	}
	if kind == protocol.NoteText && !validNoteView(view) {
		return noteRec{}, fmt.Errorf("view %q: want plain, markdown or html", view)
	}
	if kind != protocol.NoteText {
		view = ""
	}
	if !validNoteScope(c.Scope) {
		return noteRec{}, fmt.Errorf("scope %q: want global or instance", c.Scope)
	}

	n.mu.Lock()
	defer n.mu.Unlock()
	if len(n.notes) >= maxNotes {
		return noteRec{}, fmt.Errorf("at most %d notes", maxNotes)
	}
	scope := noteScope(c.Scope)
	ownerDevice := strings.TrimSpace(c.OwnerDevice)
	if scope == protocol.NoteScopeInstance {
		if ownerDevice == "" {
			if dev, ok := strings.CutPrefix(origin, "wsl:"); ok {
				ownerDevice = dev
			}
		}
		if ownerDevice == "" {
			return noteRec{}, errors.New("instance-scoped notes require ownerDevice")
		}
	} else {
		ownerDevice = ""
	}
	var parent *noteRec
	if c.Parent != "" {
		parent = n.notes[c.Parent]
		if parent == nil {
			return noteRec{}, errNoteNotFound
		}
		if parent.Kind != protocol.NoteGroup {
			return noteRec{}, errors.New("notes can only be added to a group")
		}
		if kind == protocol.NoteGroup {
			return noteRec{}, errors.New("a group can't be in a group")
		}
		if check != nil {
			if err := check(parent, nil); err != nil {
				return noteRec{}, err
			}
		}
		// Child notes always inherit their group's scope and owner.
		pScope := noteScope(parent.Scope)
		if c.Scope != "" && c.Scope != pScope {
			return noteRec{}, errors.New("note scope does not match target group")
		}
		if c.OwnerDevice != "" && c.OwnerDevice != parent.OwnerDevice {
			return noteRec{}, errors.New("note owner does not match target group")
		}
		scope = pScope
		ownerDevice = parent.OwnerDevice
	}
	now := time.Now().UTC()
	r := &noteRec{Note: protocol.Note{ID: n.nextID("n"), Kind: kind, Title: trimTitle(c.Title), View: view, Text: c.Text,
		Parent: c.Parent, Scope: scope, OwnerDevice: ownerDevice, Origin: origin, Created: now}, Open: true, Topmost: set.Topmost, Color: set.Color}
	if c.Parent == "" {
		r.Bounds = at
	}
	for _, im := range imgs {
		ni, err := n.storeImageLocked(im)
		if err != nil {
			n.dropImagesLocked(r.Images)
			return noteRec{}, err
		}
		r.Images = append(r.Images, ni)
	}
	r.touch()
	n.notes[r.ID] = r
	n.order = append(n.order, r.ID)
	ids := []string{r.ID}
	if parent != nil {
		parent.Children = append(parent.Children, r.ID)
		parent.touch()
		ids = append(ids, parent.ID)
	} else {
		n.fseq++
		n.focus[r.ID] = n.fseq
	}
	n.saveLocked()
	n.notifyLocked(editor, ids...)
	return r.clone(), nil
}

func (n *noteStore) storeImageLocked(im notePNG) (protocol.NoteImage, error) {
	ni := protocol.NoteImage{ID: n.nextID("i"), Width: im.w, Height: im.h, Size: len(im.png)}
	if n.dir == "" {
		n.mem[ni.ID] = im.png
		return ni, nil
	}
	if err := os.WriteFile(filepath.Join(n.dir, "images", ni.ID+".png"), im.png, 0o600); err != nil {
		return ni, err
	}
	return ni, nil
}

func (n *noteStore) dropImagesLocked(imgs []protocol.NoteImage) {
	for _, im := range imgs {
		delete(n.mem, im.ID)
		if n.dir != "" {
			_ = os.Remove(filepath.Join(n.dir, "images", im.ID+".png"))
		}
	}
}

// image returns one image of a note (PNG).
func (n *noteStore) image(id, img string) ([]byte, error) {
	n.mu.Lock()
	r := n.notes[id]
	ok := r != nil && slices.ContainsFunc(r.Images, func(im protocol.NoteImage) bool { return im.ID == img })
	b := n.mem[img]
	n.mu.Unlock()
	if !ok {
		return nil, errNoteNotFound
	}
	if n.dir == "" {
		return b, nil
	}
	return os.ReadFile(filepath.Join(n.dir, "images", img+".png"))
}

// update changes a note. check (clients) decides whether that's allowed.
func (n *noteStore) update(id string, ch noteChange, check noteCheck, editor string) (noteRec, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	r := n.notes[id]
	if r == nil {
		return noteRec{}, errNoteNotFound
	}
	if check != nil {
		if err := check(r, n.parentOf(r)); err != nil {
			return noteRec{}, err
		}
	}
	if ch.Rev != 0 && ch.Rev != r.Rev {
		return noteRec{}, errNoteConflict
	}
	// Validate everything before changing anything.
	text := r.Text
	if ch.Text != nil {
		text = *ch.Text
	}
	if ch.Append != nil && *ch.Append != "" {
		if text != "" && !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		text += *ch.Append
	}
	textChanged := text != r.Text
	if textChanged {
		if r.Kind == protocol.NoteGroup || (r.Kind == protocol.NoteImages && len(r.Images) > 0) {
			return noteRec{}, errors.New("only a text note has text")
		}
		if len(text) > maxNoteTextBytes {
			return noteRec{}, fmt.Errorf("text exceeds %d KB", maxNoteTextBytes>>10)
		}
	}
	if ch.View != nil && *ch.View != r.View {
		if r.Kind != protocol.NoteText || !validNoteView(*ch.View) {
			return noteRec{}, errors.New("view: want plain, markdown or html, for a text note")
		}
	}
	if ch.Color != nil {
		if _, ok := noteColors[*ch.Color]; !ok {
			return noteRec{}, fmt.Errorf("unknown color %q", *ch.Color)
		}
	}
	newScope := noteScope(r.Scope)
	newOwner := r.OwnerDevice
	scopeUpdate := ch.Scope != nil || ch.OwnerDevice != nil
	if scopeUpdate {
		if r.Parent != "" {
			return noteRec{}, errors.New("change scope on the group, or move the note out of the group first")
		}
		if ch.Scope != nil {
			if !validNoteScope(*ch.Scope) {
				return noteRec{}, fmt.Errorf("scope %q: want global or instance", *ch.Scope)
			}
			newScope = noteScope(*ch.Scope)
		}
		if ch.OwnerDevice != nil {
			newOwner = strings.TrimSpace(*ch.OwnerDevice)
		}
		if newScope == protocol.NoteScopeInstance {
			if newOwner == "" {
				return noteRec{}, errors.New("instance-scoped notes require ownerDevice")
			}
		} else {
			newOwner = ""
		}
	}

	content := false
	changedIDs := []string{r.ID}
	if scopeUpdate && (newScope != noteScope(r.Scope) || newOwner != r.OwnerDevice) {
		r.Scope = newScope
		r.OwnerDevice = newOwner
		for _, k := range n.childrenLocked(r) {
			k.Scope = newScope
			k.OwnerDevice = newOwner
			changedIDs = append(changedIDs, k.ID)
		}
	}
	if ch.Title != nil && trimTitle(*ch.Title) != r.Title {
		r.Title = trimTitle(*ch.Title)
		content = true
	}
	if textChanged {
		if r.Kind == protocol.NoteImages { // an empty image note becomes a text note
			r.Kind, r.Images = protocol.NoteText, nil
			if r.View == "" {
				r.View = protocol.NoteViewPlain
			}
		}
		r.Text = text
		content = true
	}
	if ch.View != nil && *ch.View != r.View {
		r.View = *ch.View
		content = true
	}
	if ch.Private != nil {
		r.Private = *ch.Private
	}
	if ch.Assigned != nil {
		r.Assigned = *ch.Assigned
	}
	if ch.Open != nil {
		r.Open = *ch.Open
	}
	if ch.Topmost != nil {
		r.Topmost = *ch.Topmost
	}
	if ch.Color != nil {
		r.Color = *ch.Color
	}
	if ch.Focus || (ch.Open != nil && *ch.Open) {
		n.fseq++
		n.focus[r.ID] = n.fseq
	}
	if content {
		r.touch()
	}
	n.saveLocked()
	n.notifyLocked(editor, changedIDs...)
	return r.clone(), nil
}

// addImages appends images; an empty text note becomes an image note.
func (n *noteStore) addImages(id string, imgs []notePNG, check noteCheck, editor string) (noteRec, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	r := n.notes[id]
	if r == nil {
		return noteRec{}, errNoteNotFound
	}
	if check != nil {
		if err := check(r, n.parentOf(r)); err != nil {
			return noteRec{}, err
		}
	}
	switch {
	case r.Kind == protocol.NoteGroup:
		return noteRec{}, errors.New("a group has no images of its own")
	case r.Kind == protocol.NoteText && r.Text != "":
		return noteRec{}, errors.New("a note holds either text or images")
	case len(r.Images)+len(imgs) > maxNoteImages:
		return noteRec{}, fmt.Errorf("at most %d images per note", maxNoteImages)
	}
	var added []protocol.NoteImage
	for _, im := range imgs {
		ni, err := n.storeImageLocked(im)
		if err != nil {
			n.dropImagesLocked(added)
			return noteRec{}, err
		}
		added = append(added, ni)
	}
	r.Kind, r.View = protocol.NoteImages, ""
	r.Images = append(r.Images, added...)
	r.touch()
	n.saveLocked()
	n.notifyLocked(editor, r.ID)
	return r.clone(), nil
}

// deleteImage removes one image (an image note may be empty: it waits for
// images to be pasted or picked).
func (n *noteStore) deleteImage(id, img string, check noteCheck, editor string) (noteRec, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	r := n.notes[id]
	if r == nil {
		return noteRec{}, errNoteNotFound
	}
	if check != nil {
		if err := check(r, n.parentOf(r)); err != nil {
			return noteRec{}, err
		}
	}
	i := slices.IndexFunc(r.Images, func(im protocol.NoteImage) bool { return im.ID == img })
	if i < 0 {
		return noteRec{}, errNoteNotFound
	}
	n.dropImagesLocked(r.Images[i : i+1])
	r.Images = slices.Delete(r.Images, i, i+1)
	r.touch()
	n.saveLocked()
	n.notifyLocked(editor, r.ID)
	return r.clone(), nil
}

// remove deletes a note for good; a group goes with its notes.
func (n *noteStore) remove(id string, check noteCheck, editor string) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	r := n.notes[id]
	if r == nil {
		return errNoteNotFound
	}
	if check != nil {
		if err := check(r, n.parentOf(r)); err != nil {
			return err
		}
	}
	ids := n.removeLocked(r)
	n.saveLocked()
	n.notifyLocked(editor, ids...)
	return nil
}

// markSeen records that a client has these notes at these revisions
// (it read them in full, created or wrote them).
func (n *noteStore) markSeen(dev string, revs map[string]uint64) {
	n.mu.Lock()
	defer n.mu.Unlock()
	m := n.seen[dev]
	if m == nil {
		m = map[string]uint64{}
		n.seen[dev] = m
	}
	for id, rev := range revs {
		m[id] = rev
	}
}

// upToDateLocked: the client has r's current revision.
func (n *noteStore) upToDateLocked(dev string, r *noteRec) bool {
	rev, ok := n.seen[dev][r.ID]
	return ok && rev == r.Rev
}

// staleErr is the refusal for a client that hasn't seen r's current content.
func staleErr(id string) error {
	return fmt.Errorf("%w (or it hasn't read it): read it first (fdsync note get %s)", errNoteStale, id)
}

// childrenLocked returns a group's notes.
func (n *noteStore) childrenLocked(r *noteRec) []*noteRec {
	var out []*noteRec
	for _, c := range r.Children {
		if x := n.notes[c]; x != nil {
			out = append(out, x)
		}
	}
	return out
}

// removeLocked deletes r (with its notes if a group) and returns the notes
// that changed, its former group included.
func (n *noteStore) removeLocked(r *noteRec) []string {
	id := r.ID
	ids := append([]string{id}, r.Children...)
	if p := n.parentOf(r); p != nil {
		p.Children = slices.DeleteFunc(p.Children, func(c string) bool { return c == id })
		p.touch()
		ids = append(ids, p.ID)
	}
	for _, d := range append([]string{id}, r.Children...) {
		if x := n.notes[d]; x != nil {
			n.dropImagesLocked(x.Images)
		}
		delete(n.notes, d)
		delete(n.focus, d)
		for _, m := range n.seen {
			delete(m, d)
		}
	}
	n.order = slices.DeleteFunc(n.order, func(o string) bool { return n.notes[o] == nil })
	return ids
}

// move puts a note into a group at index (< 0: at the end), or, with
// parent "", out of its group onto the desktop.
func (n *noteStore) move(id, parent string, index int, editor string) (noteRec, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	r := n.notes[id]
	if r == nil {
		return noteRec{}, errNoteNotFound
	}
	ids, err := n.moveLocked(r, parent, index)
	if err != nil {
		return noteRec{}, err
	}
	n.saveLocked()
	n.notifyLocked(editor, ids...)
	return r.clone(), nil
}

// merge combines sourceID into targetID atomically:
//   - note + note (top-level target): creates a new group containing [target, source]
//   - note + group: moves source into target group
//   - group + group: moves all children of source into target group and removes source
func (n *noteStore) merge(sourceID, targetID string, set NoteSettings, editor string) (noteRec, error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	src := n.notes[sourceID]
	dst := n.notes[targetID]
	if src == nil || dst == nil {
		return noteRec{}, errNoteNotFound
	}
	if src.ID == dst.ID {
		return noteRec{}, errors.New("cannot merge a note with itself")
	}
	if noteScope(src.Scope) != noteScope(dst.Scope) || src.OwnerDevice != dst.OwnerDevice {
		return noteRec{}, errors.New("note scope does not match target")
	}

	var changed []string
	var result *noteRec

	switch {
	case src.Kind == protocol.NoteGroup && dst.Kind == protocol.NoteGroup:
		for _, cid := range slices.Clone(src.Children) {
			kid := n.notes[cid]
			if kid == nil {
				continue
			}
			ids, err := n.moveLocked(kid, dst.ID, -1)
			if err != nil {
				return noteRec{}, err
			}
			changed = append(changed, ids...)
		}
		changed = append(changed, n.removeLocked(src)...)
		result = dst

	case src.Kind != protocol.NoteGroup && dst.Kind == protocol.NoteGroup:
		ids, err := n.moveLocked(src, dst.ID, -1)
		if err != nil {
			return noteRec{}, err
		}
		changed = append(changed, ids...)
		result = dst

	case src.Kind != protocol.NoteGroup && dst.Kind != protocol.NoteGroup:
		if dst.Parent != "" {
			return noteRec{}, errors.New("target note is already inside a group")
		}
		if len(n.notes) >= maxNotes {
			return noteRec{}, fmt.Errorf("at most %d notes", maxNotes)
		}
		color := dst.Color
		if color == "" {
			color = set.Color
		}
		now := time.Now().UTC()
		g := &noteRec{
			Note: protocol.Note{
				ID:          n.nextID("n"),
				Kind:        protocol.NoteGroup,
				Scope:       noteScope(dst.Scope),
				OwnerDevice: dst.OwnerDevice,
				Origin:      "windows",
				Created:     now,
			},
			Open:    dst.Open || src.Open,
			Topmost: dst.Topmost || src.Topmost,
			Color:   color,
			Bounds:  dst.Bounds,
		}
		g.touch()
		n.notes[g.ID] = g
		n.order = append(n.order, g.ID)
		n.fseq++
		n.focus[g.ID] = n.fseq
		changed = append(changed, g.ID)

		ids1, err := n.moveLocked(dst, g.ID, -1)
		if err != nil {
			return noteRec{}, err
		}
		ids2, err := n.moveLocked(src, g.ID, -1)
		if err != nil {
			return noteRec{}, err
		}
		changed = append(changed, ids1...)
		changed = append(changed, ids2...)
		result = g

	default:
		return noteRec{}, errors.New("cannot merge a group into a single note")
	}

	n.saveLocked()
	slices.Sort(changed)
	n.notifyLocked(editor, slices.Compact(changed)...)
	return result.clone(), nil
}

// moveLocked does the move and returns the notes that changed.
func (n *noteStore) moveLocked(r *noteRec, parent string, index int) ([]string, error) {
	id := r.ID
	var to *noteRec
	if parent != "" {
		if to = n.notes[parent]; to == nil {
			return nil, errNoteNotFound
		}
		if to.Kind != protocol.NoteGroup {
			return nil, errors.New("notes can only be added to a group")
		}
		if r.Kind == protocol.NoteGroup {
			return nil, errors.New("a group can't be in a group")
		}
		if noteScope(r.Scope) != noteScope(to.Scope) || r.OwnerDevice != to.OwnerDevice {
			return nil, errors.New("note scope does not match target group")
		}
	}
	ids := []string{id}
	if from := n.parentOf(r); from != nil {
		from.Children = slices.DeleteFunc(from.Children, func(c string) bool { return c == id })
		from.touch()
		ids = append(ids, from.ID)
	}
	r.Parent = parent
	if to != nil {
		if index < 0 || index > len(to.Children) {
			index = len(to.Children)
		}
		to.Children = slices.Insert(to.Children, index, id)
		to.touch()
		ids = append(ids, to.ID)
	} else {
		r.Open = true
		n.fseq++
		n.focus[id] = n.fseq
	}
	r.touch()
	return ids, nil
}

// noteBatch is one change to the notes selected in the panel.
type noteBatch struct {
	IDs    []string `json:"ids"`
	Action string   `json:"action"`           // delete, show, hide, color, move
	Color  string   `json:"color,omitempty"`  // color
	Parent string   `json:"parent,omitempty"` // move: the group, "" = out of any group
}

// batch applies b to every selected note it fits, under one lock and with
// one save, and returns how many notes it changed. Notes that are gone (a
// group's notes when the group was deleted first) or that the action does
// not fit (show/hide on a note in a group, move on a group, a note already
// where it should be) are skipped.
func (n *noteStore) batch(b noteBatch, editor string) (int, error) {
	switch b.Action {
	case "delete", "show", "hide":
	case "color":
		if _, ok := noteColors[b.Color]; !ok {
			return 0, fmt.Errorf("unknown color %q", b.Color)
		}
	case "move":
	default:
		return 0, fmt.Errorf("unknown action %q", b.Action)
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if b.Action == "move" && b.Parent != "" {
		if to := n.notes[b.Parent]; to == nil {
			return 0, errNoteNotFound
		} else if to.Kind != protocol.NoteGroup {
			return 0, errors.New("notes can only be added to a group")
		}
	}
	var changed []string
	done := 0
	for _, id := range b.IDs {
		r := n.notes[id]
		if r == nil {
			continue
		}
		switch b.Action {
		case "delete":
			changed = append(changed, n.removeLocked(r)...)
		case "show", "hide":
			open := b.Action == "show"
			if r.Parent != "" || r.Open == open {
				continue
			}
			r.Open = open
			if open {
				n.fseq++
				n.focus[id] = n.fseq
			}
			changed = append(changed, id)
		case "color":
			if r.Color == b.Color {
				continue
			}
			r.Color = b.Color
			changed = append(changed, id)
		case "move":
			if r.Kind == protocol.NoteGroup || r.Parent == b.Parent {
				continue
			}
			ids, err := n.moveLocked(r, b.Parent, -1)
			if err != nil {
				continue
			}
			changed = append(changed, ids...)
		}
		done++
	}
	if done == 0 {
		return 0, nil
	}
	n.saveLocked()
	slices.Sort(changed)
	n.notifyLocked(editor, slices.Compact(changed)...)
	return done, nil
}

// setAllOpen shows or hides every window.
func (n *noteStore) setAllOpen(open bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	var ids []string
	for _, id := range n.order {
		r := n.notes[id]
		if r.Parent == "" && r.Open != open {
			r.Open = open
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return
	}
	n.saveLocked()
	n.notifyLocked("", ids...)
}

func (n *noteStore) setBounds(id string, b notes.Bounds) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if r := n.notes[id]; r != nil && r.Bounds != b {
		r.Bounds = b
		n.saveLocked()
	}
}

// windows lists the note windows that should be on the screen.
func (n *noteStore) windows(dark bool) []notes.Window {
	n.mu.Lock()
	defer n.mu.Unlock()
	var out []notes.Window
	for _, id := range n.order {
		r := n.notes[id]
		if r.Parent != "" || !r.Open {
			continue
		}
		if noteScope(r.Scope) == protocol.NoteScopeInstance && n.suspended[r.OwnerDevice] {
			continue
		}
		c := noteColors[r.Color]
		if c[0] == "" {
			c = noteColors["yellow"]
		}
		bg := c[0]
		if dark {
			bg = c[1]
		}
		out = append(out, notes.Window{ID: id, Topmost: r.Topmost, Bounds: r.Bounds, Color: bg, Focus: n.focus[id]})
	}
	return out
}

// ticket returns a one-time sign-in ticket for a note window.
func (n *noteStore) ticket() string {
	t := RandomToken()
	n.mu.Lock()
	defer n.mu.Unlock()
	now := time.Now()
	for k, exp := range n.tokens {
		if now.After(exp) {
			delete(n.tokens, k)
		}
	}
	n.tokens[t] = now.Add(2 * time.Minute)
	return t
}

// redeem uses up a ticket.
func (n *noteStore) redeem(t string) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	exp, ok := n.tokens[t]
	delete(n.tokens, t)
	return ok && time.Now().Before(exp)
}
