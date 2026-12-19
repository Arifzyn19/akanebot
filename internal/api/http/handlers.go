package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

// Request limits. Bodies are small JSON documents; media is not accepted here.
const (
	maxBodyBytes    = 64 << 10
	maxTextRunes    = 4096
	maxParticipants = 10
)

// decodeJSON reads one bounded JSON document. Unknown fields are rejected so
// contract drift is caught at the boundary.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if ct := r.Header.Get("Content-Type"); ct != "" && !strings.HasPrefix(ct, "application/json") {
		writeJSON(w, http.StatusUnsupportedMediaType, errorBody{Error: errorDetail{
			Code: "unsupported_media_type", Message: "Content-Type must be application/json", RequestID: requestID(r),
		}})
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		// Decoder details can echo field names; keep the message generic.
		writeJSON(w, http.StatusBadRequest, errorBody{Error: errorDetail{
			Code: "invalid_request", Message: "invalid JSON body", RequestID: requestID(r),
		}})
		return false
	}
	// Exactly one JSON value.
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		writeJSON(w, http.StatusBadRequest, errorBody{Error: errorDetail{
			Code: "invalid_request", Message: "body must contain exactly one JSON object", RequestID: requestID(r),
		}})
		return false
	}
	return true
}

func (s *Server) healthLive(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) healthReady(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.deps.DB.Ping(ctx); err != nil {
		s.deps.Log.WarnContext(ctx, "readiness check failed", "error", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) version(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"version": s.deps.Version})
}

func unavailable(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusServiceUnavailable, errorBody{Error: errorDetail{
		Code: "unavailable", Message: "capability is not configured", RequestID: requestID(r),
	}})
}

func notFound(w http.ResponseWriter, r *http.Request, what string) {
	writeJSON(w, http.StatusNotFound, errorBody{Error: errorDetail{
		Code: "not_found", Message: what + " not found", RequestID: requestID(r),
	}})
}

func badRequest(w http.ResponseWriter, r *http.Request, msg string) {
	writeJSON(w, http.StatusBadRequest, errorBody{Error: errorDetail{
		Code: "invalid_request", Message: msg, RequestID: requestID(r),
	}})
}

// internalError logs the cause and returns a generic message. Raw errors never
// reach the client.
func (s *Server) internalError(w http.ResponseWriter, r *http.Request, err error) {
	s.deps.Log.WarnContext(r.Context(), "api request failed", "path", r.URL.Path, "error", err)
	writeJSON(w, http.StatusInternalServerError, errorBody{Error: errorDetail{
		Code: "internal", Message: "internal error", RequestID: requestID(r),
	}})
}

func toSession(in Session) Session { return in }
