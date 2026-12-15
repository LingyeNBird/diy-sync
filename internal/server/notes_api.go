package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"fdsync/internal/notes"
	"fdsync/internal/protocol"
)

const editorHeader = "X-Fdsync-Editor" // the page that makes a change (its own echo is ignored)

// ---------------------------------------------------------------- settings

// NoteSettings returns the note settings, defaults filled in.
func (s *Server) NoteSettings() NoteSettings {
	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	return s.cfg.Notes.settings()
}

func (s *Server) saveNoteSettings(set NoteSettings) error {
	c, err := set.config()
	if err != nil {
		return err
	}
	if err := s.updateConfig(func(cfg *Config) { cfg.Notes = c }); err != nil {
		return err
	}
	s.notes.mu.Lock()
	s.notes.notifyLocked("", "*settings")
	s.notes.mu.Unlock()
	return nil
}

// ---------------------------------------------------------------- window host (notes.Backend)

// NewNote makes an empty text note on the desktop (the tray's "New note").
func (s *Server) NewNote() error {
	_, err := s.notes.create("windows", protocol.NoteCreate{}, nil, s.NoteSettings(), nil, "")
	return err
}

// NoteWindows implements notes.Backend.
func (s *Server) NoteWindows() []notes.Window {
	return s.notes.windows(s.NoteSettings().Theme == "dark")
}

// NoteChanges implements notes.Backend.
func (s *Server) NoteChanges() (<-chan struct{}, func()) {
	ch, stop := s.notes.subscribeHost()
	return ch, stop
}

// NoteWindowURL implements notes.Backend: a one-time link that signs the
// window in (a session for the note API only) and opens the note.
func (s *Server) NoteWindowURL(id string) (string, error) {
	base, err := s.panelLoopbackURL()
	if err != nil {
		return "", err
	}
	return base + "/api/notes/enter?ticket=" + s.notes.ticket() + "&id=" + url.QueryEscape(id), nil
}

// SetNoteBounds implements notes.Backend.
func (s *Server) SetNoteBounds(id string, b notes.Bounds) { s.notes.setBounds(id, b) }

// HideNote implements notes.Backend.
func (s *Server) HideNote(id string) {
	off := false
	_, _ = s.notes.update(id, noteChange{Open: &off}, nil, "")
}

// NoteDefaultSize implements notes.Backend.
func (s *Server) NoteDefaultSize() (int, int) {
	set := s.NoteSettings()
	return set.Width, set.Height
}

// panelLoopbackURL is the panel as seen from this machine.
func (s *Server) panelLoopbackURL() (string, error) {
	s.cfgMu.Lock()
	addr := s.cfg.PanelListen
	s.cfgMu.Unlock()
	if addr == "" {
		addr = "127.0.0.1:7444"
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "", err
	}
	ip := net.ParseIP(host)
	switch {
	case host == "" || (ip != nil && ip.IsUnspecified() && ip.To4() != nil) || host == "localhost":
		host = "127.0.0.1"
	case ip != nil && ip.IsUnspecified():
		host = "::1"
	}
	return "http://" + net.JoinHostPort(host, port), nil
}

// ---------------------------------------------------------------- panel API (panel and note windows)

func noteErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errNoteNotFound):
		writeErr(w, http.StatusNotFound, err)
	case errors.Is(err, errNoteForbidden):
		writeErr(w, http.StatusForbidden, err)
	case errors.Is(err, errNoteConflict), errors.Is(err, errNoteStale):
		writeErr(w, http.StatusConflict, err)
	default:
		writeErr(w, http.StatusBadRequest, err)
	}
}

// panelNote is a note as the panel and note windows see it.
type panelNote struct {
	noteRec
	OriginName       string `json:"originName,omitempty"`
	OwnerName        string `json:"ownerName,omitempty"`
	OwnerWSLInstance string `json:"ownerWslInstance,omitempty"`
}

func (s *Server) panelNote(r noteRec) panelNote {
	r.Scope = noteScope(r.Scope)
	p := panelNote{noteRec: r}
	if dev, ok := strings.CutPrefix(r.Origin, "wsl:"); ok {
		p.OriginName = s.reg.name(dev)
	}
	if r.OwnerDevice != "" {
		p.OwnerName = s.reg.name(r.OwnerDevice)
		p.OwnerWSLInstance = s.reg.wslInstance(r.OwnerDevice)
	}
	return p
}

