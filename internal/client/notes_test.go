package client

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"io"
	"log/slog"
	"testing"

	"fdsync/internal/protocol"
)

func TestNotesThroughClient(t *testing.T) {
	e := newEnv(t)
	c := &Client{BaseURL: e.hs.URL, Token: token, Device: "c-notes", HTTP: e.hs.Client(),
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	ctx := context.Background()

	var buf bytes.Buffer
	_ = png.Encode(&buf, image.NewGray(image.Rect(0, 0, 4, 4)))
	n, err := CreateNote(ctx, c, protocol.NoteCreate{Title: "shots"}, []NoteFile{{Name: "a.png", Data: buf.Bytes()}, {Name: "b.png", Data: buf.Bytes()}})
	if err != nil {
		t.Fatal(err)
	}
	if n.Kind != protocol.NoteImages || len(n.Images) != 2 || !n.Writable {
		t.Fatalf("created %+v", n)
	}
	img, err := NoteImage(ctx, c, n.ID, n.Images[1].ID)
	if err != nil || !bytes.Equal(img, buf.Bytes()) {
		t.Fatalf("image: %v", err)
	}
	txt, err := CreateNote(ctx, c, protocol.NoteCreate{Text: "one", View: protocol.NoteViewMarkdown}, nil)
	if err != nil {
		t.Fatal(err)
	}
	more := "two"
	if _, err := UpdateNote(ctx, c, txt.ID, protocol.NoteUpdate{Append: &more}); err != nil {
		t.Fatal(err)
	}
	got, err := GetNote(ctx, c, txt.ID)
	if err != nil || got.Text != "one\ntwo" || got.View != protocol.NoteViewMarkdown {
		t.Fatalf("get: %+v %v", got, err)
	}
	l, err := ListNotes(ctx, c)
	if err != nil || len(l.Notes) != 2 {
		t.Fatalf("list: %+v %v", l, err)
	}
	if err := DeleteNote(ctx, c, n.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := GetNote(ctx, c, n.ID); err == nil {
		t.Fatal("deleted note still there")
	}
}
