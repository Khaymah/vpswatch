export type Cause = "unknown" | "cpu" | "iowait" | "steal";

export interface CPUBreakdown {
  user_pct: number;
  nice_pct: number;
  system_pct: number;
  irq_pct: number;
  softirq_pct: number;
  iowait_pct: number;
  steal_pct: number;
  idle_pct: number;
}

export interface MemBreakdown {
  anon_bytes: number;
  file_bytes: number;
  shmem_bytes: number;
  kernel_bytes: number;
  swap_bytes: number;
  pss_bytes: number;
}

export interface Pressure {
  some_avg10_pct: number;
  some_avg60_pct: number;
  some_avg300_pct: number;
  full_avg10_pct: number;
}

export interface DiskUsage {
  mount: string;
  device: string;
  fs_type: string;
  total_bytes: number;
  used_bytes: number;
  avail_bytes: number;
  inodes_total: number;
  inodes_used: number;
}

export type SignalName = "cpu" | "memory" | "disk" | "network" | "load" | "steal";
export type SignalLevel = "unknown" | "normal" | "warning" | "critical";

export interface SignalStatus {
  signal: SignalName;
  level: SignalLevel;
  value: number;
  unit: "%" | "B/s" | "";
  detail: string;
}

export interface Host {
  disks?: DiskUsage[] | null;
  net?: { rx_bytes_per_sec: number; tx_bytes_per_sec: number };
  disk_io?: { read_bytes_per_sec: number; write_bytes_per_sec: number };
  at: string;
  boot_time: string;
  cpu_count: number;
  cpu: CPUBreakdown;
  mem: {
    total_bytes: number;
    available_bytes: number;
    free_bytes: number;
    swap_total_bytes: number;
    swap_free_bytes: number;
  };
  load: { load1: number; load5: number; load15: number };
  pressure: { cpu: Pressure; memory: Pressure; io: Pressure };
}

export interface ProcKey {
  pid: number;
  start_time: number;
}

export interface Proc {
  key: ProcKey;
  ppid: number;
  uid: number;
  comm: string;
  exe?: string;
  cmdline?: string[] | null;
  cgroup_path: string;
  state: string;
  started_at: string;
  is_kernel_thread: boolean;
  cpu_pct: number;
  rss_bytes: number;
  pss_bytes: number;
  swap_bytes: number;
  thread_count: number;
  ports?: number[] | null;
}

export interface Group {
  key: string;
  kind: string;
  unit?: string;
  procs: ProcKey[] | null;
  ports?: number[] | null;
  cpu_pct: number;
  mem: MemBreakdown;
  thread_count: number;
}

export interface Culprit {
  group_key: string;
  kind: string;
  cpu_pct: number;
  share_pct: number;
}

export type TriggerKind = "traffic" | "cron" | "change" | "unknown";

export interface Trigger {
  kind: TriggerKind;
  text: LText;
  evidence: string[] | null;
}

export interface Recurrence {
  kind: "interval" | "hourly" | "daily";
  every_min?: number;
  hour: number;
  minute: number;
  count: number;
  days?: number;
  count_24h: number;
  last_at: string;
  text: LText;
}

export interface SiteImpact {
  app_id: string;
  app: string;
  errors_5xx: number;
  usual_errors_5xx: number;
}

export interface Incident {
  id: number;
  app_id?: string;
  trigger?: Trigger;
  recurrence?: Recurrence;
  during?: VpsEvent[] | null;
  sites?: SiteImpact[] | null;
  before?: VpsEvent[] | null;
  started_at: string;
  ended_at: string;
  cause: Cause;
  peak_cpu_pct: number;
  avg_cpu_pct: number;
  base_cpu_pct: number;
  at_peak: CPUBreakdown;
  culprits: Culprit[] | null;
  new_procs?: Proc[] | null;
}

export interface Live {
  at: string;
  interval_ns: number;
  host: Host;
  groups: Group[] | null;
  procs: Proc[] | null;
  proc_count: number;
  open_incident?: Incident;
  status?: SignalStatus[] | null;
}

