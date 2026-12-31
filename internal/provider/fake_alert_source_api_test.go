package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

type fakeSource struct {
	ID             int
	Name           string
	Provider       string
	TeamID         *int
	AlertRoutingID *int
	Deduplication  *string
	TitleFrom      *string
	DropFilter     json.RawMessage
	IsEnabled      bool
}

func (s *fakeSource) json() map[string]any {
	var webhookURL, webhookToken, emailAddress *string
	if s.Provider == "email" {
		emailAddress = strPtr(fmt.Sprintf("source-%d@alerts.example.com", s.ID))
	} else {
		webhookToken = strPtr(fmt.Sprintf("token-%d", s.ID))
		webhookURL = strPtr(fmt.Sprintf("https://api.example.com/webhooks/%s/%s", s.Provider, *webhookToken))
	}
	return map[string]any{
		"id": s.ID, "name": s.Name, "provider": s.Provider, "teamId": s.TeamID,
		"alertRoutingId": s.AlertRoutingID, "isEnabled": s.IsEnabled, "deduplication": s.Deduplication,
		"titleFrom": s.TitleFrom, "dropFilter": s.DropFilter,
		"webhookUrl": webhookURL, "webhookToken": webhookToken, "emailAddress": emailAddress,
		"createdAt": "2026-01-01T00:00:00Z", "updatedAt": "2026-01-01T00:00:00Z",
	}
}

func (a *fakeAPI) serveAlertSources(w http.ResponseWriter, r *http.Request, rest []string, body map[string]json.RawMessage) {
	if len(rest) == 0 && r.Method == http.MethodPost {
		s := &fakeSource{ID: a.nextSourceID, IsEnabled: true}
		_ = json.Unmarshal(body["provider"], &s.Provider)
		_ = json.Unmarshal(body["teamId"], &s.TeamID)
		if s.TeamID != nil && a.teams[*s.TeamID] == nil {
			notFound(w)
			return
		}
		if !a.applySourceBody(w, s, body) {
			return
		}
		a.nextSourceID++
		a.sources[s.ID] = s
		writeJSON(w, http.StatusCreated, s.json())
		return
	}
	if len(rest) != 1 {
		notFound(w)
		return
	}

	id, _ := strconv.Atoi(rest[0])
	s := a.sources[id]
	if s == nil {
		notFound(w)
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, s.json())
	case http.MethodPatch:
		for key := range body {
			if key != "name" && key != "alertRoutingId" && key != "isEnabled" && key != "deduplication" && key != "titleFrom" && key != "dropFilter" {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Unrecognized key: " + key})
				return
			}
		}
		a.sourcePatches = append(a.sourcePatches, body)
		if a.applySourceBody(w, s, body) {
			writeJSON(w, http.StatusOK, s.json())
		}
	case http.MethodDelete:
		delete(a.sources, s.ID)
		w.WriteHeader(http.StatusNoContent)
	default:
		notFound(w)
	}
}

func (a *fakeAPI) applySourceBody(w http.ResponseWriter, s *fakeSource, body map[string]json.RawMessage) bool {
	next := *s
	if raw, ok := body["deduplication"]; ok {
		next.Deduplication = nil
		if err := json.Unmarshal(raw, &next.Deduplication); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"message": "Deduplication must be a nullable string"})
			return false
		}
	}
	if raw, ok := body["titleFrom"]; ok {
		next.TitleFrom = nil
		if err := json.Unmarshal(raw, &next.TitleFrom); err != nil || (next.TitleFrom != nil && *next.TitleFrom == "") {
			writeJSON(w, http.StatusBadRequest, map[string]string{"message": "titleFrom must be null or a non-empty string"})
			return false
		}
	}
	if next.TitleFrom != nil && (*next.TitleFrom != "summary" || (next.Provider != "prometheus" && next.Provider != "grafana")) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"message": fmt.Sprintf("titleFrom %q is not available for %s sources", *next.TitleFrom, next.Provider)})
		return false
	}
	if raw, ok := body["dropFilter"]; ok {
		var filter *struct {
			LogicalOperator string            `json:"logicalOperator"`
			Conditions      []json.RawMessage `json:"conditions"`
		}
		if err := json.Unmarshal(raw, &filter); err != nil || (filter != nil && (len(filter.Conditions) == 0 || filter.LogicalOperator == "")) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"message": "dropFilter must be null or a filter with at least one condition"})
			return false
		}
		next.DropFilter = nil
		if filter != nil {
			next.DropFilter = raw
		}
	}
	if raw, ok := body["name"]; ok {
		_ = json.Unmarshal(raw, &next.Name)
	}
	if raw, ok := body["isEnabled"]; ok {
		_ = json.Unmarshal(raw, &next.IsEnabled)
	}
	if raw, ok := body["alertRoutingId"]; ok {
		next.AlertRoutingID = nil
		_ = json.Unmarshal(raw, &next.AlertRoutingID)
	}
	if next.AlertRoutingID != nil {
		routing := a.routings[*next.AlertRoutingID]
		if routing == nil {
			notFound(w)
			return false
		}
		if !sameTeam(routing.TeamID, next.TeamID) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"message": "Alert routing is outside the source scope"})
			return false
		}
	}
	*s = next
	return true
}

