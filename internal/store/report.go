package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

type TrafficDay struct {
	Day       time.Time
	LogPath   string
	Requests  int
	Bots      int
	Errors5xx int
}

func (s *Store) SaveTrafficDays(ctx context.Context, rows []TrafficDay) error {
	if len(rows) == 0 {
		return nil
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		for _, r := range rows {
			_, err := tx.ExecContext(ctx, `INSERT INTO traffic_days (day, log_path, requests, bots, errors_5xx) VALUES (?, ?, ?, ?, ?)
				ON CONFLICT (day, log_path) DO UPDATE SET requests = MAX(requests, excluded.requests), bots = MAX(bots, excluded.bots), errors_5xx = MAX(errors_5xx, excluded.errors_5xx)`,
				r.Day.Unix()/86400, r.LogPath, r.Requests, r.Bots, r.Errors5xx)
			if err != nil {
				return fmt.Errorf("store: save traffic day: %w", err)
			}
		}
		return nil
	})
}

func (s *Store) TrafficTotals(ctx context.Context, from, to time.Time) (map[string]model.HourTraffic, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT log_path, SUM(requests), SUM(bots), SUM(errors_5xx) FROM traffic_days WHERE day >= ? AND day <= ? GROUP BY log_path`, from.Unix()/86400, to.Unix()/86400)
	if err != nil {
		return nil, fmt.Errorf("store: traffic totals: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string]model.HourTraffic{}
	for rows.Next() {
		var p string
		var t model.HourTraffic
		if err := rows.Scan(&p, &t.Requests, &t.Bots, &t.Errors5xx); err != nil {
			return nil, err
		}
		out[p] = t
	}
	return out, rows.Err()
}

func (s *Store) PruneTrafficDays(ctx context.Context, before time.Time) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM traffic_days WHERE day < ?`, before.Unix()/86400); err != nil {
		return fmt.Errorf("store: prune traffic days: %w", err)
	}
	return nil
}

type GroupAverage struct {
	AvgCPUPct    float64
	AvgAnonBytes float64
	Samples      int
}

func (s *Store) GroupAverages(ctx context.Context, from, to time.Time) (map[string]GroupAverage, error) {
	out, err := s.groupAverages(ctx, ResHour, from, to)
	if err != nil || len(out) > 0 {
		return out, err
	}
	return s.groupAverages(ctx, ResMinute, from, to)
}

func (s *Store) groupAverages(ctx context.Context, res int, from, to time.Time) (map[string]GroupAverage, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT group_key, AVG(cpu_pct), AVG(anon_bytes), COUNT(*) FROM group_samples WHERE res_s = ? AND ts >= ? AND ts <= ? GROUP BY group_key`, res, from.Unix(), to.Unix())
	if err != nil {
		return nil, fmt.Errorf("store: group averages: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string]GroupAverage{}
	for rows.Next() {
		var k string
		var a GroupAverage
		if err := rows.Scan(&k, &a.AvgCPUPct, &a.AvgAnonBytes, &a.Samples); err != nil {
			return nil, err
		}
		out[k] = a
	}
	return out, rows.Err()
}

func (s *Store) EventCounts(ctx context.Context, from, to time.Time) (map[string]int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT kind, COUNT(*) FROM events WHERE at >= ? AND at <= ? GROUP BY kind`, from.Unix(), to.Unix())
	if err != nil {
		return nil, fmt.Errorf("store: event counts: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string]int{}
	for rows.Next() {
		var k string
		var n int
		if err := rows.Scan(&k, &n); err != nil {
			return nil, err
		}
		out[k] = n
	}
	return out, rows.Err()
}