export interface HostPoint {
  at: string;
  cpu: CPUBreakdown;
  max_active_pct?: number;
  mem_used_bytes: number;
  swap_used_bytes?: number;
  load1: number;
  cpu_pressure_pct?: number;
  memory_pressure_pct?: number;
  io_pressure_pct?: number;
  disk_used_pct?: number;
  net_rx_bytes_per_sec?: number;
  net_tx_bytes_per_sec?: number;
  disk_read_bytes_per_sec?: number;
  disk_write_bytes_per_sec?: number;
}

export interface HostSeries {
  resolution_s: number;
  points: HostPoint[] | null;
}

export interface GroupPoint {
  at: string;
  cpu_pct: number;
  mem: MemBreakdown;
  proc_count: number;
}

export interface GroupSeries {
  group_key: string;
  resolution_s: number;
  points: GroupPoint[] | null;
}

export type Usage = "unknown" | "active" | "idle" | "orphan" | "dead";
export type Verdict = "unknown" | "ok" | "wasteful" | "leaking" | "starved" | "unstable";

export interface Finding {
  id: number;
  group_key: string;
  rule: string;
  verdict: Verdict;
  evidence: LText;
  advice: LText;
  first_seen: string;
  last_seen: string;
  resolved: boolean;
}

export interface ServiceReport {
  group_key: string;
  kind: string;
  unit?: string;
  running: boolean;
  usage: Usage;
  usage_reason: LText;
  verdict: Verdict;
  cpu_pct: number;
  avg_cpu_pct: number;
  p95_cpu_pct: number;
  mem: MemBreakdown;
  ports?: number[] | null;
  proc_count: number;
  vhosts?: string[] | null;
  timers?: string[] | null;
  n_restarts: number;
  state?: string;
  findings?: Finding[] | null;
}

export interface Unit {
  name: string;
  description?: string;
  active_state: string;
  sub_state: string;
  n_restarts: number;
}

export interface Timer {
  name: string;
  activates: string;
  active_state: string;
  next_run_at?: string;
  last_run_at?: string;
}

export interface Inventory {
  at: string;
  units: Unit[] | null;
  timers: Timer[] | null;
  cron: { source: string; user: string; schedule: string; command: string }[] | null;
  pm2: { name: string }[] | null;
  vhosts: { file: string }[] | null;
  errors?: string[] | null;
}

export interface AgentStatus {
  hostname?: string;
  os_name?: string;
  kernel?: string;
  boot_time?: string;
  version: string;
  started_at: string;
  pid: number;
  rss_bytes: number;
  cpu_pct: number;
  has_cgroup_v2: boolean;
  proc_count: number;
  group_count: number;
  interval_ns: number;
  baseline_cpu_pct: number;
  has_store: boolean;
  update?: UpdateState;
}

export interface UpdateState {
  checked_at: string;
  current?: string;
  latest?: string;
  installed?: string;
  channel?: string;
  error?: string;
  failed?: string;
}

export interface GroupMem {
  group_key: string;
  kind: string;
  mem: MemBreakdown;
  share_pct: number;
}

export interface MemReport {
  at: string;
  total_bytes: number;
  available_bytes: number;
  apps_bytes: number;
  page_cache_bytes: number;
  shmem_bytes: number;
  slab_bytes: number;
  free_bytes: number;
  swap_used_bytes: number;
  swap_total_bytes: number;
  unattributed_bytes: number;
  groups: GroupMem[] | null;
}

export interface PathUsage {
  path: string;
  group_key?: string;
  source: string;
  bytes: number;
  files: number;
  growth_bytes_7d: number;
  has_growth: boolean;
  newest_mod_at?: string;
  last_access_at?: string;
  atime_mode: string;
  truncated: boolean;
  top?: { name: string; bytes: number }[] | null;
}

export interface Waste {
  kind: string;
  path: string;
  group_key?: string;
  bytes: number;
  detail: string;
}

export interface FileAudit {
  at: string;
  duration_ns: number;
  paths: PathUsage[] | null;
  waste: Waste[] | null;
  reclaimable_bytes: number;
  errors?: string[] | null;
  databases?: Database[] | null;
  slow_queries?: SlowQueries;
  pg_slow_queries?: SlowQueries;
}

export interface DBTable {
  name: string;
  bytes: number;
}

export interface SlowDatabase {
  name: string;
  count: number;
  avg_seconds: number;
  max_seconds: number;
  max_rows_examined: number;
}

