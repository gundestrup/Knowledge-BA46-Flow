package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"knowledge-ba46-flow/internal/config"
)

func TestMCPReindexStatusEndpoint(t *testing.T) {
	mcp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
			t.Errorf("Authorization = %q", got)
		}
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		var req struct {
			ID     int    `json:"id"`
			Method string `json:"method"`
			Params struct {
				Name string `json:"name"`
			} `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode request: %v", err)
			return
		}
		switch req.Method {
		case "initialize":
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Mcp-Session-Id", "sess-1")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"result": map[string]any{"protocolVersion": "2025-06-18"},
			})
		case "notifications/initialized":
			w.WriteHeader(http.StatusAccepted)
		case "tools/call":
			if req.Params.Name != "reindex_status" {
				t.Errorf("tool = %q", req.Params.Name)
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"result": map[string]any{"content": []map[string]any{{
					"type": "text",
					"text": `{"model_id":"embed-model","write_lock":{"held":false},"mutation_refresh":{"state":"idle"}}`,
				}}},
			})
		default:
			t.Errorf("unexpected method %q", req.Method)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer mcp.Close()

	disabled := httptest.NewRecorder()
	NewMux(config.Config{}, nil, nil).ServeHTTP(disabled, httptest.NewRequest(http.MethodGet, "/api/mcp/reindex-status", nil))
	var off struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.Unmarshal(disabled.Body.Bytes(), &off); err != nil {
		t.Fatal(err)
	}
	if off.Enabled || disabled.Code != http.StatusOK {
		t.Fatalf("disabled response status=%d body=%s", disabled.Code, disabled.Body.String())
	}

	c := config.Config{MCPURL: mcp.URL + "/mcp", MCPAuthToken: "test-token"}
	rec := httptest.NewRecorder()
	NewMux(c, nil, nil).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/mcp/reindex-status", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var on struct {
		Enabled   bool            `json:"enabled"`
		Available bool            `json:"available"`
		Status    json.RawMessage `json:"status"`
		Error     string          `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &on); err != nil {
		t.Fatal(err)
	}
	if !on.Enabled || !on.Available || on.Error != "" || !strings.Contains(string(on.Status), `"model_id":"embed-model"`) {
		t.Fatalf("enabled response = %+v (%s)", on, rec.Body.String())
	}

	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
	}))
	defer bad.Close()
	c.MCPURL = bad.URL + "/mcp"
	rec = httptest.NewRecorder()
	NewMux(c, nil, nil).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/mcp/reindex-status", nil))
	var unavailable struct {
		Enabled   bool   `json:"enabled"`
		Available bool   `json:"available"`
		Error     string `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &unavailable); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusOK || !unavailable.Enabled || unavailable.Available || !strings.Contains(unavailable.Error, "HTTP 401") {
		t.Fatalf("unavailable response status=%d body=%s", rec.Code, rec.Body.String())
	}
}
