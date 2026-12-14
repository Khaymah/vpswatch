CREATE TABLE host_samples (
    res_s INTEGER NOT NULL,
    ts INTEGER NOT NULL,
    user_pct REAL NOT NULL,
    nice_pct REAL NOT NULL,
    system_pct REAL NOT NULL,
    irq_pct REAL NOT NULL,
    softirq_pct REAL NOT NULL,
    iowait_pct REAL NOT NULL,
    steal_pct REAL NOT NULL,
    idle_pct REAL NOT NULL,
    max_active_pct REAL NOT NULL,
    mem_used_bytes INTEGER NOT NULL,
    swap_used_bytes INTEGER NOT NULL,
    load1 REAL NOT NULL,
    cpu_pressure_pct REAL NOT NULL,
    memory_pressure_pct REAL NOT NULL,
    io_pressure_pct REAL NOT NULL,
    PRIMARY KEY (res_s, ts)
) WITHOUT ROWID;

CREATE TABLE group_samples (
    res_s INTEGER NOT NULL,
    group_key TEXT NOT NULL,
    ts INTEGER NOT NULL,
    cpu_pct REAL NOT NULL,
    anon_bytes INTEGER NOT NULL,
    file_bytes INTEGER NOT NULL,
    shmem_bytes INTEGER NOT NULL,
    kernel_bytes INTEGER NOT NULL,
    swap_bytes INTEGER NOT NULL,
    pss_bytes INTEGER NOT NULL,
    read_bytes_per_sec REAL NOT NULL,
    write_bytes_per_sec REAL NOT NULL,
    fd_count INTEGER NOT NULL,
    thread_count INTEGER NOT NULL,
    proc_count INTEGER NOT NULL,
    PRIMARY KEY (res_s, group_key, ts)
) WITHOUT ROWID;

CREATE INDEX idx_group_samples_res_s_ts ON group_samples (res_s, ts);

CREATE TABLE incidents (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    started_at INTEGER NOT NULL,
    ended_at INTEGER NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL,
    cause TEXT NOT NULL,
    peak_cpu_pct REAL NOT NULL,
    avg_cpu_pct REAL NOT NULL,
    base_cpu_pct REAL NOT NULL,
    at_peak_json TEXT NOT NULL,
    culprits_json TEXT NOT NULL,
    new_procs_json TEXT NOT NULL
);

CREATE INDEX idx_incidents_started_at ON incidents (started_at);

CREATE TABLE findings (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    group_key TEXT NOT NULL,
    rule TEXT NOT NULL,
    verdict TEXT NOT NULL,
    evidence TEXT NOT NULL,
    advice TEXT NOT NULL,
    first_seen INTEGER NOT NULL,
    last_seen INTEGER NOT NULL,
    resolved INTEGER NOT NULL DEFAULT 0
);

CREATE UNIQUE INDEX idx_findings_group_key_rule_open ON findings (group_key, rule) WHERE resolved = 0;

CREATE TABLE meta (
    key TEXT PRIMARY KEY,
    value INTEGER NOT NULL
) WITHOUT ROWID;
