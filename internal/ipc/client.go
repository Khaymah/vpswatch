package ipc

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"sync/atomic"
	"time"
)

type Client struct {
	path    string
	timeout time.Duration
	seq     atomic.Uint64
}

func NewClient(socketPath string) *Client {
	return &Client{path: socketPath, timeout: 5 * time.Second}
}

type timeoutKey struct{}

func WithTimeout(ctx context.Context, d time.Duration) context.Context {
	return context.WithValue(ctx, timeoutKey{}, d)
}

type eventsKey struct{}

func WithEvents(ctx context.Context, on func(json.RawMessage)) context.Context {
	return context.WithValue(ctx, eventsKey{}, on)
}

func Events(ctx context.Context) func(json.RawMessage) {
	on, _ := ctx.Value(eventsKey{}).(func(json.RawMessage))
	if on == nil {
		return func(json.RawMessage) {}
	}
	return on
}

func Timeout(ctx context.Context) (time.Duration, bool) {
	d, ok := ctx.Value(timeoutKey{}).(time.Duration)
	return d, ok && d > 0
}

func (c *Client) Call(ctx context.Context, method string, params, out any) error {
	var d net.Dialer
	timeout := c.timeout
	if d, ok := Timeout(ctx); ok {
		timeout = d
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	conn, err := d.DialContext(ctx, "unix", c.path)
	if err != nil {
		return fmt.Errorf("ipc: dial %s: %w", c.path, err)
	}
	defer func() { _ = conn.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	req := Request{ID: c.seq.Add(1), Method: method}
	if params != nil {
		if req.Params, err = json.Marshal(params); err != nil {
			return fmt.Errorf("ipc: encode params: %w", err)
		}
	}
	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return fmt.Errorf("ipc: send %s: %w", method, err)
	}
	on := Events(ctx)
	r := bufio.NewReaderSize(conn, 64*1024)
	var resp Response
	for {
		line, err := r.ReadBytes('\n')
		if err != nil {
			return fmt.Errorf("ipc: read %s: %w", method, err)
		}
		resp = Response{}
		if err := json.Unmarshal(line, &resp); err != nil {
			return fmt.Errorf("ipc: decode %s: %w", method, err)
		}
		if resp.Event == nil {
			break
		}
		on(resp.Event)
	}
	if resp.Error != "" {
		return &RemoteError{Code: resp.Code, Message: resp.Error}
	}
	if out == nil || len(resp.Result) == 0 {
		return nil
	}
	if err := json.Unmarshal(resp.Result, out); err != nil {
		return fmt.Errorf("ipc: decode %s result: %w", method, err)
	}
	return nil
}
