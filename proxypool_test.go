package proxypool

import (
	"strings"
	"testing"
	"time"
)

const smart = "http://smart-exoprox:pw123@proxy.smartproxy.net:3120"

func TestStickyFormat(t *testing.T) {
	got := Sticky(smart, "US", 5*time.Minute, "abc123")
	want := "http://smart-exoprox_area-US_life-5_session-abc123:pw123@proxy.smartproxy.net:3120"
	if got != want {
		t.Fatalf("Sticky() = %q, want %q", got, want)
	}
}

func TestStickyIdempotent(t *testing.T) {
	// Re-leasing an already-sticky URL must not stack modifiers.
	once := Sticky(smart, "US", 5*time.Minute, "id1")
	twice := Sticky(once, "US", 10*time.Minute, "id2")
	want := "http://smart-exoprox_area-US_life-10_session-id2:pw123@proxy.smartproxy.net:3120"
	if twice != want {
		t.Fatalf("re-Sticky() = %q, want %q", twice, want)
	}
}

func TestStickyPassthrough(t *testing.T) {
	for _, in := range []string{"", "http://user:pw@10.0.0.1:8080", "not a url ::"} {
		if got := Sticky(in, "US", time.Minute, "x"); got != in {
			t.Errorf("Sticky(%q) = %q, want unchanged", in, got)
		}
	}
}

func TestStickyTTLFloor(t *testing.T) {
	got := Sticky(smart, "US", 10*time.Second, "id") // <1m floors to life-1
	if !strings.Contains(got, "_life-1_") {
		t.Fatalf("sub-minute TTL should floor to life-1, got %q", got)
	}
}

func TestPoolRoundRobinAndRefresh(t *testing.T) {
	p := New(smart, "US", 2, 5*time.Minute)
	clock := time.Unix(0, 0)
	p.now = func() time.Time { return clock }
	n := 0
	p.id = func() string { n++; return "s" + string(rune('0'+n)) }

	a1 := p.Lease() // slot0 → s1
	b1 := p.Lease() // slot1 → s2
	if a1 == b1 {
		t.Fatal("two pool slots leased the same session id")
	}
	if !strings.Contains(a1, "session-s1") || !strings.Contains(b1, "session-s2") {
		t.Fatalf("unexpected ids: %q %q", a1, b1)
	}

	// Within TTL the same slots reuse the same IPs (round-robin returns to slot0).
	if a2 := p.Lease(); a2 != a1 {
		t.Fatalf("within TTL slot0 should reuse %q, got %q", a1, a2)
	}

	// Past TTL the slot rolls to a fresh session id (new IP).
	clock = clock.Add(6 * time.Minute)
	if b2 := p.Lease(); b2 == b1 { // slot1 again, now expired
		t.Fatalf("after TTL slot1 should refresh, still got %q", b2)
	}
}

func TestPoolDefaults(t *testing.T) {
	p := New(smart, "", 0, time.Second) // size<1→1, ttl<1m→1m, area""→US
	if p.Size() != 1 {
		t.Errorf("size floor: got %d want 1", p.Size())
	}
	if p.TTL() != time.Minute {
		t.Errorf("ttl floor: got %v want 1m", p.TTL())
	}
	if !strings.Contains(p.Lease(), "_area-US_") {
		t.Errorf("default area US not applied: %q", p.Lease())
	}
}