func sameTeam(a, b *int) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

func (a *fakeAPI) teamOwnsSources(teamID int) bool {
	for _, s := range a.sources {
		if s.TeamID != nil && *s.TeamID == teamID {
			return true
		}
	}
	return false
}

func (a *fakeAPI) removeSource(id int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.sources, id)
}

func (a *fakeAPI) setSourceEnabled(id int, enabled bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.sources[id].IsEnabled = enabled
}

// setSourceTitleFrom stands in for someone changing the setting in the app.
func (a *fakeAPI) setSourceTitleFrom(id int, titleFrom *string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.sources[id].TitleFrom = titleFrom
}

// checkSourceTitleFrom checks what the API stores for the test's one source
// and whether the last update sent the field at all.
func (a *fakeAPI) checkSourceTitleFrom(want *string, sentInLastPatch bool) func(*terraform.State) error {
	return func(*terraform.State) error {
		a.mu.Lock()
		defer a.mu.Unlock()
		if len(a.sources) != 1 {
			return fmt.Errorf("expected one source, found %d", len(a.sources))
		}
		var got *string
		for _, s := range a.sources {
			got = s.TitleFrom
		}
		if (got == nil) != (want == nil) || (got != nil && *got != *want) {
			return fmt.Errorf("the source stores titleFrom %v, want %v", deref(got), deref(want))
		}
		if len(a.sourcePatches) > 0 {
			if _, sent := a.sourcePatches[len(a.sourcePatches)-1]["titleFrom"]; sent != sentInLastPatch {
				return fmt.Errorf("last update sent titleFrom: %t, want %t", sent, sentInLastPatch)
			}
		}
		return nil
	}
}

// setSourceDropFilter stands in for someone changing the filter in the app.
func (a *fakeAPI) setSourceDropFilter(id int, filter string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.sources[id].DropFilter = nil
	if filter != "" {
		a.sources[id].DropFilter = json.RawMessage(filter)
	}
}

// checkSourceDropFilter checks the filter the API stores for the test's one
// source, as JSON, or "" for none, and whether the last update sent the field
// at all.
func (a *fakeAPI) checkSourceDropFilter(want string, sentInLastPatch bool) func(*terraform.State) error {
	return func(*terraform.State) error {
		a.mu.Lock()
		defer a.mu.Unlock()
		if len(a.sources) != 1 {
			return fmt.Errorf("expected one source, found %d", len(a.sources))
		}
		got := ""
		var stored json.RawMessage
		for _, s := range a.sources {
			stored = s.DropFilter
		}
		if f := stored; f != nil {
			var v any
			if err := json.Unmarshal(f, &v); err != nil {
				return err
			}
			compact, _ := json.Marshal(v)
			got = string(compact)
		}
		if want != "" {
			var v any
			if err := json.Unmarshal([]byte(want), &v); err != nil {
				return err
			}
			compact, _ := json.Marshal(v)
			want = string(compact)
		}
		if got != want {
			return fmt.Errorf("the source stores dropFilter %s, want %s", got, want)
		}
		if len(a.sourcePatches) > 0 {
			if _, sent := a.sourcePatches[len(a.sourcePatches)-1]["dropFilter"]; sent != sentInLastPatch {
				return fmt.Errorf("last update sent dropFilter: %t, want %t", sent, sentInLastPatch)
			}
		}
		return nil
	}
}

func deref(s *string) string {
	if s == nil {
		return "null"
	}
	return *s
}

func (a *fakeAPI) addSourceUsing(routingID int) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	id := a.nextSourceID
	a.nextSourceID++
	a.sources[id] = &fakeSource{ID: id, Name: "Made in the app", Provider: "datadog", TeamID: a.routings[routingID].TeamID, AlertRoutingID: &routingID, IsEnabled: true}
	return id
}
