package events

import (
	"testing"
	"time"
)

func TestDeduperDetectsDuplicates(t *testing.T) {
	d := NewDeduper(10, time.Minute)
	if d.Seen("a") {
		t.Fatal("first sight reported as duplicate")
	}
	if !d.Seen("a") {
		t.Fatal("second sight not reported as duplicate")
	}
	if d.Seen("b") {
		t.Fatal("distinct key reported as duplicate")
	}
	if d.Seen("") {
		t.Fatal("empty key must never dedupe")
	}
}

func TestDeduperTTLExpiry(t *testing.T) {
	now := time.Unix(1000, 0)
	d := NewDeduper(10, time.Minute)
	d.now = func() time.Time { return now }

	d.Seen("k")
	now = now.Add(30 * time.Second)
	if !d.Seen("k") {
		t.Fatal("key should still dedupe within TTL")
	}
	now = now.Add(2 * time.Minute)
	if d.Seen("k") {
		t.Fatal("expired key must be treated as new")
	}
	// The re-sighting refreshes the entry.
	if !d.Seen("k") {
		t.Fatal("refreshed key should dedupe again")
	}
}

func TestDeduperHardCap(t *testing.T) {
	d := NewDeduper(2, time.Hour)
	for _, k := range []string{"a", "b", "c", "d", "e"} {
		d.Seen(k)
	}
	if got := d.Len(); got > 2 {
		t.Fatalf("Len = %d, want <= 2", got)
	}
	if !d.Seen("e") {
		t.Fatal("newest key evicted")
	}
	if d.Seen("a") {
		t.Fatal("oldest key should have been evicted")
	}
}
