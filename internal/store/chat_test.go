package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

func TestChat_SavesListsAndDeletesOnlyWhatWasAsked(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	at := time.Unix(1764600000, 0)
	first, err := s.SaveChat(ctx, 0, "why is it slow", model.ChatMessage{Role: model.ChatUser, Text: "why is it slow", At: at}, model.ChatMessage{Role: model.ChatAssistant, Text: "look at the apps", At: at})
	if err != nil || first == 0 {
		t.Fatal(first, err)
	}
	second, _ := s.SaveChat(ctx, 0, "disk", model.ChatMessage{Role: model.ChatUser, Text: "disk", At: at.Add(time.Minute)})
	if again, err := s.SaveChat(ctx, first, "",
		model.ChatMessage{Role: model.ChatUser, Text: "why is it slow", At: at.Add(2 * time.Minute)},
		model.ChatMessage{Role: model.ChatAssistant, Text: "shop-api is busy", Tools: []string{"overview", "app"}, Model: "claude-opus-5-5", InputTokens: 900, OutputTokens: 120, At: at.Add(3 * time.Minute)},
	); err != nil || again != first {
		t.Fatal(again, err)
	}
	list, err := s.Conversations(ctx, 50)
	if err != nil || len(list) != 2 || list[0].ID != first || !list[0].UpdatedAt.Equal(at.Add(3*time.Minute)) {
		t.Fatalf("list %+v %v", list, err)
	}
	c, err := s.Conversation(ctx, first)
	if err != nil || len(c.Messages) != 4 || c.Messages[3].Tools[1] != "app" || c.Messages[3].InputTokens != 900 || c.Title != "why is it slow" || c.Messages[0].Role != model.ChatUser {
		t.Fatalf("conversation %+v %v", c, err)
	}
	if _, err := s.SaveChat(ctx, 999, "x", model.ChatMessage{Role: model.ChatUser, Text: "x", At: at}); !errors.Is(err, ErrNoConversation) {
		t.Errorf("append to a missing conversation: %v", err)
	}
	var orphans int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM chat_messages WHERE conversation_id = 999`).Scan(&orphans)
	if orphans != 0 {
		t.Errorf("a failed save left %d messages", orphans)
	}
	if n, err := s.DeleteConversations(ctx, first); err != nil || n != 1 {
		t.Fatalf("delete one: %d %v", n, err)
	}
	if _, err := s.Conversation(ctx, first); !errors.Is(err, ErrNoConversation) {
		t.Errorf("deleted conversation still there: %v", err)
	}
	if c, _ := s.Conversation(ctx, second); c.ID != second {
		t.Error("deleting one conversation removed another")
	}
	if n, _ := s.DeleteConversations(ctx, 0); n != 1 {
		t.Errorf("delete all removed %d", n)
	}
	var left int
	_ = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM chat_messages`).Scan(&left)
	if left != 0 {
		t.Errorf("%d messages left after deleting everything", left)
	}
}
