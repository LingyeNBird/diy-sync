package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"fdsync/internal/client"
	"fdsync/internal/protocol"
)

const noteHelpText = `fdsync note — sticky notes on the Windows desktop

USAGE
  fdsync note list   [--json] [--open]            list notes and groups (titles and a preview, no content;
                                                  --open: only the notes shown on the desktop)
  fdsync note get    [--json] [--out DIR] ID...   read notes; a group comes with all its notes;
                                                  images are saved to DIR (default /tmp/fdsync-note,
                                                  emptied of earlier images first unless --keep)
  fdsync note get    [--json] --open              read every note shown on the desktop
  fdsync note new    [flags] [TEXT... | -]        create a text note on the desktop (TEXT, or stdin)
  fdsync note new    --image FILE [--image FILE]  create an image note (one or more images, no text)
  fdsync note write  [flags] ID [TEXT... | -]     replace a note's text (--append: add at the end);
                                                  read it first (get): see READ BEFORE WRITING
  fdsync note image  ID FILE...                   add images to an image note
  fdsync note delete ID                           delete a note this client created (read it first)
  fdsync note help                                show this guide

FLAGS
  --title T          title (new, write)
  --md, --html, --text
                     how the note shows its text: Markdown, HTML or plain text (new, write)
  --group ID         create the note inside this group (new)
  --group-new        create a new group instead of a note (new; with --title)
  --append           add the text at the end instead of replacing it (write)
  --rev N            fail if the note changed since revision N (write)
  --keep             keep earlier images in the default image folder (get)
  --open             only the notes shown on the desktop, not the ones closed there (list, get)
  --json             print JSON
  --data-dir DIR     fdsync state directory (reuses daemon.sock if the daemon is running)
  --credentials FILE credentials file saved by fdsync connect

WHAT A CLIENT MAY DO
  • Read every note the user didn't make private (eye button on the note),
    shown on the desktop ("open") or closed there (closing only hides it).
  • Create notes (they pop up on the Windows desktop, pinned on top by default).
  • Change and delete the notes it created; change (not delete) notes the user
    assigned to clients (the "assign" button on the note), and the notes in an
    assigned group, where it may also add notes.
  The user can turn reading or writing off in the panel (Sticky notes).

READ BEFORE WRITING
  Replacing a note's text or title, and deleting a note, needs the note's
  latest content: the server refuses (409, "the note changed since this
  client last read it") unless this client read it with get, created it or
  wrote it since its last change, so a write can't overwrite what the user
  typed without having seen it. Then: get it again, work the user's changes
  in, write again. --append and image only add, so they need no read.
  After the server restarts, read again before writing.

GUIDE FOR AI ASSISTANTS
  1. Read notes only when the user asks for it, like the clipboard: "look at my
     note", "read the sticky note about X", "what's in my notes".
       fdsync note get --open --json    "my notes" / "the notes on my desktop":
                                        the notes shown there, all at once
       fdsync note list --json          find a note (titles, previews, groups,
                                        open: shown on the desktop or closed)
       fdsync note get --json ID...     read them; for images, read every files[].path
     Read closed notes only when the user means them (by name, or "all my
     notes, also the closed ones").
  2. To show the user something on their desktop (a summary, a checklist, a
     command to copy), create a note; use Markdown for structure:
       printf '%s' "$text" | fdsync note new --md --title "Build steps" -
     Remember the returned id: you may update or append to it later:
       fdsync note write --append ID "- [x] tests pass"
  3. "Write it into my note" / "update the note I assigned": the user must have
     assigned it (writable: true in list/get). If writing fails with 403, ask
     the user to click the assign button on that note.
     Read the note (get) right before replacing its text, and write the
     whole text you read with your change in it. If the write fails with
     409, the user changed it meanwhile: get it again, keep their changes,
     write again. Never write back an older copy you read earlier.
  4. Don't delete notes unless the user asks; you can only delete your own.
  5. Images you were given (files[].path) live in a temporary folder; don't
     copy them into the project. The next get with images empties that
     folder, so read all the notes you need in one get (several IDs).
`

// noteCommands are fdsync note's subcommands and their other names.
var noteCommands = map[string]string{
	"list": "list", "ls": "list", "get": "get", "read": "get", "show": "get",
	"new": "new", "add": "new", "create": "new", "write": "write", "edit": "write", "set": "write",
	"image": "image", "images": "image", "add-image": "image", "delete": "delete", "rm": "delete", "del": "delete",
	"help": "help", "-h": "help", "--help": "help",
}

