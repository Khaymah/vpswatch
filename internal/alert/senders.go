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
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"

	"github.com/Khaymah/vpswatch/internal/config"
)

type Sender interface {
	Send(ctx context.Context, m Message, lang string) error
}

var ErrPrivateAddress = errors.New("alert: the address is not on the public internet")

var cgnat = netip.MustParsePrefix("100.64.0.0/10")

func publicAddr(address string) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return ErrPrivateAddress
	}
	ip := ap.Addr().Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || cgnat.Contains(ip) {
		return ErrPrivateAddress
	}
	return nil
}

func PublicClient() *http.Client {
	d := &net.Dialer{Timeout: 8 * time.Second, Control: func(_, address string, _ syscall.RawConn) error { return publicAddr(address) }}
	return &http.Client{
		Timeout:       12 * time.Second,
		Transport:     &http.Transport{Proxy: nil, DialContext: d.DialContext, TLSHandshakeTimeout: 8 * time.Second, ResponseHeaderTimeout: 10 * time.Second, MaxIdleConns: 4, IdleConnTimeout: time.Minute},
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
	form := url.Values{"chat_id": {t.chatID}, "text": {m.Text(lang)}, "disable_web_page_preview": {"true"}}
	return post(ctx, t.client, t.apiURL+"/bot"+t.credential+"/sendMessage", "application/x-www-form-urlencoded", []byte(form.Encode()))
}

type jsonHook struct {
	client *http.Client
	url    string
	field  string
}

func (h jsonHook) Send(ctx context.Context, m Message, lang string) error {
	var body any = m.Payload()
	if h.field != "" {
		body = map[string]string{h.field: m.Text(lang)}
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
