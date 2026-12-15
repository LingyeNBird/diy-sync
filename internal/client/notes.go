package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"path/filepath"
	"strings"

	"fdsync/internal/protocol"
)

// Sticky notes on the Windows desktop (fdsync note). Requests go to the
// server directly or through the running daemon, which passes /notes...
// on as they are.

const maxNoteResponse = 64 << 20

// NoteSource sends a note API request (path starts with /notes).
type NoteSource interface {
	NoteRequest(ctx context.Context, method, path string, q url.Values, body []byte, contentType string) ([]byte, error)
}

// NoteRequest implements NoteSource.
func (c *Client) NoteRequest(ctx context.Context, method, path string, q url.Values, body []byte, contentType string) ([]byte, error) {
	b, err := c.noteRequestOnce(ctx, method, path, q, body, contentType)
	if isUnauthorized(err) && c.Tokens != nil {
		b, err = c.noteRequestOnce(ctx, method, path, q, body, contentType)
	}
	return b, err
}

func (c *Client) noteRequestOnce(ctx context.Context, method, path string, q url.Values, body []byte, contentType string) ([]byte, error) {
	u := c.getBaseURL() + protocol.APIPrefix + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if err := c.authorize(ctx, req); err != nil {
		return nil, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		c.maybeRefreshBaseURL()
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized && c.Tokens != nil {
		c.Tokens.Invalidate()
	}
	if resp.StatusCode >= 300 {
		var e protocol.Error
		_ = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&e)
		return nil, &httpError{resp.StatusCode, e.Error}
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxNoteResponse))
}

// NoteRequest implements NoteSource through the daemon.
func (l *LocalIPCClient) NoteRequest(ctx context.Context, method, path string, q url.Values, body []byte, contentType string) ([]byte, error) {
	u := "http://fdsync.local" + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := l.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, decodeLocalErr(resp)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxNoteResponse))
}

// serveNotesIPC passes the daemon socket's /notes... on to the server.
func serveNotesIPC(mux *http.ServeMux, c *Client) {
	h := func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(io.LimitReader(r.Body, maxNoteResponse))
		if err != nil {
			writeLocalErr(w, err)
			return
		}
		if r.Method == http.MethodGet || r.Method == http.MethodDelete {
			body = nil
		}
		out, err := c.NoteRequest(r.Context(), r.Method, r.URL.Path, r.URL.Query(), body, r.Header.Get("Content-Type"))
		if err != nil {
			writeLocalErr(w, err)
			return
		}
		switch {
		case strings.Contains(r.URL.Path, "/images/"):
			w.Header().Set("Content-Type", "image/png")
		case len(out) > 0:
			w.Header().Set("Content-Type", "application/json")
		default:
			w.WriteHeader(http.StatusNoContent)
			return
		}
		_, _ = w.Write(out)
	}
	mux.HandleFunc("/notes", h)
	mux.HandleFunc("/notes/", h)
}

func decodeNote(b []byte, err error) (*protocol.Note, error) {
	if err != nil {
		return nil, err
	}
	var n protocol.Note
	if err := json.Unmarshal(b, &n); err != nil {
		return nil, err
	}
	return &n, nil
}

// ListNotes lists the notes the user didn't make private (no content).
func ListNotes(ctx context.Context, src NoteSource) (*protocol.NoteList, error) {
	return ListNotesFiltered(ctx, src, "")
}

// ListNotesFiltered lists notes visible to this client, optionally filtered by
// scope ("instance" or "global").
func ListNotesFiltered(ctx context.Context, src NoteSource, scope string) (*protocol.NoteList, error) {
	var q url.Values
	if scope != "" {
		q = url.Values{"scope": {scope}}
	}
	b, err := src.NoteRequest(ctx, "GET", "/notes", q, nil, "")
	if err != nil {
		return nil, err
	}
	var l protocol.NoteList
	if err := json.Unmarshal(b, &l); err != nil {
		return nil, err
	}
	return &l, nil
}

// GetNote reads a note (a group with its notes).
func GetNote(ctx context.Context, src NoteSource, id string) (*protocol.Note, error) {
	return decodeNote(src.NoteRequest(ctx, "GET", "/notes/"+url.PathEscape(id), nil, nil, ""))
}

// NoteImage downloads one image of a note (PNG).
func NoteImage(ctx context.Context, src NoteSource, id, img string) ([]byte, error) {
	return src.NoteRequest(ctx, "GET", "/notes/"+url.PathEscape(id)+"/images/"+url.PathEscape(img), nil, nil, "")
}

// NoteFile is an image to send.
type NoteFile struct {
	Name string
	Data []byte
}

// CreateNote makes a note: text or a group, or with images an image note.
func CreateNote(ctx context.Context, src NoteSource, c protocol.NoteCreate, images []NoteFile) (*protocol.Note, error) {
	meta, _ := json.Marshal(c)
	if len(images) == 0 {
		return decodeNote(src.NoteRequest(ctx, "POST", "/notes", nil, meta, "application/json"))
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if err := mw.WriteField("note", string(meta)); err != nil {
		return nil, err
	}
	for _, f := range images {
		hdr := textproto.MIMEHeader{}
		hdr.Set("Content-Disposition", fmt.Sprintf(`form-data; name="image"; filename=%q`, filepath.Base(f.Name)))
		hdr.Set("Content-Type", "application/octet-stream")
		part, err := mw.CreatePart(hdr)
		if err != nil {
			return nil, err
		}
		if _, err := part.Write(f.Data); err != nil {
			return nil, err
		}
	}
	if err := mw.Close(); err != nil {
		return nil, err
	}
	return decodeNote(src.NoteRequest(ctx, "POST", "/notes", nil, buf.Bytes(), mw.FormDataContentType()))
}

// UpdateNote changes a note this client created or the user assigned.
func UpdateNote(ctx context.Context, src NoteSource, id string, u protocol.NoteUpdate) (*protocol.Note, error) {
	body, _ := json.Marshal(u)
	return decodeNote(src.NoteRequest(ctx, "PATCH", "/notes/"+url.PathEscape(id), nil, body, "application/json"))
}

// AddNoteImage appends an image to an image note (or an empty text note).
func AddNoteImage(ctx context.Context, src NoteSource, id string, data []byte) (*protocol.Note, error) {
	return decodeNote(src.NoteRequest(ctx, "POST", "/notes/"+url.PathEscape(id)+"/images", nil, data, "application/octet-stream"))
}

// DeleteNote deletes a note this client created.
func DeleteNote(ctx context.Context, src NoteSource, id string) error {
	_, err := src.NoteRequest(ctx, "DELETE", "/notes/"+url.PathEscape(id), nil, nil, "")
	return err
}
