package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

func unixOrZero(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}

func timeOrZero(v int64) time.Time {
	if v == 0 {
		return time.Time{}
	}
	return time.Unix(v, 0)
}

func incidentArgs(inc model.Incident) ([]any, error) {
	atPeak, err := json.Marshal(inc.AtPeak)
	if err != nil {
		return nil, err
	}
	culprits, err := json.Marshal(inc.Culprits)
	if err != nil {
		return nil, err
	}
	newProcs, err := json.Marshal(inc.NewProcs)
	if err != nil {
		return nil, err
	}
	return []any{inc.StartedAt.Unix(), unixOrZero(inc.EndedAt), inc.Cause.String(), inc.PeakCPUPct, inc.AvgCPUPct, inc.BaseCPUPct, string(atPeak), string(culprits), string(newProcs)}, nil
}

func (s *Store) InsertIncident(ctx context.Context, inc model.Incident, now time.Time) (int64, error) {
	args, err := incidentArgs(inc)
	if err != nil {
		return 0, fmt.Errorf("store: encode incident: %w", err)
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO incidents (started_at, ended_at, cause, peak_cpu_pct, avg_cpu_pct, base_cpu_pct, at_peak_json, culprits_json, new_procs_json, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, append(args, now.Unix())...)
	if err != nil {
		return 0, fmt.Errorf("store: insert incident: %w", err)
	}
	return res.LastInsertId()
}

func (s *Store) UpdateIncident(ctx context.Context, inc model.Incident, now time.Time) error {
	args, err := incidentArgs(inc)
	if err != nil {
		return fmt.Errorf("store: encode incident: %w", err)
	}
	args = append(args, now.Unix(), inc.ID)
	_, err = s.db.ExecContext(ctx, `UPDATE incidents SET started_at = ?, ended_at = ?, cause = ?, peak_cpu_pct = ?, avg_cpu_pct = ?, base_cpu_pct = ?, at_peak_json = ?, culprits_json = ?, new_procs_json = ?, updated_at = ? WHERE id = ?`, args...)
	if err != nil {
		return fmt.Errorf("store: update incident %d: %w", inc.ID, err)
	}
	return nil
}

func (s *Store) CloseDanglingIncidents(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `UPDATE incidents SET ended_at = updated_at WHERE ended_at = 0`)
	if err != nil {
		return fmt.Errorf("store: close dangling incidents: %w", err)
	}
	return nil
}

const incidentCols = `id, started_at, ended_at, cause, peak_cpu_pct, avg_cpu_pct, base_cpu_pct, at_peak_json, culprits_json, new_procs_json`

func scanIncident(sc interface{ Scan(...any) error }) (model.Incident, error) {
	var inc model.Incident
	var started, ended int64
	var cause, atPeak, culprits, newProcs string
	if err := sc.Scan(&inc.ID, &started, &ended, &cause, &inc.PeakCPUPct, &inc.AvgCPUPct, &inc.BaseCPUPct, &atPeak, &culprits, &newProcs); err != nil {
		return inc, err
	}
	inc.StartedAt, inc.EndedAt = time.Unix(started, 0), timeOrZero(ended)
	if err := inc.Cause.UnmarshalText([]byte(cause)); err != nil {
		inc.Cause = model.CauseUnknown
	}
	if err := errors.Join(json.Unmarshal([]byte(atPeak), &inc.AtPeak), json.Unmarshal([]byte(culprits), &inc.Culprits), json.Unmarshal([]byte(newProcs), &inc.NewProcs)); err != nil {
		return inc, fmt.Errorf("store: decode incident %d: %w", inc.ID, err)
	}
	return inc, nil
}

func (s *Store) Incidents(ctx context.Context, since time.Time, limit int) ([]model.Incident, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+incidentCols+` FROM incidents WHERE started_at >= ? ORDER BY started_at DESC LIMIT ?`, since.Unix(), limit)
	if err != nil {
		return nil, fmt.Errorf("store: query incidents: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []model.Incident
	for rows.Next() {
		inc, err := scanIncident(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, inc)
	}
	return out, rows.Err()
}

func (s *Store) Incident(ctx context.Context, id int64) (model.Incident, error) {
	inc, err := scanIncident(s.db.QueryRowContext(ctx, `SELECT `+incidentCols+` FROM incidents WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return inc, ErrNotFound
	}
	return inc, err
}