func preview(text string) string {
	if utf8.RuneCountInString(text) > notePreviewRunes {
		text = string([]rune(text)[:notePreviewRunes]) + "…"
	}
	return text
}

// apiNoteEnter signs a note window in with its one-time ticket and opens
// the note page. The session is good for the note API only.
func (s *Server) apiNoteEnter(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if !isLoopback(r.RemoteAddr) || !s.notes.redeem(q.Get("ticket")) {
		writeErr(w, http.StatusForbidden, errors.New("this link is for note windows only"))
		return
	}
	if ss := s.panel.current(r); ss == nil || !ss.notesOnly {
		s.panel.startScoped(w, true)
	}
	http.Redirect(w, r, "/note.html?id="+url.QueryEscape(q.Get("id")), http.StatusSeeOther)
}

func (s *Server) apiNoteSession(w http.ResponseWriter, r *http.Request) {
	ss := s.panel.current(r)
	writeJSON(w, map[string]any{"csrf": ss.csrf, "settings": s.NoteSettings()})
}

// apiNotes lists notes for the management page (text cut to a preview).
// Optional query filters: ?scope=global|instance, ?device=<id>, ?wslInstance=<name>.
func (s *Server) apiNotes(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	scopeFilter := strings.TrimSpace(q.Get("scope"))
	deviceFilter := strings.TrimSpace(q.Get("device"))
	wslFilter := strings.TrimSpace(q.Get("wslInstance"))
	var allowedDevices map[string]bool
	if deviceFilter != "" || wslFilter != "" {
		allowedDevices = map[string]bool{}
		for _, id := range s.reg.resolveDevices(deviceFilter, wslFilter) {
			allowedDevices[id] = true
		}
	}
	list := s.notes.list()
	out := make([]panelNote, 0, len(list))
	for _, rec := range list {
		sc := noteScope(rec.Scope)
		if scopeFilter != "" && sc != scopeFilter {
			continue
		}
		if allowedDevices != nil {
			if sc != protocol.NoteScopeInstance || !allowedDevices[rec.OwnerDevice] {
				continue
			}
		}
		rec.Preview = preview(rec.Text)
		rec.Text = ""
		out = append(out, s.panelNote(rec))
	}
	writeJSON(w, map[string]any{"notes": out, "settings": s.NoteSettings()})
}

func (s *Server) apiNote(w http.ResponseWriter, r *http.Request) {
	rec, kids, ok := s.notes.getWith(r.PathValue("id"))
	if !ok {
		noteErr(w, errNoteNotFound)
		return
	}
	items := make([]panelNote, 0, len(kids))
	for _, k := range kids {
		items = append(items, s.panelNote(k))
	}
	writeJSON(w, map[string]any{"note": s.panelNote(rec), "items": items})
}

func (s *Server) apiNoteCreate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		protocol.NoteCreate
		// Near: the window this note was made from (its + button): the new
		// one goes beside it, at its size (the host keeps it on the screen).
		Near string `json:"near,omitempty"`
	}
	if !decode(w, r, &body) {
		return
	}
	req := body.NoteCreate
	set := s.NoteSettings()
	var at notes.Bounds
	if src, ok := s.notes.get(body.Near); ok && src.Parent == "" && src.Bounds.W > 0 {
		b := src.Bounds
		at = notes.Bounds{X: b.X + b.W + 12, Y: b.Y, W: b.W, H: b.H}
	}
	if req.Kind == protocol.NoteGroup && req.Parent == "" {
		// A new group starts with one empty note to write in.
		g, err := s.notes.createAt("windows", req, nil, set, nil, r.Header.Get(editorHeader), at)
		if err != nil {
			noteErr(w, err)
			return
		}
		_, _ = s.notes.create("windows", protocol.NoteCreate{Parent: g.ID}, nil, set, nil, r.Header.Get(editorHeader))
		g, _ = s.notes.get(g.ID)
		writeJSON(w, s.panelNote(g))
		return
	}
	rec, err := s.notes.createAt("windows", req, nil, set, nil, r.Header.Get(editorHeader), at)
	if err != nil {
		noteErr(w, err)
		return
	}
	writeJSON(w, s.panelNote(rec))
}