export interface SlowQueries {
  known: boolean;
  file?: string;
  count_24h: number;
  max_seconds: number;
  last_at: string;
  databases: SlowDatabase[] | null;
}

export interface Database {
  engine: string;
  name: string;
  path: string;
  bytes: number;
  system: boolean;
  tables: DBTable[] | null;
  growth_bytes_7d: number;
  has_growth: boolean;
}

export type Severity = "info" | "warning" | "critical";

export interface VpsEvent {
  id: number;
  at: string;
  kind: string;
  severity: Severity;
  group_key?: string;
  path?: string;
  detail: string;
  text?: LText;
}

export interface AppConfig {
  agent?: Record<string, string | number | null>;
  spike?: Record<string, number>;
  web?: Record<string, string | number>;
  store?: Record<string, string | number>;
  files?: Partial<{ audit_every_ns: number; max_entries: number; watch_paths: string[] | null; watch_debounce_ns: number; max_watches: number }>;
  alerts?: Partial<{
    min_severity: string;
    cooldown_ns: number;
    max_per_hour: number;
    telegram: Partial<{ enabled: boolean; credential_file: string; chat_id: string; api_url: string }>;
  }>;
}

export type AppState = "unknown" | "running" | "stopped" | "failed" | "broken";
export type AppKind = "pm2" | "systemd" | "site" | "process";

export interface PathHit {
  path: string;
  requests: number;
  errors_5xx: number;
  timed?: number;
  avg_millis?: number;
  max_millis?: number;
  p95_millis?: number;
}

export interface AppDomain {
  name: string;
  file: string;
  upstream_ports?: number[] | null;
  linked_by: string;
  last_request_at: string;
  requests_24h: number;
  bot_requests_24h: number;
  errors_5xx_24h: number;
  top_paths?: PathHit[] | null;
  slow_paths?: PathHit[] | null;
  timed_requests?: number;
  p50_millis?: number;
  p95_millis?: number;
  has_traffic: boolean;
  upstream_missing?: number[] | null;
}

export interface App {
  id: string;
  name: string;
  kind: AppKind;
  runtime?: string;
  owner?: string;
  state: AppState;
  state_reason: string;
  state_since: string;
  since_exact: boolean;
  first_seen: string;
  group_keys?: string[] | null;
  ports?: number[] | null;
  domains?: AppDomain[] | null;
  dir?: string;
  cron?: { source: string; user: string; schedule: string; command: string }[] | null;
  proc_count: number;
  cpu_pct: number;
  avg_cpu_pct: number;
  mem: MemBreakdown;
  mem_share_pct: number;
  restarts: number;
  last_request_at: string;
  last_active_at: string;
  last_output_at: string;
  last_used_at: string;
  state_detail?: LText;
  unused: boolean;
  system: boolean;
}

export interface LText {
  ar: string;
  en: string;
}

export interface InsightItem {
  subject: string;
  app_id?: string;
  detail: LText;
  since: string;
  bytes?: number;
}

export interface Insight {
  id: string;
  kind: string;
  severity: "info" | "warning" | "critical";
  title: LText;
  why: LText;
  action: LText;
  commands?: string[] | null;
  items?: InsightItem[] | null;
  technical?: string[] | null;
  saves_ram_bytes?: number;
  saves_disk_bytes?: number;
  since: string;
  confidence: number;
  impact: number;
}

export interface Overview {
  at: string;
  warming?: boolean;
  level: "unknown" | "normal" | "warning" | "critical";
  summary: LText;
  insights: Insight[] | null;
  capacity: {
    mount: string;
    used_pct: number;
    growth_pct_per_day: number;
    days_until_full: number;
    has_forecast: boolean;
    mem_used_pct: number;
    mem_peak_pct: number;
  };
  app_counts: { running: number; stopped: number; broken: number; unused: number };
  cleanup: { ram_bytes: number; disk_bytes: number; count: number };
}

export type ChannelType = "telegram" | "discord" | "slack" | "webhook";

export interface ChannelSettings {
  id: string;
  type: ChannelType;
  name: string;
  enabled: boolean;
  min_severity: "" | Severity;
  kinds: string[] | null;
  language: "" | "ar" | "en";
  quiet_from: string;
  quiet_to: string;
  chat_id: string;
  secret_set: boolean;
  secret?: string;
}