func note(args []string) {
	// The subcommand is the first argument that isn't a flag, so flags may
	// come first: fdsync note --server URL --token T new …
	sub := "list"
	for i, a := range args {
		if a == "-h" || a == "--help" || !strings.HasPrefix(a, "-") {
			if i > 0 && args[i-1] != "" && strings.HasPrefix(args[i-1], "-") && !strings.Contains(args[i-1], "=") && noteFlagTakesValue(args[i-1]) {
				continue // the value of the flag before it
			}
			sub = a
			args = append(append([]string(nil), args[:i]...), args[i+1:]...)
			break
		}
	}
	if c, ok := noteCommands[sub]; ok {
		sub = c
	} else {
		fmt.Fprintf(os.Stderr, "fdsync note: unknown command %q (see fdsync note help)\n", sub)
		os.Exit(2)
	}
	switch sub {
	case "help", "-h", "--help":
		_, _ = io.WriteString(os.Stdout, noteHelpText)
		return
	}

	fs := flag.NewFlagSet("note "+sub, flag.ExitOnError)
	dataDir := fs.String("data-dir", defaultDataDir(), "state directory")
	credPath := fs.String("credentials", defaultCredentials(), "credentials saved by connect")
	serverURL := fs.String("server", "", "server address when using the shared token")
	token := fs.String("token", os.Getenv("FDSYNC_TOKEN"), "shared token (not needed after connect)")
	pin := fs.String("fingerprint", "", "server certificate fingerprint (with --token and https)")
	asJSON := fs.Bool("json", false, "output JSON")
	defaultOut := filepath.Join(os.TempDir(), "fdsync-note")
	out := fs.String("out", defaultOut, "folder for downloaded images (get)")
	keep := fs.Bool("keep", false, "keep earlier images in the default image folder (get)")
	onlyOpen := fs.Bool("open", false, "only the notes shown on the desktop (list, get)")
	title := fs.String("title", "", "title")
	md := fs.Bool("md", false, "show the text as Markdown")
	html := fs.Bool("html", false, "show the text as HTML")
	plain := fs.Bool("text", false, "show the text as plain text")
	group := fs.String("group", "", "create the note in this group")
	groupNew := fs.Bool("group-new", false, "create a group")
	globalScope := fs.Bool("global", false, "create a global note shared with all WSL instances (default: current instance only)")
	scope := fs.String("scope", "", "filter by scope: instance or global (list, get --open)")
	appendText := fs.Bool("append", false, "add the text at the end")
	rev := fs.Uint64("rev", 0, "fail if the note changed since this revision")
	var images stringList
	fs.Var(&images, "image", "image file (repeat for more)")
	fs.Usage = func() { _, _ = io.WriteString(os.Stderr, noteHelpText) }
	pos := parseInterspersed(fs, args)

	view := ""
	switch {
	case *md:
		view = protocol.NoteViewMarkdown
	case *html:
		view = protocol.NoteViewHTML
	case *plain:
		view = protocol.NoteViewPlain
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cs, release, err := openClipboardSource(ctx, *dataDir, *credPath, *serverURL, *token, *pin)
	if err != nil {
		fatal(err)
	}
	defer release()
	src, ok := cs.(client.NoteSource)
	if !ok {
		fatal(errors.New("this connection can't reach sticky notes"))
	}

	switch sub {
	case "list":
		l, err := client.ListNotesFiltered(ctx, src, *scope)
		if err != nil {
			fatal(err)
		}
		if *onlyOpen {
			l.Notes = openNotes(l.Notes)
		}
		if *asJSON {
			printJSON(l)
			return
		}
		if *onlyOpen && len(l.Notes) == 0 {
			fmt.Println("No sticky notes are shown on the desktop.")
			return
		}
		printNoteList(l)
	case "get":
		if *onlyOpen {
			if len(pos) > 0 {
				fatal(errors.New("give note IDs or --open, not both"))
			}
			l, err := client.ListNotesFiltered(ctx, src, *scope)
			if err != nil {
				fatal(err)
			}
			for _, n := range openNotes(l.Notes) {
				if n.Parent == "" { // a group brings its notes
					pos = append(pos, n.ID)
				}
			}
			if len(pos) == 0 {
				if *asJSON {
					fmt.Println("[]")
				} else {
					fmt.Println("No sticky notes are shown on the desktop.")
				}
				return
			}
		}
		if len(pos) == 0 {
			fatal(errors.New("which note? fdsync note get ID (ids: fdsync note list), or --open for the notes on the desktop"))
		}
		var got []protocol.Note
		for _, id := range pos {
			n, err := client.GetNote(ctx, src, id)
			if err != nil {
				fatal(fmt.Errorf("%s: %w", id, err))
			}
			got = append(got, *n)
		}
		// Like fdsync clip: the default folder holds only the images of
		// the latest get, so it doesn't fill up over time.
		if !*keep && filepath.Clean(*out) == filepath.Clean(defaultOut) && slices.ContainsFunc(got, noteHasImages) {
			cleanClipDir(*out)
		}
		var notes []noteOut
		for _, n := range got {
			notes = append(notes, downloadNote(ctx, src, n, *out))
		}
		if *asJSON {
			if len(notes) == 1 {
				printJSON(notes[0])
			} else {
				printJSON(notes)
			}
			return
		}
		for i, n := range notes {
			if i > 0 {
				fmt.Println()
			}
			printNote(n, "")
		}
	case "new":
		c := protocol.NoteCreate{Title: *title, View: view, Parent: *group}
		if *group == "" {
			if *globalScope {
				c.Scope = protocol.NoteScopeGlobal
			} else {
				c.Scope = protocol.NoteScopeInstance
			}
		}
		var files []client.NoteFile
		switch {
		case *groupNew:
			c.Kind = protocol.NoteGroup
		case len(images) > 0:
			c.Kind = protocol.NoteImages
			files = readImages(images)
		default:
			c.Text = readText(pos, true)
		}
		n, err := client.CreateNote(ctx, src, c, files)
		if err != nil {
			fatal(err)
		}
		if *asJSON {
			printJSON(n)
			return
		}
		fmt.Printf("Created note %s on the Windows desktop.\n", n.ID)
	case "write":
		if len(pos) == 0 {
			fatal(errors.New("which note? fdsync note write ID [TEXT... | -]"))
		}
		u := protocol.NoteUpdate{Rev: *rev}
		if *title != "" {
			u.Title = title
		}
		if view != "" {
			u.View = &view
		}
		if textArgs := pos[1:]; len(textArgs) > 0 || (u.Title == nil && u.View == nil) {
			text := readText(textArgs, true)
			if text == "" && len(textArgs) == 0 { // e.g. stdin at /dev/null: don't wipe the note
				fatal(errors.New("no text: pass it as arguments or pipe it in (… | fdsync note write ID -)"))
			}
			if *appendText {
				u.Append = &text
			} else {
				u.Text = &text
			}
		}
		n, err := client.UpdateNote(ctx, src, pos[0], u)
		if err != nil {
			fatal(err)
		}
		if *asJSON {
			printJSON(n)
			return
		}
		fmt.Printf("Updated note %s (revision %d).\n", n.ID, n.Rev)
	case "image":
		if len(pos) < 2 {
			fatal(errors.New("fdsync note image ID FILE..."))
		}
		var n *protocol.Note
		for _, f := range readImages(pos[1:]) {
			if n, err = client.AddNoteImage(ctx, src, pos[0], f.Data); err != nil {
				fatal(fmt.Errorf("%s: %w", f.Name, err))
			}
		}
		if *asJSON {
			printJSON(n)
			return
		}
		fmt.Printf("Note %s has %d image(s).\n", n.ID, len(n.Images))
	case "delete":
		if len(pos) != 1 {
			fatal(errors.New("fdsync note delete ID"))
		}
		if err := client.DeleteNote(ctx, src, pos[0]); err != nil {
			fatal(err)
		}
		fmt.Printf("Deleted note %s.\n", pos[0])
	}
}

// noteFlagTakesValue: flags followed by a value (not booleans).
func noteFlagTakesValue(f string) bool {
	switch strings.TrimLeft(f, "-") {
	case "data-dir", "credentials", "server", "token", "fingerprint", "out", "title", "group", "rev", "image", "scope":
		return true
	}
	return false
}

type stringList []string

func (s *stringList) String() string     { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error { *s = append(*s, v); return nil }

// parseInterspersed parses flags given before, between or after the
// positional arguments, and returns those.
func parseInterspersed(fs *flag.FlagSet, args []string) []string {
	var pos []string
	for {
		_ = fs.Parse(args)
		args = fs.Args()
		if len(args) == 0 {
			return pos
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
}

func stdinIsTerminal() bool {
	fi, err := os.Stdin.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// readText is the arguments joined, or stdin for none or "-".
func readText(args []string, need bool) string {
	if len(args) > 0 && !(len(args) == 1 && args[0] == "-") {
		return strings.Join(args, " ")
	}
	if len(args) == 0 && stdinIsTerminal() {
		if need {
			fatal(errors.New("no text: pass it as arguments or pipe it in (… | fdsync note new -)"))
		}
		return ""
	}
	b, err := io.ReadAll(io.LimitReader(os.Stdin, (1<<20)+1))
	if err != nil {
		fatal(err)
	}
	return string(b)
}

func readImages(paths []string) []client.NoteFile {
	var out []client.NoteFile
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			fatal(err)
		}
		out = append(out, client.NoteFile{Name: p, Data: b})
	}
	return out
}

func printJSON(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

// noteOut is a note as fdsync note get prints it: images as local files.
type noteOut struct {
	protocol.Note
	Files []noteFileOut `json:"files,omitempty"`
	Items []noteOut     `json:"items,omitempty"`
}

type noteFileOut struct {
	ID     string `json:"id"`
	Path   string `json:"path"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// openNotes keeps the notes shown on the desktop (a note in a group: its
// group's window).
func openNotes(all []protocol.Note) []protocol.Note {
	var out []protocol.Note
	for _, n := range all {
		if n.Open == nil {
			fatal(errors.New("the server doesn't say which notes are open (it needs fdsync-server 2.0.4 or later)"))
		}
		if *n.Open {
			out = append(out, n)
		}
	}
	return out
}

// noteHasImages: the note, or a note in the group, has images.
func noteHasImages(n protocol.Note) bool {
	return len(n.Images) > 0 || slices.ContainsFunc(n.Items, noteHasImages)
}

func downloadNote(ctx context.Context, src client.NoteSource, n protocol.Note, dir string) noteOut {
	o := noteOut{Note: n}
	o.Note.Items = nil
	for _, it := range n.Items {
		o.Items = append(o.Items, downloadNote(ctx, src, it, dir))
	}
	if len(n.Images) == 0 {
		return o
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		fatal(err)
	}
	for _, im := range n.Images {
		b, err := client.NoteImage(ctx, src, n.ID, im.ID)
		if err != nil {
			fatal(fmt.Errorf("%s/%s: %w", n.ID, im.ID, err))
		}
		p := filepath.Join(dir, n.ID+"-"+im.ID+".png")
		if err := os.WriteFile(p, b, 0o600); err != nil {
			fatal(err)
		}
		o.Files = append(o.Files, noteFileOut{ID: im.ID, Path: p, Width: im.Width, Height: im.Height})
	}
	return o
}

func noteLabel(n protocol.Note) string {
	if n.Title != "" {
		return n.Title
	}
	for _, l := range strings.Split(n.Preview+"\n"+n.Text, "\n") {
		if l = strings.TrimSpace(strings.TrimLeft(l, "# ")); l != "" {
			if len([]rune(l)) > 60 {
				l = string([]rune(l)[:60]) + "…"
			}
			return l
		}
	}
	switch n.Kind {
	case protocol.NoteImages:
		return fmt.Sprintf("(%d image(s))", len(n.Images))
	case protocol.NoteGroup:
		return "(group)"
	}
	return "(empty)"
}

func printNoteList(l *protocol.NoteList) {
	if len(l.Notes) == 0 {
		fmt.Println("No sticky notes.")
		return
	}
	byID := map[string]protocol.Note{}
	for _, n := range l.Notes {
		byID[n.ID] = n
	}
	line := func(n protocol.Note, indent string) {
		flags := n.Kind
		if n.Kind == protocol.NoteText {
			flags += "/" + n.View
		}
		if n.Writable {
			flags += ", writable"
		}
		if n.Open != nil && n.Parent == "" { // a note in a group: as its group
			if *n.Open {
				flags += ", open"
			} else {
				flags += ", closed"
			}
		}
		fmt.Printf("%s%-6s %-36s %s  %s\n", indent, n.ID, "["+flags+"]", n.Updated.Local().Format("2006-01-02 15:04"), noteLabel(n))
	}
	for _, n := range l.Notes {
		if n.Parent != "" {
			continue
		}
		line(n, "")
		for _, c := range n.Children {
			if k, ok := byID[c]; ok {
				line(k, "  └ ")
			}
		}
	}
}

func printNote(n noteOut, indent string) {
	head := n.ID + " · " + n.Kind
	if n.Kind == protocol.NoteText {
		head += " · " + n.View
	}
	if n.Writable {
		head += " · writable"
	}
	fmt.Printf("%s== %s (%s, revision %d)\n", indent, noteLabel(n.Note), head, n.Rev)
	switch n.Kind {
	case protocol.NoteText:
		for _, l := range strings.Split(n.Text, "\n") {
			fmt.Println(indent + l)
		}
	case protocol.NoteImages:
		for _, f := range n.Files {
			fmt.Printf("%s%s (%dx%d)\n", indent, f.Path, f.Width, f.Height)
		}
	case protocol.NoteGroup:
		for _, it := range n.Items {
			printNote(it, indent+"  ")
		}
	}
}
