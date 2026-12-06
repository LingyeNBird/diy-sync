package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"

	"fdsync/internal/gitstore"
	"fdsync/internal/protocol"
)

// gitInfo answers ReqGitInfo. Only a taken-over project's own folder can be
// asked for, so the panel can't run git anywhere else on this machine.
func (c *Client) gitInfo(p string) ([]byte, error) {
	dir, err := gitstore.Canonical(p)
	if err != nil {
		return nil, err
	}
	repo, ok, err := gitstore.Find(dir)
	if err != nil {
		return nil, err
	}
	if !ok || repo.WorkTree != dir {
		return nil, fmt.Errorf("%s is not a project taken over by fdsync", p)
	}
	info, err := gitstore.Info(repo)
	if err != nil {
		return nil, err
	}
	return json.Marshal(info)
}

// GitDropper asks the server to approve `fdsync repo drop` and waits for
// the answer: a Client directly, or a LocalIPCClient through the daemon.
type GitDropper interface {
	GitDropStart(ctx context.Context, req protocol.GitDropRequest) (protocol.GitDropTicket, error)
	GitDropWait(ctx context.Context, id string) (protocol.GitDropTicket, error)
}

func (c *Client) GitDropStart(ctx context.Context, req protocol.GitDropRequest) (protocol.GitDropTicket, error) {
	var t protocol.GitDropTicket
	body, _ := json.Marshal(req)
	err := c.do(ctx, "POST", "/git/drops", nil, bytes.NewReader(body), &t)
	return t, err
}

func (c *Client) GitDropWait(ctx context.Context, id string) (protocol.GitDropTicket, error) {
	var t protocol.GitDropTicket
	err := c.do(ctx, "GET", "/git/drops/"+url.PathEscape(id), url.Values{"wait": {"25"}}, nil, &t)
	return t, err
}

// serveGitIPC adds the daemon's local endpoints for `fdsync repo drop`,
// which then uses the daemon's credentials instead of its own.
func serveGitIPC(mux *http.ServeMux, c *Client) {
	mux.HandleFunc("POST /git/drops", func(w http.ResponseWriter, r *http.Request) {
		var req protocol.GitDropRequest
		if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&req); err != nil {
			writeLocalErr(w, err)
			return
		}
		t, err := c.GitDropStart(r.Context(), req)
		if err != nil {
			writeLocalErr(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(t)
	})
	mux.HandleFunc("GET /git/drops/{id}", func(w http.ResponseWriter, r *http.Request) {
		t, err := c.GitDropWait(r.Context(), r.PathValue("id"))
		if err != nil {
			writeLocalErr(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(t)
	})
}

// longIPC is an HTTP client on the daemon socket without a header timeout
// (a wait may take as long as the server holds it; ctx bounds it).
func (l *LocalIPCClient) longIPC() *http.Client {
	return &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "unix", l.sock)
		},
	}}
}

func (l *LocalIPCClient) ipcJSON(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, _ := json.Marshal(in)
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://fdsync.local"+path, body)
	if err != nil {
		return err
	}
	resp, err := l.longIPC().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return decodeLocalErr(resp)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (l *LocalIPCClient) GitDropStart(ctx context.Context, req protocol.GitDropRequest) (protocol.GitDropTicket, error) {
	var t protocol.GitDropTicket
	err := l.ipcJSON(ctx, "POST", "/git/drops", req, &t)
	return t, err
}

func (l *LocalIPCClient) GitDropWait(ctx context.Context, id string) (protocol.GitDropTicket, error) {
	var t protocol.GitDropTicket
	err := l.ipcJSON(ctx, "GET", "/git/drops/"+url.PathEscape(id), nil, &t)
	return t, err
}
