package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

func (s *Store) AppRecords(ctx context.Context) (map[string]model.AppRecord, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, first_seen, state, state_since, since_exact, last_request_at, last_active_at FROM apps`)
	if err != nil {
		return nil, fmt.Errorf("store: query apps: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string]model.AppRecord{}
	for rows.Next() {
		var r model.AppRecord
		var first, since, req, active int64
		var state string
		var exact int
		if err := rows.Scan(&r.ID, &first, &state, &since, &exact, &req, &active); err != nil {
			return nil, fmt.Errorf("store: scan app: %w", err)
		}
		if err := r.State.UnmarshalText([]byte(state)); err != nil {
			r.State = model.AppUnknown
		}
		r.FirstSeen, r.StateSince, r.SinceExact = timeOrZero(first), timeOrZero(since), exact == 1
		r.LastRequestAt, r.LastActiveAt = timeOrZero(req), timeOrZero(active)
		out[r.ID] = r
	}
	return out, rows.Err()
}

func (s *Store) SaveAppRecords(ctx context.Context, recs []model.AppRecord, now time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		for _, r := range recs {
			exact := 0
			if r.SinceExact {
				exact = 1
			}
			_, err := tx.ExecContext(ctx, `INSERT INTO apps (id, first_seen, last_seen, state, state_since, since_exact, last_request_at, last_active_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET last_seen = excluded.last_seen, state = excluded.state, state_since = excluded.state_since, since_exact = excluded.since_exact, last_request_at = excluded.last_request_at, last_active_at = excluded.last_active_at`,
				r.ID, unixOrZero(r.FirstSeen), now.Unix(), r.State.String(), unixOrZero(r.StateSince), exact, unixOrZero(r.LastRequestAt), unixOrZero(r.LastActiveAt))
			if err != nil {
				return fmt.Errorf("store: save app %s: %w", r.ID, err)
			}
		}
		return nil
	})
}
