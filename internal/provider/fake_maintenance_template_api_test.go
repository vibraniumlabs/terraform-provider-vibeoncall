package provider

import (
	"encoding/json"
	"maps"
	"net/http"
	"strconv"
)

func (a *fakeAPI) serveMaintenanceTemplates(w http.ResponseWriter, r *http.Request, rest []string, body map[string]json.RawMessage) {
	if len(rest) == 0 && r.Method == http.MethodPost {
		id := a.nextTemplateID
		template := map[string]json.RawMessage{
			"id":     json.RawMessage(strconv.Itoa(id)),
			"teamId": json.RawMessage("null"), "description": json.RawMessage("null"),
			"conditions": json.RawMessage("null"), "conditionsLogicalOperator": json.RawMessage("null"),
			"createdAt": json.RawMessage(`"2026-01-01T00:00:00Z"`), "updatedAt": json.RawMessage(`"2026-01-01T00:00:00Z"`),
		}
		maps.Copy(template, body)
		a.templates[id] = template
		a.nextTemplateID++
		writeJSON(w, http.StatusCreated, map[string]any{"maintenanceTemplate": template})
		return
	}
	if len(rest) != 1 {
		notFound(w)
		return
	}
	id, _ := strconv.Atoi(rest[0])
	template := a.templates[id]
	if template == nil {
		notFound(w)
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{"maintenanceTemplate": template})
	case http.MethodPatch:
		maps.Copy(template, body)
		writeJSON(w, http.StatusOK, map[string]any{"maintenanceTemplate": template})
	case http.MethodDelete:
		delete(a.templates, id)
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}
