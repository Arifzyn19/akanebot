package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"
)

// Job errors the API knows how to render. Adapters translate lower-level
// errors into these; anything else is an internal failure and never echoed.
var (
	ErrJobInvalid   = errors.New("invalid job request")
	ErrJobDuplicate = errors.New("duplicate job")
)

// jobView renders a job for the API. Errors stay in LastError, which is a
// classified message, never a raw library error.
func jobView(j JobView) JobView { return j }

func (s *Server) createJob(w http.ResponseWriter, r *http.Request, k key) {
	if s.deps.Jobs == nil {
		unavailable(w, r)
		return
	}
	var req struct {
		SessionID      string `json:"session_id"`
		Chat           string `json:"chat"`
		Text           string `json:"text"`
		RunAt          string `json:"run_at"`
		IdempotencyKey string `json:"idempotency_key"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.SessionID) == "" || strings.TrimSpace(req.Chat) == "" || strings.TrimSpace(req.Text) == "" {
		badRequest(w, r, "session_id, chat and text are required")
		return
	}
	runAt, err := time.Parse(time.RFC3339, req.RunAt)
	if err != nil {
		badRequest(w, r, "run_at must be RFC3339 with an offset")
		return
	}
	id, err := s.deps.Jobs.Schedule(r.Context(), JobSchedule{
		SessionID: req.SessionID, Chat: req.Chat, Text: req.Text,
		RunAt: runAt.UTC(), IdempotencyKey: req.IdempotencyKey,
	})
	if errors.Is(err, ErrJobDuplicate) {
		// The existing job is returned so a retried submit is safe.
		writeJSON(w, http.StatusConflict, map[string]string{"id": id, "error": "duplicate idempotency key"})
		return
	}
	if errors.Is(err, ErrJobInvalid) {
		badRequest(w, r, "job request is invalid")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	s.audit(r, k, "job.schedule", id, "ok", "")
	writeJSON(w, http.StatusCreated, map[string]string{"id": id})
}

func (s *Server) listJobs(w http.ResponseWriter, r *http.Request, _ key) {
	if s.deps.Jobs == nil {
		unavailable(w, r)
		return
	}
	jobs, err := s.deps.Jobs.List(r.Context(), r.URL.Query().Get("state"), 50)
	if errors.Is(err, ErrJobInvalid) {
		badRequest(w, r, "unknown job state")
		return
	}
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"jobs": jobs})
}

func (s *Server) getJob(w http.ResponseWriter, r *http.Request, _ key) {
	if s.deps.Jobs == nil {
		unavailable(w, r)
		return
	}
	job, err := s.deps.Jobs.Get(r.Context(), r.PathValue("jobID"))
	if err != nil {
		notFound(w, r, "job")
		return
	}
	writeJSON(w, http.StatusOK, jobView(job))
}

func (s *Server) cancelJob(w http.ResponseWriter, r *http.Request, k key) {
	if s.deps.Jobs == nil {
		unavailable(w, r)
		return
	}
	ok, err := s.deps.Jobs.Cancel(r.Context(), r.PathValue("jobID"))
	if err != nil {
		notFound(w, r, "job")
		return
	}
	if !ok {
		writeJSON(w, http.StatusConflict, errorBody{Error: errorDetail{
			Code: "conflict", Message: "job is already finished", RequestID: requestID(r),
		}})
		return
	}
	s.audit(r, k, "job.cancel", r.PathValue("jobID"), "ok", "")
	w.WriteHeader(http.StatusNoContent)
}
