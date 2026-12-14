package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

const (
	ResRaw    = 0
	ResMinute = 60
	ResHour   = 3600
)

type GroupRow struct {
	Key   string
	Point model.GroupPoint
}

type Batch struct {
	Hosts  []model.HostPoint
	Groups []GroupRow
}

func (b Batch) Empty() bool { return len(b.Hosts) == 0 && len(b.Groups) == 0 }

const hostColumns = `res_s, ts, user_pct, nice_pct, system_pct, irq_pct, softirq_pct, iowait_pct, steal_pct, idle_pct, max_active_pct, mem_used_bytes, swap_used_bytes, load1, cpu_pressure_pct, memory_pressure_pct, io_pressure_pct, disk_used_pct, net_rx_bytes_per_sec, net_tx_bytes_per_sec, disk_read_bytes_per_sec, disk_write_bytes_per_sec`

const insertHost = `INSERT OR REPLACE INTO host_samples (` + hostColumns + `) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

const insertGroup = `INSERT OR REPLACE INTO group_samples (res_s, group_key, ts, cpu_pct, anon_bytes, file_bytes, shmem_bytes, kernel_bytes, swap_bytes, pss_bytes, read_bytes_per_sec, write_bytes_per_sec, fd_count, thread_count, proc_count) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`

func (s *Store) WriteBatch(ctx context.Context, b Batch) error {
	if b.Empty() {
		return nil
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := insertHosts(ctx, tx, ResRaw, b.Hosts); err != nil {
			return err
		}
		return insertGroups(ctx, tx, ResRaw, b.Groups)
	})
}

func insertHosts(ctx context.Context, tx *sql.Tx, res int, hosts []model.HostPoint) error {
	if len(hosts) == 0 {
		return nil
	}
	stmt, err := tx.PrepareContext(ctx, insertHost)
	if err != nil {
		return fmt.Errorf("store: prepare host insert: %w", err)
	}
	defer func() { _ = stmt.Close() }()
	for _, h := range hosts {
		c := h.CPU
		if _, err := stmt.ExecContext(ctx, res, h.At.Unix(), c.UserPct, c.NicePct, c.SystemPct, c.IRQPct, c.SoftIRQPct, c.IOWaitPct, c.StealPct, c.IdlePct, h.MaxActivePct, int64(h.MemUsedBytes), int64(h.SwapUsedBytes), h.Load1, h.CPUPressurePct, h.MemoryPressurePct, h.IOPressurePct,
			h.DiskUsedPct, h.NetRxBytesPerSec, h.NetTxBytesPerSec, h.DiskReadBytesPerSec, h.DiskWriteBytesPerSec); err != nil {
			return fmt.Errorf("store: insert host sample: %w", err)
		}
	}
	return nil
}

func insertGroups(ctx context.Context, tx *sql.Tx, res int, rows []GroupRow) error {
	if len(rows) == 0 {
		return nil
	}
	stmt, err := tx.PrepareContext(ctx, insertGroup)
	if err != nil {
		return fmt.Errorf("store: prepare group insert: %w", err)
	}
	defer func() { _ = stmt.Close() }()
	for _, r := range rows {
		p, m := r.Point, r.Point.Mem
		if _, err := stmt.ExecContext(ctx, res, r.Key, p.At.Unix(), p.CPUPct, int64(m.AnonBytes), int64(m.FileBytes), int64(m.ShmemBytes), int64(m.KernelBytes), int64(m.SwapBytes), int64(m.PSSBytes), p.ReadBytesPerSec, p.WriteBytesPerSec, p.FDCount, p.ThreadCount, p.ProcCount); err != nil {
			return fmt.Errorf("store: insert group sample: %w", err)
		}
	}
	return nil
}

func ResolutionFor(span time.Duration) int {
	switch {
	case span <= time.Hour:
		return ResRaw
	case span <= 48*time.Hour:
		return ResMinute
	default:
		return ResHour
	}
}

func (s *Store) HostSeries(ctx context.Context, from, to time.Time) ([]model.HostPoint, int, error) {
	res := ResolutionFor(to.Sub(from))
	rows, err := s.db.QueryContext(ctx, `SELECT ts, user_pct, nice_pct, system_pct, irq_pct, softirq_pct, iowait_pct, steal_pct, idle_pct, max_active_pct, mem_used_bytes, swap_used_bytes, load1, cpu_pressure_pct, memory_pressure_pct, io_pressure_pct, disk_used_pct, net_rx_bytes_per_sec, net_tx_bytes_per_sec, disk_read_bytes_per_sec, disk_write_bytes_per_sec FROM host_samples WHERE res_s = ? AND ts >= ? AND ts <= ? ORDER BY ts`, res, from.Unix(), to.Unix())
	if err != nil {
		return nil, res, fmt.Errorf("store: query host series: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []model.HostPoint
	for rows.Next() {
		var h model.HostPoint
		var ts, mem, swap int64
		c := &h.CPU
		if err := rows.Scan(&ts, &c.UserPct, &c.NicePct, &c.SystemPct, &c.IRQPct, &c.SoftIRQPct, &c.IOWaitPct, &c.StealPct, &c.IdlePct, &h.MaxActivePct, &mem, &swap, &h.Load1, &h.CPUPressurePct, &h.MemoryPressurePct, &h.IOPressurePct,
			&h.DiskUsedPct, &h.NetRxBytesPerSec, &h.NetTxBytesPerSec, &h.DiskReadBytesPerSec, &h.DiskWriteBytesPerSec); err != nil {
			return nil, res, fmt.Errorf("store: scan host sample: %w", err)
		}
		h.At, h.MemUsedBytes, h.SwapUsedBytes = time.Unix(ts, 0), uint64(mem), uint64(swap)
		out = append(out, h)
	}
	return out, res, rows.Err()
}

func (s *Store) GroupSeries(ctx context.Context, key string, from, to time.Time) ([]model.GroupPoint, int, error) {
	res := ResolutionFor(to.Sub(from))
	rows, err := s.db.QueryContext(ctx, `SELECT ts, cpu_pct, anon_bytes, file_bytes, shmem_bytes, kernel_bytes, swap_bytes, pss_bytes, read_bytes_per_sec, write_bytes_per_sec, fd_count, thread_count, proc_count FROM group_samples WHERE res_s = ? AND group_key = ? AND ts >= ? AND ts <= ? ORDER BY ts`, res, key, from.Unix(), to.Unix())
	if err != nil {
		return nil, res, fmt.Errorf("store: query group series: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []model.GroupPoint
	for rows.Next() {
		p, err := scanGroupPoint(rows)
		if err != nil {
			return nil, res, err
		}
		out = append(out, p)
	}
	return out, res, rows.Err()
}

func scanGroupPoint(rows *sql.Rows) (model.GroupPoint, error) {
	var p model.GroupPoint
	var ts, anon, file, shmem, kernel, swap, pss int64
	if err := rows.Scan(&ts, &p.CPUPct, &anon, &file, &shmem, &kernel, &swap, &pss, &p.ReadBytesPerSec, &p.WriteBytesPerSec, &p.FDCount, &p.ThreadCount, &p.ProcCount); err != nil {
		return p, fmt.Errorf("store: scan group sample: %w", err)
	}
	p.At = time.Unix(ts, 0)
	p.Mem = model.MemBreakdown{AnonBytes: uint64(anon), FileBytes: uint64(file), ShmemBytes: uint64(shmem), KernelBytes: uint64(kernel), SwapBytes: uint64(swap), PSSBytes: uint64(pss)}
	return p, nil
}

func (s *Store) GroupKeysSince(ctx context.Context, since time.Time) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT group_key FROM group_samples WHERE res_s IN (0, 60) AND ts >= ?`, since.Unix())
	if err != nil {
		return nil, fmt.Errorf("store: query group keys: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}
