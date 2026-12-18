package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

func (s *Store) SyncFindings(ctx context.Context, groupKey string, current []model.Finding, now time.Time) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		seen := map[string]struct{}{}
		for _, f := range current {
			seen[f.Rule] = struct{}{}
			_, err := tx.ExecContext(ctx, `INSERT INTO findings (group_key, rule, verdict, evidence, advice, evidence_ar, advice_ar, first_seen, last_seen) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(group_key, rule) WHERE resolved = 0 DO UPDATE SET verdict = excluded.verdict, evidence = excluded.evidence, advice = excluded.advice, evidence_ar = excluded.evidence_ar, advice_ar = excluded.advice_ar, last_seen = excluded.last_seen`,
				groupKey, f.Rule, f.Verdict.String(), f.Evidence.EN, f.Advice.EN, f.Evidence.AR, f.Advice.AR, now.Unix(), now.Unix())
			if err != nil {
				return fmt.Errorf("store: upsert finding %s/%s: %w", groupKey, f.Rule, err)
			}
		}
		rows, err := tx.QueryContext(ctx, `SELECT id, rule FROM findings WHERE group_key = ? AND resolved = 0`, groupKey)
		if err != nil {
			return fmt.Errorf("store: open findings: %w", err)
		}
		var stale []int64
		for rows.Next() {
			var id int64
			var rule string
			if err := rows.Scan(&id, &rule); err != nil {
				_ = rows.Close()
				return err
			}
			if _, ok := seen[rule]; !ok {
				stale = append(stale, id)
			}
		}
		_ = rows.Close()
		for _, id := range stale {
			if _, err := tx.ExecContext(ctx, `UPDATE findings SET resolved = 1 WHERE id = ?`, id); err != nil {
				return fmt.Errorf("store: resolve finding %d: %w", id, err)
			}
		}
		return nil
	})
}

func (s *Store) Findings(ctx context.Context, includeResolved bool) ([]model.Finding, error) {
	q := `SELECT id, group_key, rule, verdict, evidence, advice, evidence_ar, advice_ar, first_seen, last_seen, resolved FROM findings`
	if !includeResolved {
		q += ` WHERE resolved = 0`
	}
	rows, err := s.db.QueryContext(ctx, q+` ORDER BY last_seen DESC`)
	if err != nil {
		return nil, fmt.Errorf("store: query findings: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []model.Finding
	for rows.Next() {
		var f model.Finding
		var verdict string
		var first, last int64
		if err := rows.Scan(&f.ID, &f.GroupKey, &f.Rule, &verdict, &f.Evidence.EN, &f.Advice.EN, &f.Evidence.AR, &f.Advice.AR, &first, &last, &f.Resolved); err != nil {
			return nil, fmt.Errorf("store: scan finding: %w", err)
		}
		_ = f.Verdict.UnmarshalText([]byte(verdict))
		f.FirstSeen, f.LastSeen = time.Unix(first, 0), time.Unix(last, 0)
		out = append(out, f)
	}
	return out, rows.Err()
}
