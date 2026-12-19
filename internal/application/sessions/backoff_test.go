package sessions

import (
	"testing"
	"time"
)

// netError is a transient-looking error for classifier tests.
type netError struct{}

func (netError) Error() string   { return "connection reset" }
func (netError) Timeout() bool   { return false }
func (netError) Temporary() bool { return true }

func TestBackoffDelayGrowthAndCap(t *testing.T) {
	b := BackoffConfig{Base: time.Second, Max: 8 * time.Second, Jitter: 0}

	for attempt, want := range map[int]time.Duration{
		1:  time.Second,
		2:  2 * time.Second,
		3:  4 * time.Second,
		4:  8 * time.Second,
		5:  8 * time.Second,
		60: 8 * time.Second, // no overflow
	} {
		if got := b.Delay(attempt); got != want {
			t.Fatalf("Delay(%d) = %v, want %v", attempt, got, want)
		}
	}
}

func TestBackoffJitterStaysInBounds(t *testing.T) {
	b := BackoffConfig{Base: time.Second, Max: time.Minute, Jitter: 0.5}
	for attempt := 1; attempt <= 6; attempt++ {
		nominal := b.Delay(attempt)
		for i := 0; i < 100; i++ {
			d := b.Delay(attempt)
			if d <= 0 {
				t.Fatalf("Delay(%d) = %v, want positive", attempt, d)
			}
			// Jitter ±50% around the uncapped exponential value.
			if nominal > 0 && (d < nominal/4 || d > nominal*4) {
				t.Fatalf("Delay(%d) = %v far from nominal %v", attempt, d, nominal)
			}
		}
	}
}

func TestBackoffZeroAttemptClampsToOne(t *testing.T) {
	b := BackoffConfig{Base: time.Second, Max: time.Minute}
	if got := b.Delay(0); got != time.Second {
		t.Fatalf("Delay(0) = %v, want %v", got, time.Second)
	}
}
