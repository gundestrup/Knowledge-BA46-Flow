package server

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"knowledge-ba46-flow/internal/config"
	"knowledge-ba46-flow/internal/mcpclient"
)

type mcpReindexStatusResponse struct {
	Enabled   bool            `json:"enabled"`
	Available bool            `json:"available,omitempty"`
	Status    json.RawMessage `json:"status,omitempty"`
	Error     string          `json:"error,omitempty"`
}

// mcpReindexStatus serves the MCP server's read-only reindex_status tool for
// the dashboard. When mcp_url is unset the response is {"enabled": false};
// when it is configured but unreachable the response stays 200 with
// available=false and an error message so polling never breaks the UI.
func mcpReindexStatus(c config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		resp := mcpReindexStatusResponse{}
		if c.MCPURL == "" {
			writeJSON(w, http.StatusOK, resp)
			return
		}
		resp.Enabled = true
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		status, err := mcpclient.New(c.MCPURL, c.MCPAuthToken).ReindexStatus(ctx, "", "")
		if err != nil {
			resp.Error = err.Error()
			writeJSON(w, http.StatusOK, resp)
			return
		}
		resp.Available = true
		resp.Status = status
		writeJSON(w, http.StatusOK, resp)
	}
}
