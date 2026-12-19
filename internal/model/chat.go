package model

import "time"

const (
	ChatUser      = "user"
	ChatAssistant = "assistant"
)

type ChatConversation struct {
	ID        int64         `json:"id"`
	Title     string        `json:"title"`
	CreatedAt time.Time     `json:"created_at"`
	UpdatedAt time.Time     `json:"updated_at"`
	Messages  []ChatMessage `json:"messages,omitempty"`
}

type ChatMessage struct {
	ID           int64     `json:"id"`
	Role         string    `json:"role"`
	Text         string    `json:"text"`
	Tools        []string  `json:"tools,omitempty"`
	Model        string    `json:"model,omitempty"`
	InputTokens  int64     `json:"input_tokens,omitempty"`
	OutputTokens int64     `json:"output_tokens,omitempty"`
	At           time.Time `json:"at"`
}
