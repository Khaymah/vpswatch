package alert

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Khaymah/vpswatch/internal/config"
	"github.com/Khaymah/vpswatch/internal/netguard"
)

type Sender interface {
	Send(ctx context.Context, m Message, lang string) error
}

var ErrPrivateAddress = netguard.ErrPrivateAddress

func publicAddr(address string) error { return netguard.PublicAddr(address) }

func PublicClient() *http.Client { return publicClient(12*time.Second, 10*time.Second) }

func SlowPublicClient(total time.Duration) *http.Client { return publicClient(total, total) }

func publicClient(total, header time.Duration) *http.Client {
	return &http.Client{
		Timeout:       total,
		Transport:     &http.Transport{Proxy: nil, DialContext: netguard.Dialer(8 * time.Second).DialContext, TLSHandshakeTimeout: 8 * time.Second, ResponseHeaderTimeout: header, MaxIdleConns: 4, IdleConnTimeout: time.Minute},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func post(ctx context.Context, c *http.Client, target, contentType string, body []byte) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return errors.New("alert: bad address")
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("User-Agent", "vpswatch")
	resp, err := c.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		if errors.Is(err, ErrPrivateAddress) {
			return ErrPrivateAddress
		}
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return errors.New("alert: timed out")
		}
		return errors.New("alert: could not connect")
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("alert: the service answered HTTP %d", resp.StatusCode)
	}
	return nil
}

type telegram struct {
	client                     *http.Client
	apiURL, credential, chatID string
}

func (t telegram) Send(ctx context.Context, m Message, lang string) error {
	form := url.Values{"chat_id": {t.chatID}, "text": {noMentions.Replace(m.Text(lang))}, "disable_web_page_preview": {"true"}}
	return post(ctx, t.client, t.apiURL+"/bot"+t.credential+"/sendMessage", "application/x-www-form-urlencoded", []byte(form.Encode()))
}

type jsonHook struct {
	client *http.Client
	url    string
	field  string
}

var (
	noMentions  = strings.NewReplacer("@", "@\u2060")
	slackEscape = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "@", "@\u2060")
)

func (h jsonHook) Send(ctx context.Context, m Message, lang string) error {
	var body any = m.Payload()
	switch h.field {
	case "content":
		body = map[string]any{"content": noMentions.Replace(m.Text(lang)), "allowed_mentions": map[string]any{"parse": []string{}}}
	case "text":
		body = map[string]string{"text": slackEscape.Replace(m.Text(lang))}
	}
	b, err := json.Marshal(body)
	if err != nil {
		return errors.New("alert: could not encode the message")
	}
	return post(ctx, h.client, h.url, "application/json", b)
}

func NewSender(ch config.Channel, secret, telegramAPI string, client *http.Client) (Sender, error) {
	if err := config.ValidateSecret(ch.Type, secret); err != nil {
		return nil, err
	}
	switch ch.Type {
	case config.ChannelTelegram:
		if ch.ChatID == "" {
			return nil, errors.New("alert: telegram needs a chat id")
		}
		return telegram{client: client, apiURL: strings.TrimSuffix(telegramAPI, "/"), credential: secret, chatID: ch.ChatID}, nil
	case config.ChannelDiscord:
		return jsonHook{client: client, url: secret, field: "content"}, nil
	case config.ChannelSlack:
		return jsonHook{client: client, url: secret, field: "text"}, nil
	}
	return jsonHook{client: client, url: secret}, nil
}
