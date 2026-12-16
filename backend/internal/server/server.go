package server

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

const protocol = 1

type Message struct {
	Version   int             `json:"version"`
	Type      string          `json:"type"`
	RequestID string          `json:"requestId,omitempty"`
	SessionID string          `json:"sessionId,omitempty"`
	Payload   json.RawMessage `json:"payload,omitempty"`
}
type Client struct {
	id, name, category, ip string
	conn                   *websocket.Conn
	out                    chan Message
	done                   chan struct{}
	once                   sync.Once
	session                string
	windowStart            time.Time
	messages               int
	failedPairings         int
}
type Pairing struct {
	owner       string
	token, code string
	expires     time.Time
	pending     string
	attempts    int
}
type Session struct {
	a, b    string
	touched time.Time
}
type Server struct {
	mu             sync.RWMutex
	clients        map[string]*Client
	tokens         map[string]*Pairing
	codes          map[string]*Pairing
	sessions       map[string]*Session
	attempts       map[string][]time.Time
	allowed        map[string]bool
	maxConnections int
	pairingTTL     time.Duration
	sessionIdle    time.Duration
	upgrader       websocket.Upgrader
}

func New() *Server {
	s := &Server{clients: map[string]*Client{}, tokens: map[string]*Pairing{}, codes: map[string]*Pairing{}, sessions: map[string]*Session{}, attempts: map[string][]time.Time{}, allowed: map[string]bool{}}
	for _, o := range strings.Split(os.Getenv("ALLOWED_ORIGINS"), ",") {
		if o = strings.TrimSpace(o); o != "" {
			s.allowed[o] = true
		}
	}
	s.maxConnections = envInt("MAX_CONNECTIONS", 1000)
	s.pairingTTL = envDuration("PAIRING_TTL", 5*time.Minute)
	s.sessionIdle = envDuration("SESSION_IDLE_TIMEOUT", 15*time.Minute)
	s.upgrader = websocket.Upgrader{CheckOrigin: func(r *http.Request) bool {
		origin := r.Header.Get("Origin")
		if len(s.allowed) > 0 {
			return s.allowed[origin]
		}
		return origin == "http://localhost:5173" || origin == "http://127.0.0.1:5173" || origin == "http://localhost:8080" || origin == "http://127.0.0.1:8080"
	}}
	return s
}
func envInt(k string, d int) int {
	v, e := strconv.Atoi(os.Getenv(k))
	if e != nil || v <= 0 {
		return d
	}
	return v
}
func envDuration(k string, d time.Duration) time.Duration {
	v, e := time.ParseDuration(os.Getenv(k))
	if e != nil || v <= 0 {
		return d
	}
	return v
}
func random(n int) string {
	b := make([]byte, n)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
func code() string {
	b := make([]byte, 4)
	for {
		if _, e := rand.Read(b); e != nil {
			panic(e)
		}
		v := uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
		if v < 4294000000 {
			return fmt.Sprintf("%06d", v%1000000)
		}
	}
}
func (s *Server) Routes() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })
	m.HandleFunc("/readyz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ready")) })
	m.HandleFunc("/ws", s.ws)
	return m
}
func (s *Server) Cleanup(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.mu.Lock()
			now := time.Now()
			var expired []struct {
				client  *Client
				session string
			}
			for k, p := range s.tokens {
				if now.After(p.expires) || s.clients[p.owner] == nil {
					delete(s.tokens, k)
					delete(s.codes, p.code)
				}
			}
			for id, se := range s.sessions {
				if now.Sub(se.touched) > s.sessionIdle || s.clients[se.a] == nil || s.clients[se.b] == nil {
					for _, peerID := range []string{se.a, se.b} {
						if peer := s.clients[peerID]; peer != nil {
							peer.session = ""
							expired = append(expired, struct {
								client  *Client
								session string
							}{peer, id})
						}
					}
					delete(s.sessions, id)
				}
			}
			for ip, ts := range s.attempts {
				fresh := ts[:0]
				for _, v := range ts {
					if now.Sub(v) < time.Minute {
						fresh = append(fresh, v)
					}
				}
				if len(fresh) == 0 {
					delete(s.attempts, ip)
				} else {
					s.attempts[ip] = fresh
				}
			}
			s.mu.Unlock()
			for _, v := range expired {
				s.reply(v.client, "peer_disconnected", "", v.session, nil)
			}
		}
	}
}
func (s *Server) ws(w http.ResponseWriter, r *http.Request) {
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	s.mu.Lock()
	if len(s.clients) >= s.maxConnections {
		s.mu.Unlock()
		http.Error(w, "capacity reached", http.StatusServiceUnavailable)
		return
	}
	ipCount := 0
	for _, existing := range s.clients {
		if existing.ip == ip {
			ipCount++
		}
	}
	if ipCount >= 20 {
		s.mu.Unlock()
		http.Error(w, "connection limit reached", http.StatusTooManyRequests)
		return
	}
	s.mu.Unlock()
	c, e := s.upgrader.Upgrade(w, r, nil)
	if e != nil {
		return
	}
	max := envInt("MAX_MESSAGE_SIZE", 65536)
	c.SetReadLimit(int64(max))
	cl := &Client{id: random(16), ip: ip, conn: c, out: make(chan Message, 32), done: make(chan struct{})}
	s.mu.Lock()
	s.clients[cl.id] = cl
	s.mu.Unlock()
	go s.writeLoop(cl)
	s.readLoop(cl)
}
func (s *Server) writeLoop(c *Client) {
	tick := time.NewTicker(25 * time.Second)
	defer tick.Stop()
	defer c.conn.Close()
	for {
		select {
		case <-c.done:
			return
		case m := <-c.out:
			c.conn.SetWriteDeadline(time.Now().Add(8 * time.Second))
			if e := c.conn.WriteJSON(m); e != nil {
				s.remove(c)
				return
			}
		case <-tick.C:
			c.conn.SetWriteDeadline(time.Now().Add(8 * time.Second))
			if e := c.conn.WriteMessage(websocket.PingMessage, nil); e != nil {
				s.remove(c)
				return
			}
		}
	}
}
func (s *Server) readLoop(c *Client) {
	defer s.remove(c)
	c.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	c.conn.SetPongHandler(func(string) error { c.conn.SetReadDeadline(time.Now().Add(60 * time.Second)); return nil })
	for {
		var m Message
		if e := c.conn.ReadJSON(&m); e != nil {
			return
		}
		c.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		if time.Since(c.windowStart) >= time.Minute {
			c.windowStart = time.Now()
			c.messages = 0
		}
		c.messages++
		if c.messages > 120 {
			s.err(c, m.RequestID, "rate_limited")
			return
		}
		if m.Version != protocol || len(m.Type) > 40 || len(m.RequestID) > 100 {
			s.err(c, m.RequestID, "invalid_message")
			continue
		}
		if e := s.handle(c, m); e != nil {
			s.err(c, m.RequestID, e.Error())
		}
	}
}
func (s *Server) send(c *Client, m Message) {
	m.Version = protocol
	select {
	case c.out <- m:
	default:
		s.remove(c)
	}
}
func payload(v any) json.RawMessage { b, _ := json.Marshal(v); return b }
func (s *Server) reply(c *Client, typ, req, sid string, v any) {
	s.send(c, Message{Type: typ, RequestID: req, SessionID: sid, Payload: payload(v)})
}
func (s *Server) err(c *Client, req, reason string) {
	s.reply(c, "error", req, "", map[string]string{"reason": reason})
}
func (s *Server) get(id string) *Client { s.mu.RLock(); defer s.mu.RUnlock(); return s.clients[id] }
func (s *Server) remove(c *Client) {
	c.once.Do(func() {
		close(c.done)
		s.mu.Lock()
		delete(s.clients, c.id)
		var peer *Client
		sid := c.session
		if se := s.sessions[sid]; se != nil {
			other := se.a
			if other == c.id {
				other = se.b
			}
			peer = s.clients[other]
			if peer != nil {
				peer.session = ""
			}
			delete(s.sessions, sid)
		}
		for k, p := range s.tokens {
			if p.owner == c.id || p.pending == c.id {
				delete(s.tokens, k)
				delete(s.codes, p.code)
			}
		}
		s.mu.Unlock()
		if peer != nil {
			s.reply(peer, "peer_disconnected", "", sid, nil)
		}
		c.conn.Close()
	})
}
func (s *Server) limited(ip string) bool {
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	ts := s.attempts[ip]
	fresh := make([]time.Time, 0, len(ts)+1)
	for _, v := range ts {
		if now.Sub(v) < time.Minute {
			fresh = append(fresh, v)
		}
	}
	fresh = append(fresh, now)
	s.attempts[ip] = fresh
	return len(fresh) > 12
}
func (s *Server) handle(c *Client, m Message) error {
	switch m.Type {
	case "register_device":
		var p struct{ Name, Category string }
		if json.Unmarshal(m.Payload, &p) != nil {
			return errors.New("invalid_payload")
		}
		p.Name = strings.TrimSpace(p.Name)
		if len(p.Name) < 1 || len(p.Name) > 60 || len(p.Category) > 24 || strings.ContainsAny(p.Name, "\r\n\t") {
			return errors.New("invalid_device")
		}
		s.mu.Lock()
		c.name = p.Name
		c.category = p.Category
		s.mu.Unlock()
		s.reply(c, "device_registered", m.RequestID, "", map[string]string{"deviceId": c.id})
		return nil
	case "create_pairing":
		s.mu.Lock()
		if c.name == "" {
			s.mu.Unlock()
			return errors.New("register_first")
		}
		if c.session != "" {
			s.mu.Unlock()
			return errors.New("already_connected")
		}
		for k, p := range s.tokens {
			if p.owner == c.id {
				delete(s.tokens, k)
				delete(s.codes, p.code)
			}
		}
		if len(s.tokens) >= s.maxConnections {
			s.mu.Unlock()
			return errors.New("pairing_capacity")
		}
		p := &Pairing{owner: c.id, token: random(24), expires: time.Now().Add(s.pairingTTL)}
		for {
			p.code = code()
			if s.codes[p.code] == nil {
				break
			}
		}
		s.tokens[p.token] = p
		s.codes[p.code] = p
		s.mu.Unlock()
		s.reply(c, "pairing_created", m.RequestID, "", map[string]any{"token": p.token, "code": p.code, "expiresAt": p.expires.UnixMilli()})
		return nil
	case "join_pairing":
		if s.limited(c.ip) {
			return errors.New("rate_limited")
		}
		var p struct{ Token, Code string }
		if json.Unmarshal(m.Payload, &p) != nil {
			return errors.New("invalid_payload")
		}
		s.mu.Lock()
		if c.name == "" {
			s.mu.Unlock()
			return errors.New("register_first")
		}
		if c.failedPairings >= 5 {
			s.mu.Unlock()
			return errors.New("rate_limited")
		}
		pair := s.tokens[p.Token]
		if p.Token == "" {
			pair = s.codes[p.Code]
		}
		if pair == nil || time.Now().After(pair.expires) || pair.attempts >= 5 || pair.owner == c.id || pair.pending != "" || c.session != "" {
			c.failedPairings++
			s.mu.Unlock()
			return errors.New("pairing_unavailable")
		}
		pair.attempts++
		pair.pending = c.id
		owner := s.clients[pair.owner]
		var ownerName, ownerCategory string
		if owner != nil {
			ownerName, ownerCategory = owner.name, owner.category
		}
		name, category := c.name, c.category
		s.mu.Unlock()
		if owner == nil {
			return errors.New("pairing_unavailable")
		}
		s.reply(owner, "pairing_request", "", "", map[string]string{"deviceId": c.id, "name": name, "category": category})
		s.reply(c, "pairing_pending", m.RequestID, "", map[string]string{"name": ownerName, "category": ownerCategory})
		return nil
	case "pairing_accept", "pairing_reject":
		var p struct {
			DeviceID string `json:"deviceId"`
		}
		if json.Unmarshal(m.Payload, &p) != nil {
			return errors.New("invalid_payload")
		}
		s.mu.Lock()
		var pair *Pairing
		for _, v := range s.tokens {
			if v.owner == c.id && v.pending == p.DeviceID {
				pair = v
				break
			}
		}
		if pair == nil {
			s.mu.Unlock()
			return errors.New("request_unavailable")
		}
		peer := s.clients[p.DeviceID]
		delete(s.tokens, pair.token)
		delete(s.codes, pair.code)
		if m.Type == "pairing_reject" {
			s.mu.Unlock()
			if peer != nil {
				s.reply(peer, "pairing_rejected", "", "", nil)
			}
			return nil
		}
		if peer == nil {
			s.mu.Unlock()
			return errors.New("peer_disconnected")
		}
		sid := random(18)
		s.sessions[sid] = &Session{a: c.id, b: peer.id, touched: time.Now()}
		c.session = sid
		peer.session = sid
		peerName, peerCategory, ownerName, ownerCategory := peer.name, peer.category, c.name, c.category
		s.mu.Unlock()
		s.reply(c, "peer_connected", "", sid, map[string]any{"name": peerName, "category": peerCategory, "polite": false})
		s.reply(peer, "peer_connected", "", sid, map[string]any{"name": ownerName, "category": ownerCategory, "polite": true})
		return nil
	case "webrtc_offer", "webrtc_answer", "ice_candidate":
		if len(m.Payload) == 0 || len(m.Payload) > 48000 {
			return errors.New("invalid_payload")
		}
		s.mu.Lock()
		se := s.sessions[m.SessionID]
		if se == nil || c.session != m.SessionID || (se.a != c.id && se.b != c.id) {
			s.mu.Unlock()
			return errors.New("unauthorized_session")
		}
		other := se.a
		if other == c.id {
			other = se.b
		}
		peer := s.clients[other]
		se.touched = time.Now()
		s.mu.Unlock()
		if peer == nil {
			return errors.New("peer_disconnected")
		}
		s.send(peer, Message{Version: protocol, Type: m.Type, SessionID: m.SessionID, Payload: m.Payload})
		return nil
	case "heartbeat":
		s.mu.Lock()
		if se := s.sessions[c.session]; se != nil {
			se.touched = time.Now()
		}
		s.mu.Unlock()
		s.reply(c, "heartbeat_ack", m.RequestID, "", nil)
		return nil
	case "disconnect":
		s.remove(c)
		return nil
	default:
		return errors.New("unsupported_type")
	}
}
func Run(ctx context.Context) error {
	s := New()
	go s.Cleanup(ctx)
	srv := &http.Server{Addr: ":" + defaultEnv("PORT", "8080"), Handler: s.Routes(), ReadHeaderTimeout: 5 * time.Second}
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		s.mu.RLock()
		clients := make([]*Client, 0, len(s.clients))
		for _, c := range s.clients {
			clients = append(clients, c)
		}
		s.mu.RUnlock()
		for _, c := range clients {
			s.remove(c)
		}
		shut, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		srv.Shutdown(shut)
	}()
	slog.Info("server listening", "addr", srv.Addr)
	e := srv.ListenAndServe()
	if errors.Is(e, http.ErrServerClosed) {
		<-shutdownDone
		return nil
	}
	return e
}
func defaultEnv(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
