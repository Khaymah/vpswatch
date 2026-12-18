package act

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"time"
)

const (
	Version     = 1
	DefaultSock = "/run/vpswatch-act/act.sock"
	MaxPerHour  = 10
	MinGap      = 2 * time.Minute
	RunTimeout  = 60 * time.Second
	MaxOutput   = 2 << 10
	LogEntries  = 50

	OpRun = "run"
	OpLog = "log"

	SourceDashboard = "dashboard"
	SourceChat      = "chat"
)

type Request struct {
	V      int    `json:"v"`
	Op     string `json:"op"`
	RunID  string `json:"run_id,omitempty"`
	ID     string `json:"id,omitempty"`
	Hash   string `json:"hash,omitempty"`
	Source string `json:"source,omitempty"`
}

type Record struct {
	RunID      string    `json:"run_id"`
	ID         string    `json:"id"`
	Verb       Verb      `json:"verb"`
	Target     string    `json:"target,omitempty"`
	Source     string    `json:"source"`
	Start      time.Time `json:"start"`
	DurationMs int64     `json:"duration_ms"`
	OK         bool      `json:"ok"`
	ExitCode   int       `json:"exit_code"`
	Error      string    `json:"error,omitempty"`
	Output     string    `json:"output,omitempty"`
}

type Response struct {
	V       int      `json:"v"`
	Error   string   `json:"error,omitempty"`
	Record  *Record  `json:"record,omitempty"`
	Records []Record `json:"records,omitempty"`
}

func Call(sock string, req Request, timeout time.Duration) (Response, error) {
	req.V = Version
	conn, err := net.DialTimeout("unix", sock, 5*time.Second)
	if err != nil {
		return Response{}, fmt.Errorf("act: the executor is not reachable: %w", err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return Response{}, fmt.Errorf("act: send: %w", err)
	}
	var resp Response
	if err := json.NewDecoder(conn).Decode(&resp); err != nil {
		return Response{}, fmt.Errorf("act: read reply: %w", err)
	}
	if resp.V != Version {
		return Response{}, fmt.Errorf("act: executor speaks version %d, agent speaks %d; update vpswatch", resp.V, Version)
	}
	if resp.Error != "" {
		return resp, errors.New(resp.Error)
	}
	return resp, nil
}
