package server

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"
)

func testClient(id string) *Client {
	return &Client{id: id, name: id, category: "Computer", ip: id, out: make(chan Message, 32), done: make(chan struct{})}
}
func msg(t string, p any) Message { return Message{Version: 1, Type: t, Payload: payload(p)} }
func TestPairingSingleUseAndAuthorization(t *testing.T) {
	s := New()
	a, b, c := testClient("a"), testClient("b"), testClient("c")
	s.clients[a.id] = a
	s.clients[b.id] = b
	s.clients[c.id] = c
	if err := s.handle(a, msg("create_pairing", nil)); err != nil {
		t.Fatal(err)
	}
	created := <-a.out
	var p struct{ Token, Code string }
	json.Unmarshal(created.Payload, &p)
	if len(p.Token) < 22 || len(p.Code) != 6 {
		t.Fatal("weak pairing credential")
	}
	if err := s.handle(b, msg("join_pairing", map[string]string{"token": p.Token})); err != nil {
		t.Fatal(err)
	}
	<-a.out
	<-b.out
	if err := s.handle(a, msg("pairing_accept", map[string]string{"deviceId": b.id})); err != nil {
		t.Fatal(err)
	}
	if err := s.handle(c, msg("join_pairing", map[string]string{"token": p.Token})); err == nil {
		t.Fatal("token reused")
	}
	if err := s.handle(c, Message{Version: 1, Type: "webrtc_offer", SessionID: a.session, Payload: payload(map[string]string{"sdp": "bad"})}); err == nil {
		t.Fatal("unauthorized signaling")
	}
}
func TestPairingExpiryAndRateLimit(t *testing.T) {
	s := New()
	a, b := testClient("a"), testClient("b")
	s.clients[a.id] = a
	s.clients[b.id] = b
	s.handle(a, msg("create_pairing", nil))
	var p struct{ Token string }
	json.Unmarshal((<-a.out).Payload, &p)
	s.tokens[p.Token].expires = time.Now().Add(-time.Second)
	if err := s.handle(b, msg("join_pairing", map[string]string{"token": p.Token})); err == nil {
		t.Fatal("expired pairing accepted")
	}
	for i := 0; i < 12; i++ {
		s.limited("ip")
	}
	if !s.limited("ip") {
		t.Fatal("rate limit missing")
	}
}

func TestFailedPairingLimit(t *testing.T) {
	s := New()
	c := testClient("joiner")
	s.clients[c.id] = c
	for i := 0; i < 5; i++ {
		if err := s.handle(c, msg("join_pairing", map[string]string{"code": "000000"})); err == nil {
			t.Fatal("invalid code accepted")
		}
	}
	if err := s.handle(c, msg("join_pairing", map[string]string{"code": "000000"})); err == nil || err.Error() != "rate_limited" {
		t.Fatalf("expected connection limit, got %v", err)
	}
}
func TestConcurrentPairingCodes(t *testing.T) {
	s := New()
	const n = 100
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			c := testClient(strings.Repeat("x", i+1))
			s.mu.Lock()
			s.clients[c.id] = c
			s.mu.Unlock()
			if err := s.handle(c, msg("create_pairing", nil)); err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	if len(s.codes) != n || len(s.tokens) != n {
		t.Fatalf("expected %d unique pairings, got %d", n, len(s.codes))
	}
}
