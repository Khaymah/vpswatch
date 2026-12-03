package web

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"sync"
	"time"
)

type digest [sha256.Size]byte

func hashOf(s string) digest { return sha256.Sum256([]byte(s)) }

type grant struct {
	host      string
	launchID  uint64
	remote    bool
	expiresAt time.Time
}

type session struct {
	host      string
	launchID  uint64
	remote    bool
	createdAt time.Time
	lastSeen  time.Time
}

type SessionInfo struct {
	ID        string    `json:"id"`
	Host      string    `json:"host"`
	Remote    bool      `json:"remote"`
	CreatedAt time.Time `json:"created_at"`
	LastSeen  time.Time `json:"last_seen"`
}

type Sessions struct {
	mu         sync.Mutex
	now        func() time.Time
	tokenTTL   time.Duration
	loginTTL   time.Duration
	idle       time.Duration
	remoteIdle time.Duration
	max        time.Duration
	nextID     uint64
	tokens     map[digest]grant
	sessions   map[digest]*session
}

func NewSessions(tokenTTL, idle time.Duration) *Sessions {
	return &Sessions{
		now:        time.Now,
		tokenTTL:   tokenTTL,
		loginTTL:   10 * time.Minute,
		idle:       idle,
		remoteIdle: time.Hour,
		max:        12 * time.Hour,
		tokens:     map[digest]grant{},
		sessions:   map[digest]*session{},
	}
}

func (s *Sessions) WithRemote(loginTTL, remoteIdle, max time.Duration) *Sessions {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loginTTL, s.remoteIdle, s.max = loginTTL, remoteIdle, max
	return s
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
	s.tokens[hashOf(token)] = grant{host: host, launchID: s.nextID, expiresAt: s.now().Add(s.tokenTTL)}
	return token, s.nextID
}

func (s *Sessions) MintLogin(host string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gcLocked()
	token := randomHex(16)
	s.tokens[hashOf(token)] = grant{host: host, remote: true, expiresAt: s.now().Add(s.loginTTL)}
	return token
}

func (s *Sessions) Exchange(token, host string, remote bool) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := hashOf(token)
	g, ok := s.tokens[key]
	if !ok {
		return "", false
	}
	delete(s.tokens, key)
	if s.now().After(g.expiresAt) || g.host != host || g.remote != remote {
		return "", false
	}
	sid := randomHex(32)
	now := s.now()
	s.sessions[hashOf(sid)] = &session{host: host, launchID: g.launchID, remote: remote, createdAt: now, lastSeen: now}
	return sid, true
}

func (s *Sessions) idleFor(ss *session) time.Duration {
	if ss.remote {
		return s.remoteIdle
	}
	return s.idle
}

func (s *Sessions) expired(ss *session, now time.Time) bool {
	return now.Sub(ss.lastSeen) > s.idleFor(ss) || now.Sub(ss.createdAt) > s.max
}

func (s *Sessions) Valid(sid, host string, remote bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := hashOf(sid)
	ss, ok := s.sessions[key]
	if !ok {
		return false
	}
	now := s.now()
	if s.expired(ss, now) {
		delete(s.sessions, key)
		return false
	}
	if ss.host != host || ss.remote != remote {
		return false
	}
	ss.lastSeen = now
	return true
}

func (s *Sessions) Info(sid string) (SessionInfo, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := hashOf(sid)
	ss, ok := s.sessions[key]
	if !ok {
		return SessionInfo{}, false
	}
	return SessionInfo{ID: hex.EncodeToString(key[:4]), Host: ss.host, Remote: ss.remote, CreatedAt: ss.createdAt, LastSeen: ss.lastSeen}, true
}

func (s *Sessions) Revoke(launchID uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, g := range s.tokens {
		if g.launchID == launchID && !g.remote {
			delete(s.tokens, k)
		}
	}
	for k, ss := range s.sessions {
		if ss.launchID == launchID && !ss.remote {
			delete(s.sessions, k)
		}
	}
}

func (s *Sessions) RevokeAll() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := len(s.sessions)
	s.tokens = map[digest]grant{}
	s.sessions = map[digest]*session{}
	return n
}

func (s *Sessions) List() []SessionInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gcLocked()
	out := make([]SessionInfo, 0, len(s.sessions))
	for k, ss := range s.sessions {
		out = append(out, SessionInfo{ID: hex.EncodeToString(k[:4]), Host: ss.host, Remote: ss.remote, CreatedAt: ss.createdAt, LastSeen: ss.lastSeen})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out
}

func (s *Sessions) gcLocked() {
	now := s.now()
	for k, g := range s.tokens {
		if now.After(g.expiresAt) {
			delete(s.tokens, k)
		}
	}
	for k, ss := range s.sessions {
		if s.expired(ss, now) {
			delete(s.sessions, k)
		}
	}
}
