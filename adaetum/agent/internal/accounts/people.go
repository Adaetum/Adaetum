package accounts

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

// PeopleAPI is the page's view of accounts: who am I, who can sign in, and (for an owner)
// adding, removing and re-roling people. It never sees or returns a password hash.
type PeopleAPI struct {
	Client *Client
	// Guard is the Guard's Middleware.
	Guard func(http.Handler) http.Handler
}

const maxPersonBody = 8 << 10

func (a *PeopleAPI) Register(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/me", a.Guard(http.HandlerFunc(a.me)))
	mux.Handle("PUT /api/v1/me/preferences", a.Guard(http.HandlerFunc(a.preferences)))
	mux.Handle("GET /api/v1/people", a.Guard(http.HandlerFunc(a.list)))
	owner := func(h http.HandlerFunc) http.Handler { return a.Guard(OwnerOnly(h)) }
	mux.Handle("POST /api/v1/people", owner(a.add))
	mux.Handle("DELETE /api/v1/people/{id}", owner(a.remove))
	mux.Handle("POST /api/v1/people/{id}/role", owner(a.role))
	mux.Handle("POST /api/v1/people/{id}/revoke-sessions", owner(a.revoke))
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

// relay turns the auth service's answer into ours: its refusals (400, 404, 409) keep their
// meaning, and "could not reach it" is a 503.
func relay(w http.ResponseWriter, err error) {
	var status *StatusError
	switch {
	case errors.As(err, &status):
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status.Code)
		_, _ = io.WriteString(w, status.Body)
	case Unavailable(err):
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "the sign-in service is not answering"})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "unexpected"})
	}
}

func (a *PeopleAPI) me(w http.ResponseWriter, r *http.Request) {
	who, _ := FromContext(r.Context())
	if who.Token {
		writeJSON(w, http.StatusOK, who)
		return
	}
	var pinned any
	if len(who.PinnedTiles) > 0 && string(who.PinnedTiles) != "null" {
		if json.Unmarshal(who.PinnedTiles, &pinned) == nil {
			if encoded, ok := pinned.(string); ok {
				_ = json.Unmarshal([]byte(encoded), &pinned)
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": who.ID, "email": who.Email, "name": who.Name, "role": who.Role, "viewMode": who.ViewMode, "pinnedTiles": pinned})
}

func (a *PeopleAPI) preferences(w http.ResponseWriter, r *http.Request) {
	who, ok := FromContext(r.Context())
	if !ok || who.Token {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "sign in with an account to save this"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 512)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var fields map[string]json.RawMessage
	if err := decoder.Decode(&fields); err != nil || fields == nil || len(fields) != 1 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid"})
		return
	}
	raw, exists := fields["viewMode"]
	if !exists {
		raw, exists = fields["pinnedTiles"]
		if !exists || !validPinnedTileJSON(raw) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid"})
			return
		}
		saved, err := a.Client.SetPinnedTiles(r.Context(), who.ID, raw)
		if err != nil {
			relay(w, err)
			return
		}
		var tiles any
		_ = json.Unmarshal(saved, &tiles)
		writeJSON(w, http.StatusOK, map[string]any{"pinnedTiles": tiles})
		return
	}
	if !exists {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid"})
		return
	}
	var mode string
	var viewMode *string
	if string(raw) != "null" {
		if err := json.Unmarshal(raw, &mode); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid"})
			return
		}
		viewMode = &mode
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid"})
		return
	}
	if viewMode != nil && *viewMode != "basic" && *viewMode != "advanced" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid"})
		return
	}
	savedMode, err := a.Client.SetViewMode(r.Context(), who.ID, viewMode)
	if err != nil {
		var status *StatusError
		if errors.As(err, &status) && status.Code == http.StatusConflict {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "This server can't save the view choice. It is kept in your browser instead."})
			return
		}
		relay(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"viewMode": savedMode})
}

func validPinnedTileJSON(raw json.RawMessage) bool {
	var tiles []struct {
		ID     string `json:"id"`
		Metric string `json:"metric"`
	}
	if json.Unmarshal(raw, &tiles) != nil || len(tiles) > 12 {
		return false
	}
	seen := map[string]bool{}
	for _, tile := range tiles {
		key := tile.ID
		if tile.ID == "metric" {
			key += ":" + tile.Metric
		}
		if seen[key] {
			return false
		}
		seen[key] = true
		switch tile.ID {
		case "health", "backups", "apps":
		case "metric":
			if tile.Metric != "disk" && tile.Metric != "memory" && tile.Metric != "workload-cpu" {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func (a *PeopleAPI) list(w http.ResponseWriter, r *http.Request) {
	mode, people, err := a.Client.People(r.Context())
	if err != nil {
		relay(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"mode": mode, "people": people})
}

func (a *PeopleAPI) add(w http.ResponseWriter, r *http.Request) {
	var person NewPerson
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxPersonBody)).Decode(&person); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid", "message": "the form was not understood"})
		return
	}
	created, err := a.Client.AddPerson(r.Context(), person)
	if err != nil {
		relay(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (a *PeopleAPI) remove(w http.ResponseWriter, r *http.Request) {
	if err := a.Client.RemovePerson(r.Context(), r.PathValue("id")); err != nil {
		relay(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *PeopleAPI) role(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Role string `json:"role"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxPersonBody)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid"})
		return
	}
	if err := a.Client.SetRole(r.Context(), r.PathValue("id"), body.Role); err != nil {
		relay(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (a *PeopleAPI) revoke(w http.ResponseWriter, r *http.Request) {
	if err := a.Client.RevokeSessions(r.Context(), r.PathValue("id")); err != nil {
		relay(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
