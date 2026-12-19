package ipc

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"sync"
)

type Handler func(ctx context.Context, params json.RawMessage) (any, error)

type Server struct {
	handlers map[string]Handler
	wg       sync.WaitGroup
}

func NewServer(handlers map[string]Handler) *Server { return &Server{handlers: handlers} }

func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	stop := context.AfterFunc(ctx, func() { _ = ln.Close() })
	defer stop()
	for {
		conn, err := ln.Accept()
		if err != nil {
			s.wg.Wait()
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("ipc: accept: %w", err)
		}
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			s.serveConn(ctx, conn)
		}()
	}
}

func (s *Server) serveConn(ctx context.Context, conn net.Conn) {
	defer func() { _ = conn.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 0, 4096), maxRequestBytes)
	enc := json.NewEncoder(conn)
	for sc.Scan() {
		var req Request
		resp := Response{}
		if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
			resp.Error, resp.Code = "ipc: bad request", "bad_request"
		} else {
			resp = s.dispatch(context.WithValue(ctx, emitKey{}, emitter(func(v any) error {
				b, err := json.Marshal(v)
				if err != nil {
					return err
				}
				return enc.Encode(Response{ID: req.ID, Event: b})
			})), req)
		}
		if err := enc.Encode(resp); err != nil {
			return
		}
	}
}

func (s *Server) dispatch(ctx context.Context, req Request) Response {
	resp := Response{ID: req.ID}
	h, ok := s.handlers[req.Method]
	if !ok {
		resp.Error, resp.Code = fmt.Sprintf("ipc: unknown method %q", req.Method), "unknown_method"
		return resp
	}
	out, err := h(ctx, req.Params)
	if err != nil {
		resp.Error, resp.Code = err.Error(), "internal"
		switch {
		case errors.Is(err, ErrNotFound):
			resp.Code = "not_found"
		case errors.Is(err, ErrInvalid):
			resp.Code = "invalid"
		case errors.Is(err, ErrConflict):
			resp.Code = "conflict"
		}
		return resp
	}
	b, err := json.Marshal(out)
	if err != nil {
		slog.Error("ipc encode failed", "method", req.Method, "err", err)
		resp.Error, resp.Code = "ipc: encode result", "internal"
		return resp
	}
	resp.Result = b
	return resp
}

type emitKey struct{}

type emitter func(v any) error

func Emit(ctx context.Context, v any) error {
	if e, ok := ctx.Value(emitKey{}).(emitter); ok {
		return e(v)
	}
	return nil
}
