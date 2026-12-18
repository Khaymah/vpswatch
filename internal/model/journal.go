package model

import "time"

type CronRun struct {
	User      string    `json:"user"`
	Schedule  string    `json:"schedule"`
	Command   string    `json:"command"`
	LastRunAt time.Time `json:"last_run_at"`
	Runs24h   int       `json:"runs_24h"`
}

type KernelCrash struct {
	Kind    string    `json:"kind"`
	Process string    `json:"process"`
	Count   int       `json:"count"`
	LastAt  time.Time `json:"last_at"`
}

type SudoUse struct {
	User   string    `json:"user"`
	Target string    `json:"target"`
	Count  int       `json:"count"`
	Failed int       `json:"failed"`
	LastAt time.Time `json:"last_at"`
}

type AccountChange struct {
	Kind  string    `json:"kind"`
	User  string    `json:"user"`
	Group string    `json:"group,omitempty"`
	UID   int       `json:"uid,omitempty"`
	At    time.Time `json:"at"`
}

type JournalState struct {
	Known         bool            `json:"known"`
	CronPartial   bool            `json:"cron_partial"`
	CronRuns      []CronRun       `json:"cron_runs"`
	CronUnknown   int             `json:"cron_unknown"`
	KernelKnown   bool            `json:"kernel_known"`
	Crashes       []KernelCrash   `json:"crashes"`
	SecurityKnown bool            `json:"security_known"`
	Sudo          []SudoUse       `json:"sudo"`
	Accounts      []AccountChange `json:"accounts"`
}

type ServiceErrors struct {
	Unit   string          `json:"unit"`
	Known  bool            `json:"known"`
	Groups []LogErrorGroup `json:"groups"`
}

const (
	CrashOOM      = "oom"
	CrashSegfault = "segfault"

	AccountNew   = "new_user"
	AccountAdmin = "admin_group"

	EventProcessKilled = "process_killed"
	EventAccountAdded  = "account_added"
)