func (s *Server) apiNoteUpdate(w http.ResponseWriter, r *http.Request) {
	var req noteChange
	if !decode(w, r, &req) {
		return
	}
	rec, err := s.notes.update(r.PathValue("id"), req, nil, r.Header.Get(editorHeader))
	if err != nil {
		noteErr(w, err)
		return
	}
	writeJSON(w, s.panelNote(rec))
}

func (s *Server) apiNoteDelete(w http.ResponseWriter, r *http.Request) {
	if err := s.notes.remove(r.PathValue("id"), nil, r.Header.Get(editorHeader)); err != nil {
		noteErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) apiNoteMove(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Parent string `json:"parent"`
		Index  *int   `json:"index"`
	}
	if !decode(w, r, &req) {
		return
	}
	index := -1
	if req.Index != nil {
		index = *req.Index
	}
	rec, err := s.notes.move(r.PathValue("id"), req.Parent, index, r.Header.Get(editorHeader))
	if err != nil {
		noteErr(w, err)
		return
	}
	writeJSON(w, s.panelNote(rec))
}

func (s *Server) apiNoteMerge(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SourceID string `json:"sourceId"`
		TargetID string `json:"targetId"`
	}
	if !decode(w, r, &req) {
		return
	}
	rec, err := s.notes.merge(req.SourceID, req.TargetID, s.NoteSettings(), r.Header.Get(editorHeader))
	if err != nil {
		noteErr(w, err)
		return
	}
	writeJSON(w, s.panelNote(rec))
}

// apiNotesBatch changes the notes selected in the panel at once.
func (s *Server) apiNotesBatch(w http.ResponseWriter, r *http.Request) {
	var req noteBatch
	if !decode(w, r, &req) {
		return
	}
	n, err := s.notes.batch(req, r.Header.Get(editorHeader))
	if err != nil {
		noteErr(w, err)
		return
	}
	writeJSON(w, map[string]int{"changed": n})
}

func (s *Server) apiNotesOpen(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Open bool `json:"open"`
	}
	if !decode(w, r, &req) {
		return
	}
	s.notes.setAllOpen(req.Open)
	w.WriteHeader(http.StatusNoContent)
}

func readImageBody(r *http.Request) (notePNG, error) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxNoteImageBytes+1))
	if err != nil {
		return notePNG{}, err
	}
	return decodeNoteImage(body)
}

func (s *Server) apiNoteAddImage(w http.ResponseWriter, r *http.Request) {
	im, err := readImageBody(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	rec, err := s.notes.addImages(r.PathValue("id"), []notePNG{im}, nil, r.Header.Get(editorHeader))
	if err != nil {
		noteErr(w, err)
		return
	}
	writeJSON(w, s.panelNote(rec))
}

func (s *Server) apiNoteDeleteImage(w http.ResponseWriter, r *http.Request) {
	rec, err := s.notes.deleteImage(r.PathValue("id"), r.PathValue("img"), nil, r.Header.Get(editorHeader))
	if err != nil {
		noteErr(w, err)
		return
	}
	writeJSON(w, s.panelNote(rec))
}

func (s *Server) serveNoteImage(w http.ResponseWriter, r *http.Request) bool {
	b, err := s.notes.image(r.PathValue("id"), r.PathValue("img"))
	if err != nil {
		noteErr(w, err)
		return false
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable") // image IDs are never reused
	_, _ = w.Write(b)
	return true
}

func (s *Server) apiNoteImage(w http.ResponseWriter, r *http.Request) { s.serveNoteImage(w, r) }

// apiClipboardToNote pins a clipboard image to the desktop as a new note.
func (s *Server) apiClipboardToNote(w http.ResponseWriter, r *http.Request) {
	item, pngBytes, ok := s.clip.get(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, errClipNotFound)
		return
	}
	im, err := decodeNoteImage(pngBytes)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	rec, err := s.notes.create("windows", protocol.NoteCreate{Kind: protocol.NoteImages, Title: item.Note},
		[]notePNG{im}, s.NoteSettings(), nil, "")
	if err != nil {
		noteErr(w, err)
		return
	}
	writeJSON(w, s.panelNote(rec))
}

func (s *Server) apiNoteSettings(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, s.NoteSettings())
}

