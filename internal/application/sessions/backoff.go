package sessions

import (
	"math"
	"math/rand/v2"
	"time"
)

// BackoffConfig controls reconnect delays for transient failures.
type BackoffConfig struct {
	Base        time.Duration
	Max         time.Duration
	MaxAttempts int
	// Jitter is the fraction of the delay randomized into [1-Jitter, 1+Jitter].
	Jitter float64
}

// Delay returns the wait before attempt n (1-based), with jitter applied.
func (b BackoffConfig) Delay(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	d := float64(b.Base) * math.Pow(2, float64(attempt-1))
	if d > float64(b.Max) || math.IsInf(d, 0) {
		d = float64(b.Max)
	}
	if b.Jitter > 0 {
		d *= 1 + b.Jitter*(2*rand.Float64()-1)
	}
	if d < float64(b.Base)/2 {
		d = float64(b.Base) / 2
	}
	return time.Duration(d)
}
