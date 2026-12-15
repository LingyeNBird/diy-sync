package client

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"

	"fdsync/internal/protocol"
)

// NotifySource sends a desktop/host notification to the Windows server.
type NotifySource interface {
	Notify(ctx context.Context, req protocol.NotifyRequest) error
}

// Notify implements NotifySource directly against the server.
func (c *Client) Notify(ctx context.Context, req protocol.NotifyRequest) error {
	body, _ := json.Marshal(req)
	err := c.do(ctx, "POST", "/notify", nil, bytes.NewReader(body), nil)
	if isUnauthorized(err) && c.Tokens != nil {
		err = c.do(ctx, "POST", "/notify", nil, bytes.NewReader(body), nil)
	}
	return err
}

// Notify implements NotifySource through the running local daemon.
func (l *LocalIPCClient) Notify(ctx context.Context, req protocol.NotifyRequest) error {
	body, _ := json.Marshal(req)
	hreq, err := http.NewRequestWithContext(ctx, "POST", "http://fdsync.local/notify", bytes.NewReader(body))
	if err != nil {
		return err
	}
	hreq.Header.Set("Content-Type", "application/json")
	resp, err := l.hc.Do(hreq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return decodeLocalErr(resp)
	}
	return nil
}

func serveNotifyIPC(mux *http.ServeMux, c *Client) {
	mux.HandleFunc("POST /notify", func(w http.ResponseWriter, r *http.Request) {
		var req protocol.NotifyRequest
		if err := json.NewDecoder(io.LimitReader(r.Body, 32<<10)).Decode(&req); err != nil {
			writeLocalErr(w, err)
			return
		}
		if err := c.Notify(r.Context(), req); err != nil {
			writeLocalErr(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
