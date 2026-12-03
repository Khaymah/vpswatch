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

export interface Host {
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

export interface Incident {
  id: number;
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
}

export interface HostPoint {
  at: string;
  cpu: CPUBreakdown;
  mem_used_bytes: number;
  load1: number;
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
