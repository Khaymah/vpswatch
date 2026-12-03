package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

type Retention struct {
	Raw    time.Duration
	Minute time.Duration
	Hour   time.Duration
}

func DefaultRetention() Retention {
	return Retention{Raw: 24 * time.Hour, Minute: 7 * 24 * time.Hour, Hour: 90 * 24 * time.Hour}
}

const hostRollup = `INSERT OR REPLACE INTO host_samples (` + hostColumns + `)
SELECT ?, (ts / ?) * ?, AVG(user_pct), AVG(nice_pct), AVG(system_pct), AVG(irq_pct), AVG(softirq_pct), AVG(iowait_pct), AVG(steal_pct), AVG(idle_pct), MAX(max_active_pct), CAST(AVG(mem_used_bytes) AS INTEGER), CAST(AVG(swap_used_bytes) AS INTEGER), AVG(load1), AVG(cpu_pressure_pct), AVG(memory_pressure_pct), AVG(io_pressure_pct), MAX(disk_used_pct), AVG(net_rx_bytes_per_sec), AVG(net_tx_bytes_per_sec), AVG(disk_read_bytes_per_sec), AVG(disk_write_bytes_per_sec)
FROM host_samples WHERE res_s = ? AND ts >= ? AND ts < ? GROUP BY ts / ?`

const groupRollup = `INSERT OR REPLACE INTO group_samples
SELECT ?, group_key, (ts / ?) * ?, AVG(cpu_pct), CAST(AVG(anon_bytes) AS INTEGER), CAST(AVG(file_bytes) AS INTEGER), CAST(AVG(shmem_bytes) AS INTEGER), CAST(AVG(kernel_bytes) AS INTEGER), CAST(AVG(swap_bytes) AS INTEGER), CAST(AVG(pss_bytes) AS INTEGER), AVG(read_bytes_per_sec), AVG(write_bytes_per_sec), CAST(AVG(fd_count) AS INTEGER), CAST(AVG(thread_count) AS INTEGER), CAST(ROUND(AVG(proc_count)) AS INTEGER)
FROM group_samples WHERE res_s = ? AND ts >= ? AND ts < ? GROUP BY group_key, ts / ?`

func (s *Store) Rollup(ctx context.Context, now time.Time) error {
	if err := s.rollupLevel(ctx, now, ResRaw, ResMinute); err != nil {
		return err
	}
	return s.rollupLevel(ctx, now, ResMinute, ResHour)
}

func (s *Store) rollupLevel(ctx context.Context, now time.Time, from, to int) error {
	key := fmt.Sprintf("rollup_%d_done_until", to)
	done, err := s.meta(ctx, key)
	if err != nil {
		return fmt.Errorf("store: read %s: %w", key, err)
	}
	until := now.Unix() / int64(to) * int64(to)
	if until <= done {
		return nil
	}
	start := done
	if start == 0 {
		start = until - int64(to)*48
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, hostRollup, to, to, to, from, start, until, to); err != nil {
			return fmt.Errorf("store: rollup host %d: %w", to, err)
		}
		if _, err := tx.ExecContext(ctx, groupRollup, to, to, to, from, start, until, to); err != nil {
			return fmt.Errorf("store: rollup group %d: %w", to, err)
		}
		return setMeta(ctx, tx, key, until)
	})
}

func (s *Store) Prune(ctx context.Context, now time.Time, r Retention) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		for res, keep := range map[int]time.Duration{ResRaw: r.Raw, ResMinute: r.Minute, ResHour: r.Hour} {
			cutoff := now.Add(-keep).Unix()
			if _, err := tx.ExecContext(ctx, `DELETE FROM host_samples WHERE res_s = ? AND ts < ?`, res, cutoff); err != nil {
				return fmt.Errorf("store: prune host: %w", err)
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM group_samples WHERE res_s = ? AND ts < ?`, res, cutoff); err != nil {
				return fmt.Errorf("store: prune group: %w", err)
			}
		}
		cutoff := now.Add(-r.Hour).Unix()
		if _, err := tx.ExecContext(ctx, `DELETE FROM incidents WHERE ended_at != 0 AND ended_at < ?`, cutoff); err != nil {
			return fmt.Errorf("store: prune incidents: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM findings WHERE resolved = 1 AND last_seen < ?`, cutoff); err != nil {
			return fmt.Errorf("store: prune findings: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM events WHERE at < ?`, cutoff); err != nil {
			return fmt.Errorf("store: prune events: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM apps WHERE last_seen < ?`, cutoff); err != nil {
			return fmt.Errorf("store: prune apps: %w", err)
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM path_sizes WHERE day < ?`, cutoff)
		return err
	})
}
