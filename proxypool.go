// Package proxypool manages long-living sticky Smartproxy sessions as a shared,
// high-level resource. Create one Pool from the base proxy URL at startup and
// inject a Lease() wherever a scrape needs a proxy, so no caller ever rides the
// raw rotating endpoint — rotating exit IPs are what get re-challenged per
// request by Copart's Incapsula (and KBB, etc.). Each session holds one exit IP
// for its TTL, then draws a fresh one.
package proxypool

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"
)

// DefaultArea is the Smartproxy exit area used when none is given.
const DefaultArea = "US"

// Sticky upgrades a base Smartproxy URL into a sticky-session URL that holds a
// single exit IP for ttl (the session id pins the IP; same id → same IP until
// the session's life elapses). Any session/life/area modifiers already on the
// username are stripped first, then re-applied. Non-Smartproxy URLs (or ones
// without credentials) are returned unchanged, so this is safe to call on any
// proxy string — including an empty one.
func Sticky(base, area string, ttl time.Duration, sessionID string) string {
	if base == "" {
		return base
	}
	u, err := url.Parse(base)
	if err != nil || u.User == nil || !strings.Contains(u.Host, "smartproxy") {
		return base
	}
	if area == "" {
		area = DefaultArea
	}
	lifeMin := int(ttl / time.Minute)
	if lifeMin < 1 {
		lifeMin = 1
	}
	user := u.User.Username()
	pw, _ := u.User.Password()
	// Strip modifiers we manage so re-leasing is idempotent.
	for _, m := range []string{"_session-", "_life-", "_area-"} {
		if i := strings.Index(user, m); i >= 0 {
			user = user[:i]
		}
	}
	user = fmt.Sprintf("%s_area-%s_life-%d_session-%s", user, area, lifeMin, sessionID)
	u.User = url.UserPassword(user, pw)
	return u.String()
}

// Pool hands out a fixed set of sticky sessions round-robin, refreshing a
// session's exit IP only when its TTL has elapsed. So `size` long-living IPs are
// kept warm and shared across whatever borrows them. A Pool is safe for
// concurrent use.
type Pool struct {
	base string
	area string
	ttl  time.Duration

	mu    sync.Mutex
	slots []*session
	next  int

	now func() time.Time // injectable clock (tests)
	id  func() string     // injectable id source (tests)
}

type session struct {
	id      string
	expires time.Time
}

// New builds a Pool of `size` sticky sessions over base (a Smartproxy URL with
// creds), each holding its IP for ttl. size<1 is treated as 1; ttl<1m as 1m.
// A non-Smartproxy base still works — Lease() just returns it unchanged.
func New(base, area string, size int, ttl time.Duration) *Pool {
	if size < 1 {
		size = 1
	}
	if ttl < time.Minute {
		ttl = time.Minute
	}
	if area == "" {
		area = DefaultArea
	}
	p := &Pool{
		base:  base,
		area:  area,
		ttl:   ttl,
		slots: make([]*session, size),
		now:   time.Now,
		id:    randID,
	}
	for i := range p.slots {
		p.slots[i] = &session{}
	}
	return p
}

// Lease returns a ready-to-inject sticky proxy URL. It round-robins across the
// pool; a slot whose IP has aged past the TTL is rolled to a fresh session id
// (new exit IP) before being handed out.
func (p *Pool) Lease() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.slots[p.next]
	p.next = (p.next + 1) % len(p.slots)
	if s.id == "" || !p.now().Before(s.expires) {
		s.id = p.id()
		s.expires = p.now().Add(p.ttl)
	}
	return Sticky(p.base, p.area, p.ttl, s.id)
}

// Size reports the number of sessions the pool maintains.
func (p *Pool) Size() int { return len(p.slots) }

// TTL reports each session's IP-hold duration.
func (p *Pool) TTL() time.Duration { return p.ttl }

func randID() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		// rand should never fail; fall back to a time-derived id so we never panic.
		return fmt.Sprintf("t%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}