export interface IgnoredInsight {
  id: string;
  until: string;
  note?: string;
}

export interface ProjectSettings {
  name: string;
  apps: string[] | null;
}

export type WatchMetric = "ram_bytes" | "cpu_pct" | "down" | "requests_24h" | "error_pct";
export type WatchOp = "above" | "below" | "";

export interface Watch {
  id: string;
  target: string;
  metric: WatchMetric;
  op: WatchOp;
  value: number;
  for_ns: number;
  severity: Severity;
}

export interface SettingsData {
  language: "ar" | "en";
  onboarded: boolean;
  spike: { threshold_pct: number; min_pct: number; delta_pct: number; hysteresis_pct: number; sustain_ns: number; recover_ns: number };
  alerts: {
    min_severity: Severity;
    cooldown_ns: number;
    max_per_hour: number;
    channels: ChannelSettings[] | null;
    digest: { enabled: boolean; weekday: number; hour: number };
  };
  files: { extra_roots: string[] | null; watch_paths: string[] | null; audit_every_ns: number };
  inventory: { panel: string; nginx_conf_dirs: string[] | null };
  insights: { unused_after_days: number; ignored: IgnoredInsight[] | null };
  projects: ProjectSettings[] | null;
  watches: Watch[] | null;
  update: { channel: "auto" | "stable" | "rc" | "off" };
  checks: { sites: boolean; backup_dirs: string[] | null };
  ai: AISettings;
}

export interface AISettings {
  enabled: boolean;
  model: string;
  private_paths: string[] | null;
  chat_scopes: string[] | null;
  key_set: boolean;
  key?: string;
}

export interface ChatMessage {
  id: number;
  role: "user" | "assistant";
  text: string;
  tools?: string[];
  model?: string;
  input_tokens?: number;
  output_tokens?: number;
  at: string;
}

export interface ChatConversation {
  id: number;
  title: string;
  created_at: string;
  updated_at: string;
  messages?: ChatMessage[];
}

export interface ChatSent {
  conversation_id: number;
  message: ChatMessage;
}

export interface ExplainResult {
  text: string;
  model: string;
  cached: boolean;
}

export interface ShareRow {
  id: string;
  name: string;
  project: string;
  apps: number;
  avg_cpu_pct: number;
  cpu_share_pct: number;
  avg_mem_bytes: number;
  mem_share_pct: number;
  disk_bytes: number;
  disk_share_pct: number;
  requests: number;
  traffic_share_pct: number;
  share_pct: number;
}

export interface Report {
  from: string;
  to: string;
  days: number;
  host: string;
  has_history: boolean;
  apps: ShareRow[] | null;
  projects: ShareRow[] | null;
  summary: LText;
  happened: LText[] | null;
  fixed: LText[] | null;
  next: LText[] | null;
}

export interface ChannelStatus {
  id: string;
  name: string;
  type: string;
  last_ok_at?: string;
  last_error_at?: string;
  last_error?: string;
}

export interface SettingsView {
  settings: SettingsData;
  revision: string;
  locked: { mode: string; listen: string; public_url: string; config_path: string; state_dir: string; store_path: string };
  channels: ChannelStatus[] | null;
  insight_kinds: string[] | null;
  writable: boolean;
  needs_restart: boolean;
  restart_command: string;
}

export interface AppProc {
  pid: number;
  ppid: number;
  depth: number;
  name: string;
  cpu_pct: number;
  rss_bytes: number;
  threads: number;
  fds: number;
  sockets?: number;
  files?: number;
  pipes?: number;
  fd_kinds?: boolean;
  started_at: string;
}

export interface HourTraffic {
  at: string;
  requests: number;
  bots: number;
  errors_5xx: number;
}

export interface MemoryTrend {
  growth_bytes_per_day: number;
  r2: number;
  growing: boolean;
  days_until_pressure: number;
  text: LText;
}

export interface AppDisk {
  total_bytes: number;
  growth_bytes_7d: number;
  has_growth: boolean;
  paths: PathUsage[] | null;
  waste: Waste[] | null;
}

export interface LogErrorGroup {
  source: string;
  message: string;
  count: number;
  last_at: string;
}

export type Pattern = "steady" | "peak_hour" | "quiet" | "mixed" | "unknown";

