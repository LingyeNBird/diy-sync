package server

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"fdsync/internal/notes"
	"fdsync/internal/protocol"
)

func newNoteServer(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	s, err := New(Config{Token: "tok", DataDir: t.TempDir(), PlainHTTP: true}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	hs := httptest.NewServer(s.Handler())
	t.Cleanup(func() { hs.Close(); s.Close() })
	return s, hs
}

// call makes a sync API request as client dev.
func call(t *testing.T, hs *httptest.Server, dev, method, path string, body any) (int, []byte) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, hs.URL+protocol.APIPrefix+path, rd)
	req.Header.Set("Authorization", "Bearer tok")
	req.Header.Set(protocol.HeaderDevice, dev)
	resp, err := hs.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, b
}

func ptr[T any](v T) *T { return &v }

func TestNoteClientAccess(t *testing.T) {
	s, hs := newNoteServer(t)
	mine, err := s.notes.create("windows", protocol.NoteCreate{Text: "secret plan"}, nil, s.NoteSettings(), nil, "")
	if err != nil {
		t.Fatal(err)
	}

	// A client sees the user's note but can't write it.
	code, b := call(t, hs, "c-a", "GET", "/notes", nil)
	if code != 200 || !strings.Contains(string(b), mine.ID) || strings.Contains(string(b), `"text":`) {
		t.Fatalf("list: %d %s", code, b)
	}
	if code, _ := call(t, hs, "c-a", "PATCH", "/notes/"+mine.ID, protocol.NoteUpdate{Text: ptr("x")}); code != 403 {
		t.Fatalf("write unassigned: %d", code)
	}
	// Assigned: it may write, not delete.
	if _, err := s.notes.update(mine.ID, noteChange{Assigned: ptr(true)}, nil, ""); err != nil {
		t.Fatal(err)
	}
	if code, b := call(t, hs, "c-a", "PATCH", "/notes/"+mine.ID, protocol.NoteUpdate{Append: ptr("step 2")}); code != 200 {
		t.Fatalf("write assigned: %d %s", code, b)
	}
	if r, _ := s.notes.get(mine.ID); r.Text != "secret plan\nstep 2" {
		t.Fatalf("text %q", r.Text)
	}
	if code, _ := call(t, hs, "c-a", "DELETE", "/notes/"+mine.ID, nil); code == 204 {
		t.Fatal("a client deleted the user's note")
	}
	// Private: gone for clients.
	if _, err := s.notes.update(mine.ID, noteChange{Private: ptr(true)}, nil, ""); err != nil {
		t.Fatal(err)
	}
	if code, _ := call(t, hs, "c-a", "GET", "/notes/"+mine.ID, nil); code != 404 {
		t.Fatalf("private get: %d", code)
	}
	if _, b := call(t, hs, "c-a", "GET", "/notes", nil); strings.Contains(string(b), `"`+mine.ID+`"`) {
		t.Fatalf("private note listed: %s", b)
	}

	// Its own note (default: instance-scoped): write and delete; another client can't see it (404).
	code, b = call(t, hs, "c-a", "POST", "/notes", protocol.NoteCreate{Text: "# hi", View: "markdown"})
	if code != 200 {
		t.Fatalf("create: %d %s", code, b)
	}
	var own protocol.Note
	_ = json.Unmarshal(b, &own)
	if !own.Writable || own.Origin != "wsl:c-a" || own.Scope != protocol.NoteScopeInstance {
		t.Fatalf("created: %+v", own)
	}
	if code, _ := call(t, hs, "c-b", "PATCH", "/notes/"+own.ID, protocol.NoteUpdate{Text: ptr("x")}); code != 404 {
		t.Fatalf("other client accessed instance note: %d", code)
	}
	// A global note created by c-a: another client may read it, not write it (403).
	code, b = call(t, hs, "c-a", "POST", "/notes", protocol.NoteCreate{Text: "shared", Scope: protocol.NoteScopeGlobal})
	if code != 200 {
		t.Fatalf("create global: %d %s", code, b)
	}
	var shared protocol.Note
	_ = json.Unmarshal(b, &shared)
	if code, _ := call(t, hs, "c-b", "PATCH", "/notes/"+shared.ID, protocol.NoteUpdate{Text: ptr("x")}); code != 403 {
		t.Fatalf("other client wrote global note: %d", code)
	}
	if code, _ := call(t, hs, "c-a", "PATCH", "/notes/"+own.ID, protocol.NoteUpdate{Text: ptr("y"), Rev: own.Rev + 5}); code != 409 {
		t.Fatalf("stale rev: %d", code)
	}
	if code, _ := call(t, hs, "c-a", "DELETE", "/notes/"+own.ID, nil); code != 204 {
		t.Fatalf("delete own: %d", code)
	}

	// Writing can be turned off.
	set := s.NoteSettings()
	set.ClientWrite = false
	if err := s.saveNoteSettings(set); err != nil {
		t.Fatal(err)
	}
	if code, _ := call(t, hs, "c-a", "POST", "/notes", protocol.NoteCreate{Text: "x"}); code != 403 {
		t.Fatalf("create while off: %d", code)
	}
}