func (s *Server) apiSaveNoteSettings(w http.ResponseWriter, r *http.Request) {
	var req NoteSettings
	if !decode(w, r, &req) {
		return
	}
	if err := s.saveNoteSettings(req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, s.NoteSettings())
}

// apiNoteEvents streams which notes changed (server-sent events).
func (s *Server) apiNoteEvents(w http.ResponseWriter, r *http.Request) {
	ch, stop := s.notes.subscribe()
	defer stop()
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	fmt.Fprint(w, "retry: 2000\n\n")
	if rc.Flush() != nil {
		return
	}
	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case ev, ok := <-ch:
			if !ok { // shutting down
				return
			}
			b, _ := json.Marshal(ev)
			fmt.Fprintf(w, "data: %s\n\n", b)
		case <-ping.C:
			fmt.Fprint(w, ": ping\n\n")
		}
		if rc.Flush() != nil {
			return
		}
	}
}

// ---------------------------------------------------------------- sync API (clients)

// clientNoteCheck: what a client may do with a note.
type clientAccess struct {
	dev string
}

func (a clientAccess) own(r *noteRec) bool { return r.Origin == "wsl:"+a.dev }

func (a clientAccess) scopeVisible(r *noteRec) bool {
	if noteScope(r.Scope) == protocol.NoteScopeInstance {
		return a.dev != "" && r.OwnerDevice == a.dev
	}
	return true
}

func (a clientAccess) visible(r, parent *noteRec) bool {
	if r.Private || (parent != nil && parent.Private) {
		return false
	}
	if !a.scopeVisible(r) {
		return false
	}
	if parent != nil && !a.scopeVisible(parent) {
		return false
	}
	return true
}

func (a clientAccess) writable(r, parent *noteRec) bool {
	return a.visible(r, parent) && (a.own(r) || r.Assigned || (parent != nil && (parent.Assigned || a.own(parent))))
}

// write is the noteCheck for changes.
func (a clientAccess) write(r, parent *noteRec) error {
	if !a.visible(r, parent) {
		return errNoteNotFound
	}
	if !a.writable(r, parent) {
		return errNoteForbidden
	}
	return nil
}

// del is the noteCheck for deleting: own notes only.
func (a clientAccess) del(r, parent *noteRec) error {
	if !a.visible(r, parent) {
		return errNoteNotFound
	}
	if !a.own(r) {
		return errors.New("clients can only delete notes they created")
	}
	return nil
}

func (s *Server) clientNote(r noteRec, parent *noteRec, a clientAccess) protocol.Note {
	n := r.Note
	n.Scope = noteScope(n.Scope)
	n.Writable = a.writable(&r, parent)
	open := r.Open // noteRec.Open, the window; a note in a group shows in its group's
	if parent != nil {
		open = parent.Open
	}
	n.Open = &open
	if dev, ok := strings.CutPrefix(r.Origin, "wsl:"); ok {
		n.OriginName = s.reg.name(dev)
	}
	return n
}

// clientGate checks the settings and who is asking.
func (s *Server) clientGate(w http.ResponseWriter, r *http.Request, write bool) (clientAccess, bool) {
	set := s.NoteSettings()
	if !set.ClientRead || (write && !set.ClientWrite) {
		what := "reading"
		if write {
			what = "writing"
		}
		writeErr(w, http.StatusForbidden, fmt.Errorf("%s sticky notes is turned off on the server (panel → Sticky notes)", what))
		return clientAccess{}, false
	}
	dev := r.Header.Get(protocol.HeaderDevice)
	if dev == "" && write {
		writeErr(w, http.StatusBadRequest, errors.New("missing "+protocol.HeaderDevice))
		return clientAccess{}, false
	}
	return clientAccess{dev: dev}, true
}

func (s *Server) handleNotes(w http.ResponseWriter, r *http.Request) {
	a, ok := s.clientGate(w, r, false)
	if !ok {
		return
	}
	scopeFilter := strings.TrimSpace(r.URL.Query().Get("scope"))
	if scopeFilter != "" && !validNoteScope(scopeFilter) {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("scope %q: want global or instance", scopeFilter))
		return
	}
	all := s.notes.list()
	byID := make(map[string]*noteRec, len(all))
	for i := range all {
		byID[all[i].ID] = &all[i]
	}
	out := protocol.NoteList{Notes: []protocol.Note{}}
	for _, rec := range all {
		parent := byID[rec.Parent]
		if !a.visible(&rec, parent) {
			continue
		}
		if scopeFilter != "" && noteScope(rec.Scope) != scopeFilter {
			continue
		}
		rec.Children = visibleChildren(rec.Children, byID, a, &rec)
		rec.Preview = preview(rec.Text)
		rec.Text = ""
		out.Notes = append(out.Notes, s.clientNote(rec, parent, a))
	}
	writeJSON(w, out)
}

