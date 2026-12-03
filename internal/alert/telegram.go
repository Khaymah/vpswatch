package alert

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type Telegram struct {
	apiURL     string
	credential string
	chatID     string
	client     *http.Client
}

func NewTelegram(apiURL, credentialFile, chatID string) (*Telegram, error) {
	fi, err := os.Stat(credentialFile)
	if err != nil {
		return nil, fmt.Errorf("alert: telegram credential file: %w", err)
	}
	if fi.Mode().Perm()&0o007 != 0 {
		return nil, fmt.Errorf("alert: telegram credential file %s is readable by others; chmod 0640", credentialFile)
	}
	b, err := os.ReadFile(credentialFile)
	if err != nil {
		return nil, fmt.Errorf("alert: read telegram credential file: %w", err)
	}
	cred := strings.TrimSpace(string(b))
	if cred == "" || chatID == "" {
		return nil, errors.New("alert: telegram credential and chat_id are required")
	}
	return &Telegram{apiURL: strings.TrimSuffix(apiURL, "/"), credential: cred, chatID: chatID, client: &http.Client{Timeout: 10 * time.Second}}, nil
}

func (t *Telegram) Send(ctx context.Context, text string) error {
	form := url.Values{"chat_id": {t.chatID}, "text": {text}, "disable_web_page_preview": {"true"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.apiURL+"/bot"+t.credential+"/sendMessage", strings.NewReader(form.Encode()))
	if err != nil {
		return errors.New("alert: build telegram request")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := t.client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return fmt.Errorf("alert: telegram send: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("alert: telegram status %d", resp.StatusCode)
	}
	return nil
}
