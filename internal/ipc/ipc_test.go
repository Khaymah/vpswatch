package ipc

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func startServer(t *testing.T, h map[string]Handler) *Client {
	t.Helper()
	path := filepath.Join(t.TempDir(), "agent.sock")
	ln, err := ListenUnix(path, 0o660, "")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		_ = NewServer(h).Serve(ctx, ln)
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	return NewClient(path)
}

func TestClient_Call_RoundTrip(t *testing.T) {
	c := startServer(t, map[string]Handler{
		"echo.get": func(_ context.Context, p json.RawMessage) (any, error) {
			var in struct{ N int }
			_ = json.Unmarshal(p, &in)
			return map[string]int{"n": in.N * 2}, nil
		},
	})
	var out struct{ N int }
	if err := c.Call(context.Background(), "echo.get", map[string]int{"N": 21}, &out); err != nil {
		t.Fatal(err)
	}
	if out.N != 42 {
		t.Errorf("got %d", out.N)
	}
}

func TestClient_Call_UnknownMethod(t *testing.T) {
	c := startServer(t, map[string]Handler{})
	err := c.Call(context.Background(), "nope.get", nil, nil)
	if !errors.Is(err, ErrUnknownMethod) {
		t.Errorf("got %v", err)
	}
}

func TestClient_Call_NotFoundMapsToSentinel(t *testing.T) {
	c := startServer(t, map[string]Handler{
		"x.get": func(context.Context, json.RawMessage) (any, error) { return nil, ErrNotFound },
	})
	if err := c.Call(context.Background(), "x.get", nil, nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("got %v", err)
	}
}

func TestClient_Call_NoServer(t *testing.T) {
	c := NewClient(filepath.Join(t.TempDir(), "missing.sock"))
	if err := c.Call(context.Background(), "x.get", nil, nil); err == nil {
		t.Error("expected dial error")
	}
}

func TestClient_Call_ConflictMapsToSentinel(t *testing.T) {
	c := startServer(t, map[string]Handler{
		"x.set": func(context.Context, json.RawMessage) (any, error) { return nil, Conflict(errors.New("stale")) },
	})
	if err := c.Call(context.Background(), "x.set", nil, nil); !errors.Is(err, ErrConflict) || errors.Is(err, ErrInvalid) {
		t.Errorf("got %v", err)
	}
}

func TestClient_Call_WithTimeoutOutlivesTheDefault(t *testing.T) {
	c := startServer(t, map[string]Handler{
		"slow.get": func(context.Context, json.RawMessage) (any, error) {
			time.Sleep(150 * time.Millisecond)
			return map[string]bool{"ok": true}, nil
		},
	})
	c.timeout = 30 * time.Millisecond
	if err := c.Call(context.Background(), "slow.get", nil, nil); err == nil {
		t.Fatal("the default timeout did not apply")
	}
	var out struct{ OK bool }
	if err := c.Call(WithTimeout(context.Background(), 5*time.Second), "slow.get", nil, &out); err != nil || !out.OK {
		t.Errorf("a longer per-call timeout failed: %v %+v", err, out)
	}
}
