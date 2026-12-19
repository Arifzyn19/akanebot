// Package messaging implements validated, rate-limited outbound WhatsApp messages.
package messaging

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"github.com/akane-bot/akane/internal/whatsapp"
)

var (
	ErrInvalidChat  = errors.New("invalid chat")
	ErrInvalidText  = errors.New("invalid text")
	ErrInvalidMedia = errors.New("invalid media")
	ErrMediaTooBig  = errors.New("media too large")
	ErrMIME         = errors.New("unsupported media MIME type")
	ErrSendFailed   = errors.New("send failed")
)

// Sender is the outbound transport; whatsapp.Client satisfies it.
type Sender interface {
	SendText(ctx context.Context, chat, text string) (whatsapp.SendResult, error)
	SendMedia(ctx context.Context, chat string, media whatsapp.Media) (whatsapp.SendResult, error)
}

// Source resolves a live sender per session (multi-session deployments).
type Source interface {
	Sender(sessionID string) (Sender, bool)
}

// Result is the API-safe outcome of an accepted send.
type Result struct {
	MessageID string
	SentAt    time.Time
}

// Config tunes per-session limits and retry behavior.
type Config struct {
	// Rate is sustained sends per second per session; Burst is the token bucket size.
	Rate          float64
	Burst         int
	MaxConcurrent int
	MaxAttempts   int
	RetryBase     time.Duration
	RetryMax      time.Duration

	IdempotencyTTL time.Duration
	IdempotencyMax int

	Limits MediaLimits

	// sleep is swapped in tests.
	sleep func(ctx context.Context, d time.Duration) error
}

func DefaultConfig() Config {
	return Config{
		Rate:           5,
		Burst:          5,
		MaxConcurrent:  2,
		MaxAttempts:    3,
		RetryBase:      500 * time.Millisecond,
		RetryMax:       10 * time.Second,
		IdempotencyTTL: 10 * time.Minute,
		IdempotencyMax: 1024,
		Limits:         DefaultMediaLimits(),
		sleep:          sleepCtx,
	}
}

