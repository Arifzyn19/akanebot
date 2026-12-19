package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

// fakeJobs is a small in-memory Jobs implementation.
type fakeJobs struct {
	byID     map[string]JobView
	order    []string
	schedule func(JobSchedule) (string, error)
	canceled []string
}

func newFakeJobs() *fakeJobs { return &fakeJobs{byID: map[string]JobView{}} }

func (f *fakeJobs) Schedule(_ context.Context, in JobSchedule) (string, error) {
	if f.schedule != nil {
		return f.schedule(in)
	}
	id := "j" + string(rune('0'+len(f.order)+1))
	view := JobView{
		ID: id, Kind: "send_text", State: "pending", RunAt: in.RunAt.UTC().Format(time.RFC3339),
		SessionID: in.SessionID, IdempotencyKey: in.IdempotencyKey,
		CreatedAt: "2026-01-02T03:04:05Z", MaxAttempts: 3,
	}
	f.byID[id] = view
	f.order = append([]string{id}, f.order...)
	return id, nil
}

func (f *fakeJobs) Cancel(_ context.Context, id string) (bool, error) {
	view, ok := f.byID[id]
	if !ok {
		return false, errors.New("not found")
	}
	if view.State == "done" || view.State == "canceled" || view.State == "failed" {
		return false, nil
	}
	view.State = "canceled"
	f.byID[id] = view
	f.canceled = append(f.canceled, id)
	return true, nil
}

func (f *fakeJobs) Get(_ context.Context, id string) (JobView, error) {
	view, ok := f.byID[id]
	if !ok {
		return JobView{}, errors.New("not found")
	}
	return view, nil
}

func (f *fakeJobs) List(_ context.Context, state string, _ int) ([]JobView, error) {
	if state != "" && state != "pending" && state != "running" && state != "done" && state != "failed" && state != "canceled" {
		return nil, ErrJobInvalid
	}
	out := make([]JobView, 0, len(f.order))
	for _, id := range f.order {
		view := f.byID[id]
		if state == "" || view.State == state {
			out = append(out, view)
		}
	}
	return out, nil
}

func TestJobRoutes(t *testing.T) {
	fj := newFakeJobs()
	a := newTestAPI(t, Deps{Jobs: fj})

	body := map[string]any{
		"session_id": "s1", "chat": "1@s", "text": "later",
		"run_at": "2026-06-01T10:00:00+07:00", "idempotency_key": "k1",
	}
	rec := a.do(t, http.MethodPost, "/api/v1/jobs", a.secrets["write"], body)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"id":"j1"`) {
		t.Fatalf("create = %d %s", rec.Code, rec.Body.String())
	}
	if got := fj.byID["j1"].RunAt; got != "2026-06-01T03:00:00Z" {
		t.Fatalf("run_at = %q, want UTC-normalized", got)
	}

	for _, bad := range []map[string]any{
		{"session_id": "", "chat": "1@s", "text": "x", "run_at": "2026-06-01T10:00:00Z"},
		{"session_id": "s1", "chat": "1@s", "text": "x", "run_at": "tomorrow"},
		{"session_id": "s1", "chat": "1@s", "text": "x"},
		{"session_id": "s1", "chat": "1@s", "text": "x", "run_at": "2026-06-01T10:00:00Z", "extra": 1},
	} {
		if rec := a.do(t, http.MethodPost, "/api/v1/jobs", a.secrets["write"], bad); rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid %v = %d, want 400", bad, rec.Code)
		}
	}

	// Scheduling needs messages:send.
	if rec := a.do(t, http.MethodPost, "/api/v1/jobs", a.secrets["read"], body); rec.Code != http.StatusForbidden {
		t.Fatalf("read key create = %d, want 403", rec.Code)
	}

	rec = a.do(t, http.MethodGet, "/api/v1/jobs", a.secrets["write"], nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"j1"`) {
		t.Fatalf("list = %d %s", rec.Code, rec.Body.String())
	}
	rec = a.do(t, http.MethodGet, "/api/v1/jobs?state=bogus", a.secrets["write"], nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad state = %d, want 400", rec.Code)
	}

	rec = a.do(t, http.MethodGet, "/api/v1/jobs/j1", a.secrets["write"], nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get = %d", rec.Code)
	}
	if rec := a.do(t, http.MethodGet, "/api/v1/jobs/missing", a.secrets["write"], nil); rec.Code != http.StatusNotFound {
		t.Fatalf("missing = %d, want 404", rec.Code)
	}

	if rec := a.do(t, http.MethodPost, "/api/v1/jobs/j1/cancel", a.secrets["write"], nil); rec.Code != http.StatusNoContent || len(fj.canceled) != 1 {
		t.Fatalf("cancel = %d %v", rec.Code, fj.canceled)
	}
	if rec := a.do(t, http.MethodPost, "/api/v1/jobs/j1/cancel", a.secrets["write"], nil); rec.Code != http.StatusConflict {
		t.Fatalf("cancel finished = %d, want 409", rec.Code)
	}
}

func TestJobRoutesUnavailable(t *testing.T) {
	a := newTestAPI(t, Deps{})
	if rec := a.do(t, http.MethodGet, "/api/v1/jobs", a.secrets["write"], nil); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("jogs = %d, want 503", rec.Code)
	}
}

func TestJobScheduleErrorsNotLeaked(t *testing.T) {
	fj := newFakeJobs()
	fj.schedule = func(JobSchedule) (string, error) { return "", errors.New("pq: relation jobs missing") }
	a := newTestAPI(t, Deps{Jobs: fj})
	rec := a.do(t, http.MethodPost, "/api/v1/jobs", a.secrets["write"], map[string]any{
		"session_id": "s1", "chat": "1@s", "text": "x", "run_at": "2026-06-01T10:00:00Z",
	})
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	// The API maps scheduling errors to the caller's fault but must not echo
	// database internals. The message comes from the error; ensure no SQL.
	var body struct {
		Error struct{ Message string } `json:"error"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(body.Error.Message, "pq:") || strings.Contains(body.Error.Message, "relation") {
		t.Fatalf("internal detail leaked: %q", body.Error.Message)
	}
}

func TestJobDuplicateConflict(t *testing.T) {
	fj := newFakeJobs()
	fj.schedule = func(JobSchedule) (string, error) { return "existing", ErrJobDuplicate }
	a := newTestAPI(t, Deps{Jobs: fj})
	rec := a.do(t, http.MethodPost, "/api/v1/jobs", a.secrets["write"], map[string]any{
		"session_id": "s1", "chat": "1@s", "text": "x", "run_at": "2026-06-01T10:00:00Z",
	})
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"id":"existing"`) {
		t.Fatalf("duplicate = %d %s", rec.Code, rec.Body.String())
	}
}

func TestJobInvalidMapped(t *testing.T) {
	fj := newFakeJobs()
	fj.schedule = func(JobSchedule) (string, error) { return "", ErrJobInvalid }
	a := newTestAPI(t, Deps{Jobs: fj})
	rec := a.do(t, http.MethodPost, "/api/v1/jobs", a.secrets["write"], map[string]any{
		"session_id": "s1", "chat": "1@s", "text": "x", "run_at": "2026-06-01T10:00:00Z",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid = %d, want 400", rec.Code)
	}
}
