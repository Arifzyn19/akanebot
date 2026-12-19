package plugins

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/akane-bot/akane/internal/domain/plugin"
)

// Transport and contract failures are classified, never echoed raw to callers.
var (
	ErrTransport     = errors.New("plugin transport error")
	ErrStatus        = errors.New("plugin returned an error status")
	ErrBodyTooLarge  = errors.New("plugin response exceeds the payload limit")
	ErrMalformed     = errors.New("plugin response is malformed")
	ErrNotConfigured = errors.New("plugin client is not configured")
)

// ClientConfig tunes timeouts and payload caps for one plugin.
type ClientConfig struct {
	Timeout       time.Duration
	MaxBody       int64
	MaxConcurrent int
}

func (c ClientConfig) withDefaults() ClientConfig {
	if c.Timeout <= 0 {
		c.Timeout = 5 * time.Second
	}
	if c.MaxBody <= 0 {
		c.MaxBody = 1 << 20 // 1 MiB
	}
	if c.MaxConcurrent <= 0 {
		c.MaxConcurrent = 4
	}
	return c
}

// Client speaks the v1 plugin HTTP contract over loopback.
type Client struct {
	base    string
	http    *http.Client
	maxBody int64
	sem     chan struct{}
}

func NewClient(endpoint string, cfg ClientConfig) *Client {
	cfg = cfg.withDefaults()
	return &Client{
		base: strings.TrimRight(endpoint, "/"),
		http: &http.Client{
			Timeout: cfg.Timeout,
			// The endpoint is validated as loopback: a redirect could leave
			// loopback (or downgrade to another local service), so it is
			// never followed.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		maxBody: cfg.MaxBody,
		sem:     make(chan struct{}, cfg.MaxConcurrent),
	}
}

// FetchManifest reads /v1/manifest. The caller must validate the result.
func (c *Client) FetchManifest(ctx context.Context) (plugin.Manifest, error) {
	var m plugin.Manifest
	body, err := c.get(ctx, "/v1/manifest")
	if err != nil {
		return m, err
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return m, fmt.Errorf("%w: manifest: %v", ErrMalformed, err)
	}
	return m, nil
}

// Health probes the plugin's healthcheck path (default /v1/health).
func (c *Client) Health(ctx context.Context, path string) error {
	if path == "" {
		path = "/v1/health"
	}
	_, err := c.get(ctx, path)
	return err
}

// Invoke sends one action with an opaque JSON payload and returns the raw
// response body. Payloads are capped like responses.
type InvokeRequest struct {
	Action  string          `json:"action"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

func (c *Client) Invoke(ctx context.Context, action string, payload []byte) ([]byte, error) {
	if action == "" {
		return nil, fmt.Errorf("%w: empty action", ErrMalformed)
	}
	req := InvokeRequest{Action: action}
	if len(payload) > 0 {
		if int64(len(payload)) > c.maxBody {
			return nil, ErrBodyTooLarge
		}
		if !json.Valid(payload) {
			return nil, fmt.Errorf("%w: payload is not JSON", ErrMalformed)
		}
		req.Payload = payload
	}
	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	return c.do(ctx, http.MethodPost, "/v1/invoke", body)
}

func (c *Client) get(ctx context.Context, path string) ([]byte, error) {
	return c.do(ctx, http.MethodGet, path, nil)
}

// do applies the concurrency cap, deadline and response size cap.
func (c *Client) do(ctx context.Context, method, path string, body []byte) ([]byte, error) {
	select {
	case c.sem <- struct{}{}:
		defer func() { <-c.sem }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	var rdr io.Reader
	if body != nil {
		rdr = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rdr)
	if err != nil {
		return nil, fmt.Errorf("%w: build request", ErrTransport)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		// Caller cancellation stays recognizable; everything else is classified
		// and stripped of endpoint details.
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, fmt.Errorf("%w: %s", ErrTransport, safeErr(err))
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, c.maxBody+1))
	if err != nil {
		return nil, fmt.Errorf("%w: read body", ErrTransport)
	}
	if int64(len(data)) > c.maxBody {
		return nil, ErrBodyTooLarge
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("%w: status %d", ErrStatus, resp.StatusCode)
	}
	return data, nil
}

// safeErr strips URL details that may carry plugin-specific data.
func safeErr(err error) string {
	if ue, ok := err.(interface{ Unwrap() error }); ok {
		if inner := ue.Unwrap(); inner != nil {
			return safeErr(inner)
		}
	}
	msg := err.Error()
	if i := strings.Index(msg, "http://"); i >= 0 {
		msg = msg[:i]
	}
	if i := strings.Index(msg, "https://"); i >= 0 {
		msg = msg[:i]
	}
	return strings.TrimSpace(msg)
}