func TestNoteGroupsAndImages(t *testing.T) {
	s, hs := newNoteServer(t)
	set := s.NoteSettings()
	g, err := s.notes.create("windows", protocol.NoteCreate{Kind: protocol.NoteGroup, Title: "todo"}, nil, set, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.notes.create("windows", protocol.NoteCreate{Kind: protocol.NoteGroup, Parent: g.ID}, nil, set, nil, ""); err == nil {
		t.Fatal("a group went into a group")
	}
	// A client may add notes to an assigned group only.
	if code, _ := call(t, hs, "c-a", "POST", "/notes", protocol.NoteCreate{Parent: g.ID, Text: "a"}); code != 403 {
		t.Fatalf("add to unassigned group: %d", code)
	}
	_, _ = s.notes.update(g.ID, noteChange{Assigned: ptr(true)}, nil, "")
	code, b := call(t, hs, "c-a", "POST", "/notes", protocol.NoteCreate{Parent: g.ID, Text: "a"})
	if code != 200 {
		t.Fatalf("add to assigned group: %d %s", code, b)
	}
	var child protocol.Note
	_ = json.Unmarshal(b, &child)
	code, b = call(t, hs, "c-b", "GET", "/notes/"+g.ID, nil)
	var got protocol.Note
	_ = json.Unmarshal(b, &got)
	if code != 200 || len(got.Items) != 1 || got.Items[0].Text != "a" {
		t.Fatalf("group read: %d %s", code, b)
	}
	// Only top-level open notes get windows.
	if w := s.NoteWindows(); len(w) != 1 || w[0].ID != g.ID {
		t.Fatalf("windows %+v", w)
	}
	// Out of the group: its own window.
	if _, err := s.notes.move(child.ID, "", -1, ""); err != nil {
		t.Fatal(err)
	}
	if w := s.NoteWindows(); len(w) != 2 {
		t.Fatalf("windows after move %+v", w)
	}
	if g2, _ := s.notes.get(g.ID); len(g2.Children) != 0 {
		t.Fatalf("children %v", g2.Children)
	}

	// Images: an empty text note becomes an image note and back.
	img := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	img.Set(1, 1, color.NRGBA{255, 0, 0, 255})
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	im, err := decodeNoteImage(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	n, _ := s.notes.create("windows", protocol.NoteCreate{}, nil, set, nil, "")
	n, err = s.notes.addImages(n.ID, []notePNG{im}, nil, "")
	if err != nil || n.Kind != protocol.NoteImages || len(n.Images) != 1 || n.Images[0].Width != 3 {
		t.Fatalf("add image: %+v %v", n, err)
	}
	if _, err := s.notes.update(n.ID, noteChange{NoteUpdate: protocol.NoteUpdate{Text: ptr("x")}}, nil, ""); err == nil {
		t.Fatal("text on an image note")
	}
	if b, err := s.notes.image(n.ID, n.Images[0].ID); err != nil || !bytes.Equal(b, buf.Bytes()) {
		t.Fatalf("image read: %v", err)
	}
	n, err = s.notes.deleteImage(n.ID, n.Images[0].ID, nil, "")
	if err != nil || n.Kind != protocol.NoteImages || len(n.Images) != 0 {
		t.Fatalf("delete image: %+v %v", n, err)
	}
	// An empty image note takes text: it becomes a text note.
	if n, err = s.notes.update(n.ID, noteChange{NoteUpdate: protocol.NoteUpdate{Text: ptr("x")}}, nil, ""); err != nil || n.Kind != protocol.NoteText {
		t.Fatalf("text into empty image note: %+v %v", n, err)
	}

	// Everything survives a restart; deleting a group deletes its notes.
	s.notes = openNoteStore(s.notes.dir, s.log)
	if len(s.notes.list()) != 3 {
		t.Fatalf("after reload: %d notes", len(s.notes.list()))
	}
	_, _ = s.notes.move(child.ID, g.ID, 0, "")
	if err := s.notes.remove(g.ID, nil, ""); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.notes.get(child.ID); ok {
		t.Fatal("child outlived its group")
	}
}

func TestNoteSettingsClean(t *testing.T) {
	set := NotesConfig{}.settings()
	set.FontFamily = `Segoe UI; } body { color: red`
	set.FontSize = 99
	c, err := set.config()
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(c.FontFamily, ";{}") || c.FontSize != 32 {
		t.Fatalf("%+v", c)
	}
	set.Color = "neon"
	if _, err := set.config(); err == nil {
		t.Fatal("unknown color accepted")
	}
}

func TestNoteNear(t *testing.T) {
	s, _ := newNoteServer(t)
	src, _ := s.notes.create("windows", protocol.NoteCreate{}, nil, s.NoteSettings(), nil, "")
	s.notes.setBounds(src.ID, notes.Bounds{X: 100, Y: 50, W: 300, H: 280})
	w := httptest.NewRecorder()
	s.apiNoteCreate(w, httptest.NewRequest("POST", "/api/notes", strings.NewReader(`{"near":"`+src.ID+`"}`)))
	var got noteRec
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	if w.Code != 200 || got.Bounds != (notes.Bounds{X: 412, Y: 50, W: 300, H: 280}) {
		t.Fatalf("%d %+v", w.Code, got.Bounds)
	}
}

func TestNoteBatch(t *testing.T) {
	s, _ := newNoteServer(t)
	set := s.NoteSettings()
	mk := func(c protocol.NoteCreate) noteRec {
		t.Helper()
		r, err := s.notes.create("windows", c, nil, set, nil, "")
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	g := mk(protocol.NoteCreate{Kind: protocol.NoteGroup})
	c := mk(protocol.NoteCreate{Parent: g.ID, Text: "child"})
	a := mk(protocol.NoteCreate{Text: "a"})
	b := mk(protocol.NoteCreate{Text: "b"})
	other := mk(protocol.NoteCreate{Text: "keep"})

	// Hide skips the note in the group; show brings the rest back.
	if n, err := s.notes.batch(noteBatch{IDs: []string{g.ID, c.ID, a.ID}, Action: "hide"}, ""); err != nil || n != 2 {
		t.Fatalf("hide: %d %v", n, err)
	}
	if r, _ := s.notes.get(a.ID); r.Open {
		t.Fatal("a still open")
	}
	if n, _ := s.notes.batch(noteBatch{IDs: []string{g.ID, a.ID, b.ID}, Action: "show"}, ""); n != 2 {
		t.Fatalf("show: %d", n)
	}
	if _, err := s.notes.batch(noteBatch{IDs: []string{a.ID}, Action: "color", Color: "nope"}, ""); err == nil {
		t.Fatal("unknown colour taken")
	}
	if n, _ := s.notes.batch(noteBatch{IDs: []string{a.ID, b.ID}, Action: "color", Color: "blue"}, ""); n != 2 {
		t.Fatalf("color: %d", n)
	}
	// Move skips groups and notes already there.
	if n, err := s.notes.batch(noteBatch{IDs: []string{a.ID, b.ID, c.ID, g.ID}, Action: "move", Parent: g.ID}, ""); err != nil || n != 2 {
		t.Fatalf("move: %d %v", n, err)
	}
	if r, _ := s.notes.get(g.ID); len(r.Children) != 3 {
		t.Fatalf("group children %v", r.Children)
	}
	if _, err := s.notes.batch(noteBatch{IDs: []string{a.ID}, Action: "move", Parent: other.ID}, ""); err == nil {
		t.Fatal("moved into a text note")
	}
	// Deleting the group and its notes: the notes go with the group.
	if n, err := s.notes.batch(noteBatch{IDs: []string{g.ID, c.ID, a.ID}, Action: "delete"}, ""); err != nil || n != 1 {
		t.Fatalf("delete: %d %v", n, err)
	}
	if l := s.notes.list(); len(l) != 1 || l[0].ID != other.ID {
		t.Fatalf("left %+v", l)
	}
	if _, err := s.notes.batch(noteBatch{IDs: []string{"x"}, Action: "explode"}, ""); err == nil {
		t.Fatal("unknown action taken")
	}
}

func TestNoteClientOpen(t *testing.T) {
	s, hs := newNoteServer(t)
	set := s.NoteSettings()
	g, _ := s.notes.create("windows", protocol.NoteCreate{Kind: protocol.NoteGroup}, nil, set, nil, "")
	child, _ := s.notes.create("windows", protocol.NoteCreate{Parent: g.ID, Text: "in the group"}, nil, set, nil, "")
	shut, _ := s.notes.create("windows", protocol.NoteCreate{Text: "closed"}, nil, set, nil, "")
	_, _ = s.notes.update(shut.ID, noteChange{Open: ptr(false)}, nil, "")

	code, b := call(t, hs, "c-a", "GET", "/notes", nil)
	var l protocol.NoteList
	_ = json.Unmarshal(b, &l)
	if code != 200 {
		t.Fatalf("list: %d %s", code, b)
	}
	open := map[string]*bool{}
	for _, n := range l.Notes {
		open[n.ID] = n.Open
	}
	if p := open[g.ID]; p == nil || !*p {
		t.Fatalf("group open: %v", p)
	}
	if p := open[child.ID]; p == nil || !*p {
		t.Fatalf("a note in an open group is open: %v", p)
	}
	if p := open[shut.ID]; p == nil || *p {
		t.Fatalf("closed note: %v", p)
	}
	// A note in a closed group is closed too, also read on its own.
	_, _ = s.notes.update(g.ID, noteChange{Open: ptr(false)}, nil, "")
	_, b = call(t, hs, "c-a", "GET", "/notes/"+child.ID, nil)
	var n protocol.Note
	_ = json.Unmarshal(b, &n)
	if n.Open == nil || *n.Open {
		t.Fatalf("note in a closed group: %s", b)
	}
}

func TestNoteReadBeforeWrite(t *testing.T) {
	s, hs := newNoteServer(t)
	set := s.NoteSettings()
	text := func(v string) *string { return &v }
	// A note of the user's, assigned to clients.
	u, _ := s.notes.create("windows", protocol.NoteCreate{Text: "user"}, nil, set, nil, "")
	_, _ = s.notes.update(u.ID, noteChange{Assigned: ptr(true)}, nil, "")
	path := "/notes/" + u.ID

	if code, b := call(t, hs, "c-a", "PATCH", path, protocol.NoteUpdate{Text: text("ai")}); code != 409 || !strings.Contains(string(b), "fdsync note get "+u.ID) {
		t.Fatalf("write unread: %d %s", code, b)
	}
	// Appending loses nothing: no read needed.
	if code, b := call(t, hs, "c-a", "PATCH", path, protocol.NoteUpdate{Append: text("more")}); code != 200 {
		t.Fatalf("append unread: %d %s", code, b)
	}
	// ...and it doesn't count as having read what was there.
	if code, _ := call(t, hs, "c-a", "PATCH", path, protocol.NoteUpdate{Text: text("ai")}); code != 409 {
		t.Fatalf("write after an unread append: %d", code)
	}
	call(t, hs, "c-a", "GET", path, nil)
	if code, b := call(t, hs, "c-a", "PATCH", path, protocol.NoteUpdate{Text: text("ai 1")}); code != 200 {
		t.Fatalf("write after reading: %d %s", code, b)
	}
	// Its own write is known: it can write again, and append and write.
	if code, _ := call(t, hs, "c-a", "PATCH", path, protocol.NoteUpdate{Text: text("ai 2")}); code != 200 {
		t.Fatalf("second write: %d", code)
	}
	call(t, hs, "c-a", "PATCH", path, protocol.NoteUpdate{Append: text("x")})
	if code, _ := call(t, hs, "c-a", "PATCH", path, protocol.NoteUpdate{Title: text("t")}); code != 200 {
		t.Fatalf("title after own append: %d", code)
	}
	// The user edits it: the client must read again. Another client never read it.
	_, _ = s.notes.update(u.ID, noteChange{NoteUpdate: protocol.NoteUpdate{Text: text("user edit")}}, nil, "")
	if code, _ := call(t, hs, "c-a", "PATCH", path, protocol.NoteUpdate{Text: text("ai 3")}); code != 409 {
		t.Fatalf("write over a user edit: %d", code)
	}
	if code, _ := call(t, hs, "c-b", "PATCH", path, protocol.NoteUpdate{Text: text("b")}); code != 409 {
		t.Fatalf("other client: %d", code)
	}
	// Moving or recolouring the window isn't a change of content.
	call(t, hs, "c-a", "GET", path, nil)
	_, _ = s.notes.update(u.ID, noteChange{Color: ptr("blue"), Open: ptr(false)}, nil, "")
	if code, _ := call(t, hs, "c-a", "PATCH", path, protocol.NoteUpdate{Text: text("ai 4")}); code != 200 {
		t.Fatalf("write after a colour change: %d", code)
	}

	// Its own note: created = known; deleting after a user edit needs a read.
	code, b := call(t, hs, "c-a", "POST", "/notes", protocol.NoteCreate{Text: "mine"})
	var mine protocol.Note
	_ = json.Unmarshal(b, &mine)
	if code != 200 {
		t.Fatalf("create: %d %s", code, b)
	}
	if code, _ := call(t, hs, "c-a", "PATCH", "/notes/"+mine.ID, protocol.NoteUpdate{Text: text("mine 2")}); code != 200 {
		t.Fatalf("write own new note: %d", code)
	}
	_, _ = s.notes.update(mine.ID, noteChange{NoteUpdate: protocol.NoteUpdate{Append: text("user added")}}, nil, "")
	if code, _ := call(t, hs, "c-a", "DELETE", "/notes/"+mine.ID, nil); code != 409 {
		t.Fatalf("delete over a user edit: %d", code)
	}
	call(t, hs, "c-a", "GET", "/notes/"+mine.ID, nil)
	if code, _ := call(t, hs, "c-a", "DELETE", "/notes/"+mine.ID, nil); code != 204 {
		t.Fatalf("delete after reading: %d", code)
	}

	// Its group: reading the group reads its notes; a user edit in one of
	// them blocks deleting the group until it's read again.
	code, b = call(t, hs, "c-a", "POST", "/notes", protocol.NoteCreate{Kind: protocol.NoteGroup})
	var g protocol.Note
	_ = json.Unmarshal(b, &g)
	kid, _ := s.notes.create("windows", protocol.NoteCreate{Parent: g.ID, Text: "user's"}, nil, set, nil, "")
	child := kid.ID
	call(t, hs, "c-a", "GET", "/notes/"+g.ID, nil)
	if code, _ := call(t, hs, "c-a", "PATCH", "/notes/"+child, protocol.NoteUpdate{Text: text("in group")}); code != 200 {
		t.Fatalf("write a note read with its group: %d", code)
	}
	_, _ = s.notes.update(child, noteChange{NoteUpdate: protocol.NoteUpdate{Text: text("user")}}, nil, "")
	if code, _ := call(t, hs, "c-a", "DELETE", "/notes/"+g.ID, nil); code != 409 {
		t.Fatalf("delete a group with an unread edit: %d", code)
	}
	call(t, hs, "c-a", "GET", "/notes/"+g.ID, nil)
	if code, _ := call(t, hs, "c-a", "DELETE", "/notes/"+g.ID, nil); code != 204 {
		t.Fatalf("delete group after reading: %d", code)
	}
}

func TestNoteMerge(t *testing.T) {
	s, _ := newNoteServer(t)
	store := s.notes
	set := s.NoteSettings()

	a, err := store.create("windows", protocol.NoteCreate{Title: "A", Text: "one"}, nil, set, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	b, err := store.create("windows", protocol.NoteCreate{Title: "B", Text: "two"}, nil, set, nil, "")
	if err != nil {
		t.Fatal(err)
	}

	// Merge two standalone notes into a new group [B, A].
	g1, err := store.merge(a.ID, b.ID, set, "e1")
	if err != nil {
		t.Fatalf("merge note->note: %v", err)
	}
	if g1.Kind != protocol.NoteGroup {
		t.Fatalf("expected group, got %q", g1.Kind)
	}
	if len(g1.Children) != 2 || g1.Children[0] != b.ID || g1.Children[1] != a.ID {
		t.Fatalf("unexpected children: %v", g1.Children)
	}

	// Create a second group with one child C, then merge g2 into g1.
	g2, err := store.create("windows", protocol.NoteCreate{Kind: protocol.NoteGroup, Title: "G2"}, nil, set, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	c, err := store.create("windows", protocol.NoteCreate{Parent: g2.ID, Title: "C", Text: "three"}, nil, set, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	merged, err := store.merge(g2.ID, g1.ID, set, "e1")
	if err != nil {
		t.Fatalf("merge group->group: %v", err)
	}
	if merged.ID != g1.ID {
		t.Fatalf("expected target group %s, got %s", g1.ID, merged.ID)
	}
	if len(merged.Children) != 3 || merged.Children[2] != c.ID {
		t.Fatalf("unexpected merged children: %v", merged.Children)
	}
	if _, ok := store.get(g2.ID); ok {
		t.Fatalf("source group %s should have been removed", g2.ID)
	}

	// Cross-scope merge must be rejected.
	instNote, err := store.create("windows", protocol.NoteCreate{
		Title:       "Inst",
		Scope:       protocol.NoteScopeInstance,
		OwnerDevice: "dev-1",
	}, nil, set, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.merge(instNote.ID, g1.ID, set, "e1"); err == nil {
		t.Fatal("expected error for cross-scope merge")
	}
}
