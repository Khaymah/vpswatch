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

var ErrNoConversation = errors.New("store: conversation not found")

func (s *Store) Conversations(ctx context.Context, limit int) ([]model.ChatConversation, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, title, created_at, updated_at FROM chat_conversations ORDER BY updated_at DESC, id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("store: query conversations: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []model.ChatConversation{}
	for rows.Next() {
		var c model.ChatConversation
		var created, updated int64
		if err := rows.Scan(&c.ID, &c.Title, &created, &updated); err != nil {
			return nil, err
		}
		c.CreatedAt, c.UpdatedAt = time.Unix(created, 0), time.Unix(updated, 0)
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) Conversation(ctx context.Context, id int64) (model.ChatConversation, error) {
	var c model.ChatConversation
	var created, updated int64
	err := s.db.QueryRowContext(ctx, `SELECT id, title, created_at, updated_at FROM chat_conversations WHERE id = ?`, id).Scan(&c.ID, &c.Title, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return c, ErrNoConversation
	}
	if err != nil {
		return c, fmt.Errorf("store: query conversation: %w", err)
	}
	c.CreatedAt, c.UpdatedAt = time.Unix(created, 0), time.Unix(updated, 0)
	rows, err := s.db.QueryContext(ctx, `SELECT id, role, text, tools, model, input_tokens, output_tokens, at FROM chat_messages WHERE conversation_id = ? ORDER BY id`, id)
	if err != nil {
		return c, fmt.Errorf("store: query chat messages: %w", err)
	}
	defer func() { _ = rows.Close() }()
	c.Messages = []model.ChatMessage{}
	for rows.Next() {
		var m model.ChatMessage
		var tools string
		var at int64
		if err := rows.Scan(&m.ID, &m.Role, &m.Text, &tools, &m.Model, &m.InputTokens, &m.OutputTokens, &at); err != nil {
			return c, err
		}
		if err := json.Unmarshal([]byte(tools), &m.Tools); err != nil {
			m.Tools = nil
		}
		m.At = time.Unix(at, 0)
		c.Messages = append(c.Messages, m)
	}
	return c, rows.Err()
}

func (s *Store) SaveChat(ctx context.Context, conversation int64, title string, msgs ...model.ChatMessage) (int64, error) {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var latest int64
		if conversation == 0 && len(msgs) > 0 {
			at := msgs[0].At.Unix()
			res, err := tx.ExecContext(ctx, `INSERT INTO chat_conversations (title, created_at, updated_at) VALUES (?, ?, ?)`, title, at, at)
			if err != nil {
				return fmt.Errorf("store: start conversation: %w", err)
			}
			if conversation, err = res.LastInsertId(); err != nil {
				return err
			}
		}
		for _, m := range msgs {
			tools, err := json.Marshal(m.Tools)
			if err != nil {
				return err
			}
			if m.Tools == nil {
				tools = []byte("[]")
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO chat_messages (conversation_id, role, text, tools, model, input_tokens, output_tokens, at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
				conversation, m.Role, m.Text, string(tools), m.Model, m.InputTokens, m.OutputTokens, m.At.Unix()); err != nil {
				return fmt.Errorf("store: append chat: %w", err)
			}
			latest = max(latest, m.At.Unix())
		}
		res, err := tx.ExecContext(ctx, `UPDATE chat_conversations SET updated_at = ? WHERE id = ?`, latest, conversation)
		if err != nil {
			return fmt.Errorf("store: touch conversation: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNoConversation
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return conversation, nil
}

func (s *Store) DeleteConversations(ctx context.Context, id int64) (int64, error) {
	var n int64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		where, args := "", []any{}
		if id > 0 {
			where, args = " WHERE id = ?", []any{id}
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM chat_conversations`+where, args...)
		if err != nil {
			return fmt.Errorf("store: delete conversations: %w", err)
		}
		n, _ = res.RowsAffected()
		msgWhere := ""
		if id > 0 {
			msgWhere = " WHERE conversation_id = ?"
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM chat_messages`+msgWhere, args...); err != nil {
			return fmt.Errorf("store: delete chat messages: %w", err)
		}
		return nil
	})
	return n, err
}
