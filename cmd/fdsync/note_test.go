package main

import (
	"testing"

	"fdsync/internal/protocol"
)

func TestNoteHasImages(t *testing.T) {
	text := protocol.Note{Kind: protocol.NoteText}
	img := protocol.Note{Kind: protocol.NoteImages, Images: []protocol.NoteImage{{ID: "i1"}}}
	if noteHasImages(text) {
		t.Fatal("a text note has no images")
	}
	if !noteHasImages(img) {
		t.Fatal("image note")
	}
	if !noteHasImages(protocol.Note{Kind: protocol.NoteGroup, Items: []protocol.Note{text, img}}) {
		t.Fatal("a group with an image note")
	}
}