export interface AppAnalysis {
  app_id: string;
  at: string;
  processes: AppProc[] | null;
  heatmap: number[][];
  heatmap_samples: number[][];
  pattern: Pattern;
  pattern_text: LText;
  peak_hour: number;
  memory: MemoryTrend;
  disk: AppDisk;
  traffic: HourTraffic[] | null;
  error_bursts: HourTraffic[] | null;
  timeline: VpsEvent[] | null;
  log_errors: LogErrorGroup[] | null;
  error_hours?: { at: string; count: number }[] | null;
  php_slow?: { known: boolean; count_24h: number; last_at: string; top: { function: string; count: number }[] | null };
}

export interface TLSCheck {
  not_after: string;
  days_left: number;
  issuer?: string;
  problem?: string;
}

export interface SiteCheck {
  domain: string;
  url: string;
  at: string;
  ok: boolean;
  status: number;
  millis: number;
  error?: string;
  failing_for: number;
  since: string;
  tls?: TLSCheck | null;
}

export interface ExposedPort {
  port: number;
  address: string;
  app_id?: string;
  name: string;
  kind: string;
}

export interface LoginSource {
  address: string;
  count: number;
}

export interface BackupTarget {
  kind: string;
  name: string;
  last_at: string;
  last_bytes: number;
  prev_bytes: number;
  count: number;
  file?: string;
}

export interface HygieneFinding {
  kind: string;
  path: string;
  site?: string;
}

export interface Posture {
  at: string;
  sites_at: string;
  sites_on: boolean;
  sites: SiteCheck[] | null;
  exposed: ExposedPort[] | null;
  firewall: { known: boolean; active: boolean; name?: string };
  ssh: {
    config_known: boolean;
    password_login: boolean;
    root_login: string;
    log_known: boolean;
    failed_24h: number;
    top_sources: LoginSource[] | null;
    new_logins: LoginSource[] | null;
    accepted_24h: number;
    accepted_password_24h: number;
  };
  updates: { known: boolean; manager?: string; pending: number; security: number; security_known?: boolean; reboot_required: boolean; kernel_newer: boolean; os: string; eol: string; eol_known: boolean };
  backups: { dirs: string[] | null; files: number; targets: BackupTarget[] | null; tools: string[] | null };
  hygiene: HygieneFinding[] | null;
  cert_renewal_found: boolean;
  journal?: JournalState;
}

export interface CronRun {
  user: string;
  schedule: string;
  command: string;
  last_run_at: string;
  runs_24h: number;
}

export interface KernelCrash {
  kind: "oom" | "segfault";
  process: string;
  count: number;
  last_at: string;
}

export interface SudoUse {
  user: string;
  target: string;
  count: number;
  failed: number;
  last_at: string;
}

export interface AccountChange {
  kind: "new_user" | "admin_group";
  user: string;
  group?: string;
  uid?: number;
  at: string;
}

export interface JournalState {
  known: boolean;
  cron_partial: boolean;
  cron_runs: CronRun[] | null;
  cron_unknown: number;
  kernel_known: boolean;
  crashes: KernelCrash[] | null;
  security_known: boolean;
  sudo: SudoUse[] | null;
  accounts: AccountChange[] | null;
}

export interface ServiceErrors {
  unit: string;
  known: boolean;
  groups: LogErrorGroup[];
}

export type ActionVerb = "pm2_restart" | "unit_restart" | "nginx_reload";

export interface ActionItem {
  id: string;
  verb: ActionVerb;
  target?: string;
  user?: string;
  steps: string[][];
  hash: string;
}

export interface ActionRecord {
  run_id: string;
  id: string;
  verb: ActionVerb;
  target?: string;
  source: "dashboard" | "chat";
  start: string;
  duration_ms: number;
  ok: boolean;
  exit_code: number;
  error?: string;
  output?: string;
}

export type ActionsReason = "no_file" | "invalid" | "listener" | "no_executor";

export interface ActionsView {
  available: boolean;
  reason?: ActionsReason;
  error?: string;
  items: ActionItem[];
  history: ActionRecord[];
  ssh: boolean;
}

export interface ActionPrepared {
  nonce: string;
  id: string;
  steps: string[][];
  expires_at: string;
}
