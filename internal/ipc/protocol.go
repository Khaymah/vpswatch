package ipc

import (
	"encoding/json"
	"errors"
)

const (
	MethodSnapshotGet    = "snapshot.get"
	MethodHistoryGet     = "history.get"
	MethodIncidentsList  = "incidents.list"
	MethodIncidentGet    = "incident.get"
	MethodMemoryGet      = "memory.get"
	MethodAgentStatus    = "agent.status"
	MethodHistoryRange   = "history.range"
	MethodGroupHistory   = "group.history"
	MethodServicesList   = "services.list"
	MethodFindingsList   = "findings.list"
	MethodInventoryGet   = "inventory.get"
	MethodFilesAudit     = "files.audit"
	MethodEventsList     = "events.list"
	MethodConfigGet      = "config.get"
	MethodAppsList       = "apps.list"
	MethodAppGet         = "app.get"
	MethodOverviewGet    = "overview.get"
	MethodSettingsGet    = "settings.get"
	MethodSettingsSet    = "settings.set"
	MethodSettingsReset  = "settings.reset"
	MethodChannelTest    = "channel.test"
	MethodInsightIgnore  = "insight.ignore"
	MethodAppAnalysis    = "app.analysis"
	MethodPostureGet     = "posture.get"
	MethodReportGet      = "report.get"
	MethodReportCSV      = "report.csv"
	MethodInsightExplain = "insight.explain"
	MethodServiceErrors  = "service.errors"
	MethodChatList       = "chat.list"
	MethodChatGet        = "chat.get"
	MethodChatSend       = "chat.send"
	MethodChatDelete     = "chat.delete"
	MethodActionsList    = "actions.list"
	MethodActionPrepare  = "action.prepare"
	MethodActionRun      = "action.run"
)

const maxRequestBytes = 1 << 20

var (
	ErrUnknownMethod = errors.New("ipc: unknown method")
	ErrNotFound      = errors.New("ipc: not found")
	ErrInvalid       = errors.New("ipc: invalid request")
	ErrConflict      = errors.New("ipc: conflict")
)

type invalidError struct{ err error }

func (e invalidError) Error() string { return e.err.Error() }

func (e invalidError) Is(target error) bool { return target == ErrInvalid }

func Invalid(err error) error { return invalidError{err} }

type conflictError struct{ err error }

func (e conflictError) Error() string { return e.err.Error() }

func (e conflictError) Is(target error) bool { return target == ErrConflict }

func Conflict(err error) error { return conflictError{err} }

type Request struct {
	ID     uint64          `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
}

type Response struct {
	ID     uint64          `json:"id"`
	Event  json.RawMessage `json:"event,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
	Code   string          `json:"code,omitempty"`
}

type RemoteError struct {
	Code    string
	Message string
}

func (e *RemoteError) Error() string { return e.Message }

func (e *RemoteError) Is(target error) bool {
	return (target == ErrNotFound && e.Code == "not_found") || (target == ErrUnknownMethod && e.Code == "unknown_method") || (target == ErrInvalid && e.Code == "invalid") || (target == ErrConflict && e.Code == "conflict")
}
