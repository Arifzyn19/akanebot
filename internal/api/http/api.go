package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/akane-bot/akane/internal/application/apikeys"
)

type key = apikeys.Key

func (s *Server) listSessions(w http.ResponseWriter, r *http.Request, _ key) {
	if s.deps.Sessions == nil {
		unavailable(w, r)
		return
	}
	list := s.deps.Sessions.List()
	out := make([]Session, 0, len(list))
	for _, in := range list {
		out = append(out, toSession(in))
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": out})
}

func (s *Server) createSession(w http.ResponseWriter, r *http.Request, key key) {
	if s.deps.Sessions == nil {
		unavailable(w, r)
		return
	}
	info, err := s.deps.Sessions.Create(r.Context())
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	s.audit(r, key, "session.create", info.ID, "ok", "")
	writeJSON(w, http.StatusCreated, toSession(info))
}

func (s *Server) getSession(w http.ResponseWriter, r *http.Request, _ key) {
	if s.deps.Sessions == nil {
		unavailable(w, r)
		return
	}
	info, ok := s.deps.Sessions.Get(r.PathValue("sessionID"))
	if !ok {
		notFound(w, r, "session")
		return
	}
	writeJSON(w, http.StatusOK, toSession(info))
}

func (s *Server) connectSession(w http.ResponseWriter, r *http.Request, key key) {
	if s.deps.Sessions == nil {
		unavailable(w, r)
		return
	}
	id := r.PathValue("sessionID")
	info, err := s.deps.Sessions.Connect(r.Context(), id)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	s.audit(r, key, "session.connect", id, "ok", "")
	writeJSON(w, http.StatusOK, toSession(info))
}

func (s *Server) disconnectSession(w http.ResponseWriter, r *http.Request, key key) {
	if s.deps.Sessions == nil {
		unavailable(w, r)
		return
	}
	id := r.PathValue("sessionID")
	info, err := s.deps.Sessions.Disconnect(id)
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	s.audit(r, key, "session.disconnect", id, "ok", "")
	writeJSON(w, http.StatusOK, toSession(info))
}

func (s *Server) deleteSession(w http.ResponseWriter, r *http.Request, key key) {
	if s.deps.Sessions == nil {
		unavailable(w, r)
		return
	}
	id := r.PathValue("sessionID")
	if err := s.deps.Sessions.Remove(r.Context(), id); err != nil {
		if errors.Is(err, ErrSessionNotFound) {
			notFound(w, r, "session")
			return
		}
		s.internalError(w, r, err)
		return
	}
	s.audit(r, key, "session.delete", id, "ok", "")
	w.WriteHeader(http.StatusNoContent)
}

// ErrSessionNotFound lets adapters map the manager's not-found error onto a
// 404 without the API importing the application package.
var ErrSessionNotFound = errors.New("session not found")

// getPairing returns the current pairing state. The QR payload is a credential:
// it is only returned to a sessions:write caller and is never logged.
func (s *Server) getPairing(w http.ResponseWriter, r *http.Request, _ key) {
	if s.deps.Sessions == nil {
		unavailable(w, r)
		return
	}
	p, err := s.deps.Sessions.Pairing(r.PathValue("sessionID"))
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) sendMessage(w http.ResponseWriter, r *http.Request, key key) {
	if s.deps.Messages == nil {
		unavailable(w, r)
		return
	}
	var req struct {
		Chat string `json:"chat"`
		Text string `json:"text"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Chat) == "" {
		badRequest(w, r, "chat is required")
		return
	}
	if strings.TrimSpace(req.Text) == "" {
		badRequest(w, r, "text is required")
		return
	}
	if len([]rune(req.Text)) > maxTextRunes {
		badRequest(w, r, "text exceeds 4096 characters")
		return
	}
	sessionID := r.PathValue("sessionID")
	res, err := s.deps.Messages.SendText(r.Context(), sessionID, req.Chat, req.Text, "")
	if err != nil {
		s.audit(r, key, "message.send", sessionID, "error", "")
		s.internalError(w, r, err)
		return
	}
	s.audit(r, key, "message.send", sessionID, "ok", "")
	writeJSON(w, http.StatusAccepted, res)
}

func (s *Server) listGroups(w http.ResponseWriter, r *http.Request, _ key) {
	if s.deps.Groups == nil {
		unavailable(w, r)
		return
	}
	list, err := s.deps.Groups.List(r.Context(), r.PathValue("sessionID"))
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"groups": list})
}

func (s *Server) getGroup(w http.ResponseWriter, r *http.Request, _ key) {
	if s.deps.Groups == nil {
		unavailable(w, r)
		return
	}
	info, err := s.deps.Groups.Info(r.Context(), r.PathValue("sessionID"), r.PathValue("groupJID"))
	if err != nil {
		s.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, info)
}

var allowedGroupActions = map[string]bool{"add": true, "remove": true, "promote": true, "demote": true, "leave": true}

func (s *Server) groupAction(w http.ResponseWriter, r *http.Request, key key) {
	if s.deps.Groups == nil {
		unavailable(w, r)
		return
	}
	var req struct {
		Action       string   `json:"action"`
		Participants []string `json:"participants"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if !allowedGroupActions[req.Action] {
		badRequest(w, r, "action is not allow-listed")
		return
	}
	groupJID, sessionID := r.PathValue("groupJID"), r.PathValue("sessionID")
	if req.Action == "leave" {
		if err := s.deps.Groups.Leave(r.Context(), sessionID, groupJID); err != nil {
			s.internalError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if len(req.Participants) == 0 || len(req.Participants) > maxParticipants {
		badRequest(w, r, "participants must contain 1-10 JIDs")
		return
	}
	for _, p := range req.Participants {
		if strings.TrimSpace(p) == "" {
			badRequest(w, r, "participant JIDs must not be blank")
			return
		}
	}
	if err := s.deps.Groups.Update(r.Context(), sessionID, groupJID, req.Action, req.Participants); err != nil {
		s.internalError(w, r, err)
		return
	}
	s.audit(r, key, "group.action", groupJID, "ok", req.Action)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listPlugins(w http.ResponseWriter, r *http.Request, _ key) {
	if s.deps.Plugins == nil {
		unavailable(w, r)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"plugins": s.deps.Plugins.List()})
}

func (s *Server) getPlugin(w http.ResponseWriter, r *http.Request, _ key) {
	if s.deps.Plugins == nil {
		unavailable(w, r)
		return
	}
	st, ok := s.deps.Plugins.Get(r.PathValue("pluginID"))
	if !ok {
		notFound(w, r, "plugin")
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) enablePlugin(w http.ResponseWriter, r *http.Request, k key) {
	if s.deps.Plugins == nil {
		unavailable(w, r)
		return
	}
	if err := s.deps.Plugins.Enable(r.Context(), r.PathValue("pluginID"), "api:"+k.ID); err != nil {
		s.internalError(w, r, err)
		return
	}
	s.audit(r, k, "plugin.enable", r.PathValue("pluginID"), "ok", "")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) disablePlugin(w http.ResponseWriter, r *http.Request, k key) {
	if s.deps.Plugins == nil {
		unavailable(w, r)
		return
	}
	if err := s.deps.Plugins.Disable(r.Context(), r.PathValue("pluginID"), "api:"+k.ID, "disabled via API"); err != nil {
		s.internalError(w, r, err)
		return
	}
	s.audit(r, k, "plugin.disable", r.PathValue("pluginID"), "ok", "")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) reloadPlugin(w http.ResponseWriter, r *http.Request, k key) {
	if s.deps.Plugins == nil {
		unavailable(w, r)
		return
	}
	if err := s.deps.Plugins.Reload(r.Context(), r.PathValue("pluginID"), "api:"+k.ID); err != nil {
		s.internalError(w, r, err)
		return
	}
	s.audit(r, k, "plugin.reload", r.PathValue("pluginID"), "ok", "")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) listCommands(w http.ResponseWriter, r *http.Request, _ key) {
	if s.deps.Commands == nil {
		unavailable(w, r)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"prefix":   s.deps.Commands.Prefix(),
		"commands": s.deps.Commands.List(),
	})
}

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request, _ key) {
	if s.deps.Settings == nil {
		unavailable(w, r)
		return
	}
	all := s.deps.Settings.All()
	out := make(map[string]json.RawMessage, len(all))
	for k, v := range all {
		out[k] = v
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": out})
}

func (s *Server) patchSettings(w http.ResponseWriter, r *http.Request, k key) {
	if s.deps.Settings == nil {
		unavailable(w, r)
		return
	}
	var req struct {
		Settings map[string]json.RawMessage `json:"settings"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := s.deps.Settings.Patch(r.Context(), req.Settings); err != nil {
		s.audit(r, k, "settings.patch", "", "error", "")
		badRequest(w, r, err.Error())
		return
	}
	s.audit(r, k, "settings.patch", "", "ok", "")
	writeJSON(w, http.StatusOK, map[string]any{"settings": s.deps.Settings.All()})
}

// mintTicket issues a short-lived, scoped WebSocket credential. The long-lived
// API key never appears in a query string.
func (s *Server) mintTicket(w http.ResponseWriter, r *http.Request, _ key) {
	if s.deps.Events == nil {
		unavailable(w, r)
		return
	}
	var req struct {
		Topics []string `json:"topics"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	t, err := s.deps.Tickets.Mint(req.Topics)
	if err != nil {
		badRequest(w, r, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"ticket":     t.Value,
		"expires_at": t.ExpiresAt.UTC().Format(time.RFC3339),
		"topics":     t.Topics,
	})
}