func visibleChildren(ids []string, byID map[string]*noteRec, a clientAccess, parent *noteRec) []string {
	var out []string
	for _, c := range ids {
		if k := byID[c]; k != nil && a.visible(k, parent) {
			out = append(out, c)
		}
	}
	return out
}

// clientLookup returns a note the client may see, with its parent.
func (s *Server) clientLookup(w http.ResponseWriter, id string, a clientAccess) (noteRec, *noteRec, []noteRec, bool) {
	rec, kids, ok := s.notes.getWith(id)
	var parent *noteRec
	if ok && rec.Parent != "" {
		if p, found := s.notes.get(rec.Parent); found {
			parent = &p
		}
	}
	if !ok || !a.visible(&rec, parent) {
		writeErr(w, http.StatusNotFound, errNoteNotFound)
		return noteRec{}, nil, nil, false
	}
	return rec, parent, kids, true
}

func (s *Server) handleNote(w http.ResponseWriter, r *http.Request) {
	a, ok := s.clientGate(w, r, false)
	if !ok {
		return
	}
	rec, parent, kids, ok := s.clientLookup(w, r.PathValue("id"), a)
	if !ok {
		return
	}
	out := s.clientNote(rec, parent, a)
	out.Children = nil
	seen := map[string]uint64{rec.ID: rec.Rev}
	for _, k := range kids {
		if a.visible(&k, &rec) {
			out.Children = append(out.Children, k.ID)
			out.Items = append(out.Items, s.clientNote(k, &rec, a))
			seen[k.ID] = k.Rev
		}
	}
	s.notes.markSeen(a.dev, seen)
	title := rec.Title
	if title == "" {
		title = preview(rec.Text)
		if utf8.RuneCountInString(title) > 40 {
			title = string([]rune(title)[:40]) + "…"
		}
	}
	s.ev.add(Event{Kind: "note", ConnectionID: a.dev, Code: "noteRead",
		Params: map[string]any{"name": s.reg.name(a.dev), "note": rec.ID, "title": title}})
	writeJSON(w, out)
}

func (s *Server) handleNoteImage(w http.ResponseWriter, r *http.Request) {
	a, ok := s.clientGate(w, r, false)
	if !ok {
		return
	}
	if _, _, _, ok := s.clientLookup(w, r.PathValue("id"), a); !ok {
		return
	}
	s.serveNoteImage(w, r)
}

// handleNoteCreate makes a note from JSON (NoteCreate) or multipart
// ("note" = NoteCreate JSON, "image" = one or more image files).
func (s *Server) handleNoteCreate(w http.ResponseWriter, r *http.Request) {
	a, ok := s.clientGate(w, r, true)
	if !ok {
		return
	}
	var req protocol.NoteCreate
	var imgs []notePNG
	mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mt == "multipart/form-data" {
		r.Body = http.MaxBytesReader(w, r.Body, maxNoteImages*maxNoteImageBytes+maxNoteTextBytes*2)
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		defer r.MultipartForm.RemoveAll()
		if v := r.FormValue("note"); v != "" {
			if err := json.Unmarshal([]byte(v), &req); err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
		}
		for _, fh := range r.MultipartForm.File["image"] {
			f, err := fh.Open()
			if err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
			b, err := io.ReadAll(io.LimitReader(f, maxNoteImageBytes+1))
			f.Close()
			if err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
			im, err := decodeNoteImage(b)
			if err != nil {
				writeErr(w, http.StatusBadRequest, fmt.Errorf("%s: %w", fh.Filename, err))
				return
			}
			imgs = append(imgs, im)
		}
	} else {
		if err := json.NewDecoder(io.LimitReader(r.Body, maxNoteTextBytes*2)).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
	}
	if req.Parent != "" {
		if _, _, _, ok := s.clientLookup(w, req.Parent, a); !ok {
			return
		}
		// Child inherits group scope & owner.
		req.Scope = ""
		req.OwnerDevice = ""
	} else {
		// Clients default to instance-scoped notes unless --global is requested.
		if req.Scope == "" {
			req.Scope = protocol.NoteScopeInstance
		}
		if req.Scope == protocol.NoteScopeInstance {
			req.OwnerDevice = a.dev
		} else {
			req.OwnerDevice = ""
		}
	}
	rec, err := s.notes.create("wsl:"+a.dev, req, imgs, s.NoteSettings(), a.write, "")
	if err != nil {
		noteErr(w, err)
		return
	}
	s.reg.add(a.dev, int64(rec.Size), 0)
	s.notes.markSeen(a.dev, map[string]uint64{rec.ID: rec.Rev})
	s.ev.add(Event{Kind: "note", ConnectionID: a.dev, Code: "noteCreated",
		Params: map[string]any{"name": s.reg.name(a.dev), "note": rec.ID, "title": rec.Title}})
	writeJSON(w, s.clientNoteOf(rec, a))
}

