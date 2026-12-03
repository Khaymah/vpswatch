package web

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"sync"
	"time"
)

type launchToken struct {
	host      string
	launchID  uint64
	expiresAt time.Time
}

type session struct {
	host     string
	launchID uint64
	lastSeen time.Time
}

type Sessions struct {
	mu       sync.Mutex
	now      func() time.Time
	tokenTTL time.Duration
	idle     time.Duration
	nextID   uint64
	tokens   map[string]launchToken
	sessions map[string]*session
}

func NewSessions(tokenTTL, idle time.Duration) *Sessions {
	return &Sessions{
		now:      time.Now,
		tokenTTL: tokenTTL,
		idle:     idle,
		tokens:   map[string]launchToken{},
		sessions: map[string]*session{},
	}
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func (s *Sessions) Mint(host string) (token string, launchID uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gcLocked()
	s.nextID++
	token = randomHex(16)
	s.tokens[token] = launchToken{host: host, launchID: s.nextID, expiresAt: s.now().Add(s.tokenTTL)}
	return token, s.nextID
}

func (s *Sessions) Exchange(token, host string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var match string
	for t := range s.tokens {
		if subtle.ConstantTimeCompare([]byte(t), []byte(token)) == 1 {
			match = t
		}
	}
	if match == "" {
		return "", false
	}
	lt := s.tokens[match]
	delete(s.tokens, match)
	if s.now().After(lt.expiresAt) || lt.host != host {
		return "", false
	}
	sid := randomHex(32)
	s.sessions[sid] = &session{host: host, launchID: lt.launchID, lastSeen: s.now()}
	return sid, true
}

func (s *Sessions) Valid(sid, host string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	ss, ok := s.sessions[sid]
	if !ok {
		return false
	}
	if s.now().Sub(ss.lastSeen) > s.idle {
		delete(s.sessions, sid)
		return false
	}
	if ss.host != host {
		return false
	}
	ss.lastSeen = s.now()
	return true
}

func (s *Sessions) Revoke(launchID uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for t, lt := range s.tokens {
		if lt.launchID == launchID {
			delete(s.tokens, t)
		}
	}
	for sid, ss := range s.sessions {
		if ss.launchID == launchID {
			delete(s.sessions, sid)
		}
	}
}

func (s *Sessions) gcLocked() {
	now := s.now()
	for t, lt := range s.tokens {
		if now.After(lt.expiresAt) {
			delete(s.tokens, t)
		}
	}
	for sid, ss := range s.sessions {
		if now.Sub(ss.lastSeen) > s.idle {
			delete(s.sessions, sid)
		}
	}
}