func (c Config) withDefaults() Config {
	d := DefaultConfig()
	if c.Rate <= 0 {
		c.Rate = d.Rate
	}
	if c.Burst <= 0 {
		c.Burst = d.Burst
	}
	if c.MaxConcurrent <= 0 {
		c.MaxConcurrent = d.MaxConcurrent
	}
	if c.MaxAttempts <= 0 {
		c.MaxAttempts = d.MaxAttempts
	}
	if c.RetryBase <= 0 {
		c.RetryBase = d.RetryBase
	}
	if c.RetryMax <= 0 {
		c.RetryMax = d.RetryMax
	}
	if c.IdempotencyTTL <= 0 {
		c.IdempotencyTTL = d.IdempotencyTTL
	}
	if c.IdempotencyMax <= 0 {
		c.IdempotencyMax = d.IdempotencyMax
	}
	if len(c.Limits.MaxBytes) == 0 {
		c.Limits = d.Limits
	}
	if c.sleep == nil {
		c.sleep = sleepCtx
	}
	return c
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Service is safe for concurrent use.
type Service struct {
	sender Sender
	src    Source
	log    *slog.Logger
	cfg    Config

	mu       sync.Mutex
	sessions map[string]*sessionLimit
	idem     *idempotency
}

func New(sender Sender, cfg Config, log *slog.Logger) *Service {
	if log == nil {
		log = slog.Default()
	}
	cfg = cfg.withDefaults()
	return &Service{
		sender:   sender,
		log:      log,
		cfg:      cfg,
		sessions: make(map[string]*sessionLimit),
		idem:     newIdempotency(cfg.IdempotencyMax, cfg.IdempotencyTTL),
	}
}

// NewMulti returns a Service that resolves its sender per session.
func NewMulti(src Source, cfg Config, log *slog.Logger) *Service {
	s := New(nil, cfg, log)
	s.src = src
	return s
}

// senderFor returns the transport for a session.
func (s *Service) senderFor(sessionID string) (Sender, error) {
	if s.src != nil {
		if snd, ok := s.src.Sender(sessionID); ok {
			return snd, nil
		}
		return nil, fmt.Errorf("%w: session %s is not available", ErrSendFailed, sessionID)
	}
	if s.sender == nil {
		return nil, fmt.Errorf("%w: no sender configured", ErrSendFailed)
	}
	return s.sender, nil
}

// SendText validates and sends text. idemKey may be empty (no dedupe).
func (s *Service) SendText(ctx context.Context, sessionID, chat, text, idemKey string) (Result, error) {
	if chat == "" {
		return Result{}, fmt.Errorf("%w: empty chat", ErrInvalidChat)
	}
	if text == "" {
		return Result{}, fmt.Errorf("%w: empty text", ErrInvalidText)
	}
	sender, err := s.senderFor(sessionID)
	if err != nil {
		return Result{}, err
	}

	send := func(ctx context.Context) (Result, error) {
		return s.retry(ctx, sessionID, func(ctx context.Context) (Result, error) {
			res, err := sender.SendText(ctx, chat, text)
			return toResult(res), err
		})
	}
	if idemKey == "" {
		return send(ctx)
	}
	return s.idem.do(ctx, idemKey, send)
}

// QuotedSender is the optional transport capability behind SendTextQuoted.
type QuotedSender interface {
	SendTextQuoted(ctx context.Context, chat, text string, quote whatsapp.Quote) (whatsapp.SendResult, error)
}

// SendTextQuoted sends text quoting an earlier message when the transport
// supports it; otherwise it falls back to a plain send so replies never fail
// just because quoting is unavailable.
func (s *Service) SendTextQuoted(ctx context.Context, sessionID, chat, text string, quote whatsapp.Quote) (Result, error) {
	if chat == "" {
		return Result{}, fmt.Errorf("%w: empty chat", ErrInvalidChat)
	}
	if text == "" {
		return Result{}, fmt.Errorf("%w: empty text", ErrInvalidText)
	}
	sender, err := s.senderFor(sessionID)
	if err != nil {
		return Result{}, err
	}
	qs, ok := sender.(QuotedSender)
	if !ok || quote.ID == "" {
		return s.SendText(ctx, sessionID, chat, text, "")
	}
	return s.retry(ctx, sessionID, func(ctx context.Context) (Result, error) {
		res, err := qs.SendTextQuoted(ctx, chat, text, quote)
		return toResult(res), err
	})
}

// SendMedia validates the payload against the media policy, then sends it.
func (s *Service) SendMedia(ctx context.Context, sessionID, chat string, media whatsapp.Media, idemKey string) (Result, error) {
	if chat == "" {
		return Result{}, fmt.Errorf("%w: empty chat", ErrInvalidChat)
	}
	if err := s.cfg.Limits.Validate(media); err != nil {
		return Result{}, err
	}
	sender, err := s.senderFor(sessionID)
	if err != nil {
		return Result{}, err
	}

	send := func(ctx context.Context) (Result, error) {
		return s.retry(ctx, sessionID, func(ctx context.Context) (Result, error) {
			res, err := sender.SendMedia(ctx, chat, media)
			return toResult(res), err
		})
	}
	if idemKey == "" {
		return send(ctx)
	}
	return s.idem.do(ctx, idemKey, send)
}

func toResult(res whatsapp.SendResult) Result {
	return Result{MessageID: res.ID, SentAt: res.Timestamp}
}

// retry runs one logical send: per-attempt rate limit + concurrency cap, with
// bounded retries for transient failures only.
func (s *Service) retry(ctx context.Context, sessionID string, fn func(context.Context) (Result, error)) (Result, error) {
	var lastErr error
	for attempt := 1; attempt <= s.cfg.MaxAttempts; attempt++ {
		if err := s.acquire(ctx, sessionID); err != nil {
			return Result{}, err
		}
		res, err := fn(ctx)
		s.release(sessionID)

		if err == nil {
			return res, nil
		}
		lastErr = err
		if whatsapp.Classify(err) != whatsapp.FailureTransient || attempt == s.cfg.MaxAttempts {
			break
		}
		delay := backoffDelay(s.cfg.RetryBase, s.cfg.RetryMax, attempt)
		s.log.Warn("send failed; retrying",
			"session", sessionID, "attempt", attempt, "delay", delay,
			"reason", whatsapp.SafeReason(err))
		if err := s.cfg.sleep(ctx, delay); err != nil {
			return Result{}, err
		}
	}

	// Never surface the raw library error: it may contain JIDs or internals.
	s.log.Warn("send failed", "session", sessionID, "reason", whatsapp.SafeReason(lastErr))
	return Result{}, fmt.Errorf("%w: %s", ErrSendFailed, whatsapp.SafeReason(lastErr))
}

func (s *Service) acquire(ctx context.Context, sessionID string) error {
	limit := s.sessionLimit(sessionID)
	if err := limit.limiter.Wait(ctx); err != nil {
		return err
	}
	select {
	case limit.sem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Service) release(sessionID string) {
	s.sessionLimit(sessionID).release()
}

func (s *Service) sessionLimit(sessionID string) *sessionLimit {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.sessions[sessionID]
	if !ok {
		l = &sessionLimit{
			limiter: rate.NewLimiter(rate.Limit(s.cfg.Rate), s.cfg.Burst),
			sem:     make(chan struct{}, s.cfg.MaxConcurrent),
		}
		s.sessions[sessionID] = l
	}
	return l
}

type sessionLimit struct {
	limiter *rate.Limiter
	sem     chan struct{}
}

func (l *sessionLimit) release() {
	select {
	case <-l.sem:
	default:
	}
}

func backoffDelay(base, max time.Duration, attempt int) time.Duration {
	d := base
	for i := 1; i < attempt; i++ {
		if d >= max {
			return max
		}
		d *= 2
	}
	if d > max {
		return max
	}
	return d
}