// clientNoteOf is clientNote, looking the parent up.
func (s *Server) clientNoteOf(rec noteRec, a clientAccess) protocol.Note {
	var parent *noteRec
	if rec.Parent != "" {
		if p, ok := s.notes.get(rec.Parent); ok {
			parent = &p
		}
	}
	return s.clientNote(rec, parent, a)
}

func (s *Server) handleNoteUpdate(w http.ResponseWriter, r *http.Request) {
	a, ok := s.clientGate(w, r, true)
	if !ok {
		return
	}
	var req protocol.NoteUpdate
	if err := json.NewDecoder(io.LimitReader(r.Body, maxNoteTextBytes*2)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	// Replacing the text or title needs the current revision (read first);
	// appending loses nothing and doesn't.
	replaces := req.Text != nil || req.Title != nil
	upToDate := false
	check := func(rec, parent *noteRec) error {
		if err := a.write(rec, parent); err != nil {
			return err
		}
		upToDate = s.notes.upToDateLocked(a.dev, rec)
		if replaces && !upToDate {
			return staleErr(rec.ID)
		}
		return nil
	}
	rec, err := s.notes.update(r.PathValue("id"), noteChange{NoteUpdate: req}, check, "")
	if err != nil {
		noteErr(w, err)
		return
	}
	if upToDate { // it knew the note before, so it knows it after its change
		s.notes.markSeen(a.dev, map[string]uint64{rec.ID: rec.Rev})
	}
	writeJSON(w, s.clientNoteOf(rec, a))
}

func (s *Server) handleNoteAddImage(w http.ResponseWriter, r *http.Request) {
	a, ok := s.clientGate(w, r, true)
	if !ok {
		return
	}
	im, err := readImageBody(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	upToDate := false // adding loses nothing: no need to have read it first
	check := func(rec, parent *noteRec) error {
		if err := a.write(rec, parent); err != nil {
			return err
		}
		upToDate = s.notes.upToDateLocked(a.dev, rec)
		return nil
	}
	rec, err := s.notes.addImages(r.PathValue("id"), []notePNG{im}, check, "")
	if err != nil {
		noteErr(w, err)
		return
	}
	if upToDate {
		s.notes.markSeen(a.dev, map[string]uint64{rec.ID: rec.Rev})
	}
	s.reg.add(a.dev, int64(len(im.png)), 0)
	writeJSON(w, s.clientNoteOf(rec, a))
}

func (s *Server) handleNoteDelete(w http.ResponseWriter, r *http.Request) {
	a, ok := s.clientGate(w, r, true)
	if !ok {
		return
	}
	// Deleting needs the current revision too, of the note and of the notes
	// in it (a group), so the user's edits aren't lost unseen.
	check := func(rec, parent *noteRec) error {
		if err := a.del(rec, parent); err != nil {
			return err
		}
		if !s.notes.upToDateLocked(a.dev, rec) {
			return staleErr(rec.ID)
		}
		for _, c := range s.notes.childrenLocked(rec) {
			if a.visible(c, rec) && !s.notes.upToDateLocked(a.dev, c) {
				return staleErr(rec.ID)
			}
		}
		return nil
	}
	if err := s.notes.remove(r.PathValue("id"), check, ""); err != nil {
		noteErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
