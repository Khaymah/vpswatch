package model

import "time"

type Unit struct {
	Name           string    `json:"name"`
	Description    string    `json:"description,omitempty"`
	ActiveState    string    `json:"active_state"`
	SubState       string    `json:"sub_state"`
	UnitFileState  string    `json:"unit_file_state,omitempty"`
	NRestarts      int       `json:"n_restarts"`
	MainPID        int32     `json:"main_pid,omitempty"`
	MemoryMaxBytes uint64    `json:"memory_max_bytes,omitempty"`
	WorkingDir     string    `json:"working_dir,omitempty"`
	User           string    `json:"user,omitempty"`
	FragmentPath   string    `json:"fragment_path,omitempty"`
	StartedAt      time.Time `json:"started_at,omitempty"`
	Result         string    `json:"result,omitempty"`
	ExitStatus     int       `json:"exit_status,omitempty"`
	Type           string    `json:"type,omitempty"`
	StoppedAt      time.Time `json:"stopped_at,omitempty"`
}

type Timer struct {
	Name        string    `json:"name"`
	Activates   string    `json:"activates"`
	ActiveState string    `json:"active_state"`
	NextRunAt   time.Time `json:"next_run_at,omitempty"`
	LastRunAt   time.Time `json:"last_run_at,omitempty"`
}

type CronEntry struct {
	Source   string `json:"source"`
	User     string `json:"user"`
	Schedule string `json:"schedule"`
	Command  string `json:"command"`
}

type PM2App struct {
	Name          string    `json:"name"`
	Owner         string    `json:"owner"`
	Home          string    `json:"home"`
	Script        string    `json:"script"`
	Cwd           string    `json:"cwd"`
	Instances     int       `json:"instances"`
	DaemonRunning bool      `json:"daemon_running"`
	PIDs          []int32   `json:"pids"`
	Port          uint16    `json:"port,omitempty"`
	Restarts      int       `json:"restarts"`
	LastOutputAt  time.Time `json:"last_output_at"`
	DaemonSeenAt  time.Time `json:"daemon_seen_at,omitempty"`
	NameShared    bool      `json:"name_shared,omitempty"`
	ErrLog        string    `json:"-"`
	OutLog        string    `json:"-"`
	LogUID        uint32    `json:"-"`
}

func (a PM2App) Running() bool { return len(a.PIDs) > 0 }

func (a PM2App) Key() string {
	if a.NameShared {
		return "pm2:" + a.Name + "@" + a.Owner
	}
	return "pm2:" + a.Name
}

type Vhost struct {
	File          string    `json:"file"`
	ServerNames   []string  `json:"server_names"`
	Listen        []string  `json:"listen"`
	Root          string    `json:"root,omitempty"`
	Upstreams     []string  `json:"upstreams,omitempty"`
	UpstreamPorts []uint16  `json:"upstream_ports,omitempty"`
	AccessLog     string    `json:"access_log,omitempty"`
	ErrorLog      string    `json:"error_log,omitempty"`
	LastRequestAt time.Time `json:"last_request_at,omitempty"`
}

type Inventory struct {
	At     time.Time   `json:"at"`
	Units  []Unit      `json:"units"`
	Timers []Timer     `json:"timers"`
	Cron   []CronEntry `json:"cron"`
	PM2    []PM2App    `json:"pm2"`
	Vhosts []Vhost     `json:"vhosts"`
	Errors []string    `json:"errors,omitempty"`
}
