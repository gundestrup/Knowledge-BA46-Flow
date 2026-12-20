// Package mcpclient is a small stdlib-only client for the Knowledge Base MCP
// Server's streamable-HTTP transport. It performs the initialize handshake,
// calls read-only tools, and closes the MCP session. It exists so the
// dashboard can display the server's reindex_status without adding an MCP SDK
// dependency.
package mcpclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"knowledge-ba46-flow/internal/version"
)

const (
	protocolVersion  = "2025-06-18"
	maxResponseBytes = 1 << 20
	defaultTimeout   = 8 * time.Second
)

// Client calls one streamable-HTTP MCP endpoint with an optional bearer token.
type Client struct {
	Endpoint   string
	Token      string
	HTTPClient *http.Client
}

// New returns a client with a bounded request timeout.
func New(endpoint, token string) *Client {
	return &Client{Endpoint: endpoint, Token: token, HTTPClient: &http.Client{Timeout: defaultTimeout}}
}

func (c *Client) httpClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return &http.Client{Timeout: defaultTimeout}
}

type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      *int   `json:"id,omitempty"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type initializeResult struct {
	ProtocolVersion string `json:"protocolVersion"`
}

type toolCallResult struct {
	Content           []toolContent   `json:"content"`
	StructuredContent json.RawMessage `json:"structuredContent"`
	IsError           bool            `json:"isError"`
}

type toolContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// ReindexStatus performs the MCP initialize handshake and returns the JSON
// payload of the server's read-only reindex_status tool. Optional model and
// knowledge-base scoping arguments are sent only when non-empty.
func (c *Client) ReindexStatus(ctx context.Context, modelName, knowledgeBaseName string) (json.RawMessage, error) {
	if strings.TrimSpace(c.Endpoint) == "" {
		return nil, fmt.Errorf("mcp endpoint is empty")
	}
	session, protocol, err := c.initialize(ctx)
	if err != nil {
		return nil, err
	}
	defer c.closeSession(session)
	args := map[string]any{}
	if modelName != "" {
		args["model_name"] = modelName
	}
	if knowledgeBaseName != "" {
		args["knowledge_base_name"] = knowledgeBaseName
	}
	id := 2
	raw, _, err := c.post(ctx, rpcRequest{
		JSONRPC: "2.0", ID: &id, Method: "tools/call",
		Params: map[string]any{"name": "reindex_status", "arguments": args},
	}, session, protocol, id)
	if err != nil {
		return nil, err
	}
	return decodeToolResult(raw)
}

func (c *Client) initialize(ctx context.Context) (session, protocol string, err error) {
	id := 1
	raw, headers, err := c.post(ctx, rpcRequest{
		JSONRPC: "2.0", ID: &id, Method: "initialize",
		Params: map[string]any{
			"protocolVersion": protocolVersion,
			"capabilities":    map[string]any{},
			"clientInfo":      map[string]string{"name": "kbm-flow", "version": version.Version},
		},
	}, "", "", id)
	if err != nil {
		return "", "", err
	}
	var init initializeResult
	if err := json.Unmarshal(raw, &init); err != nil {
		return "", "", fmt.Errorf("decode mcp initialize: %w", err)
	}
	protocol = init.ProtocolVersion
	if protocol == "" {
		protocol = protocolVersion
	}
	session = headers.Get("Mcp-Session-Id")
	if _, _, err := c.post(ctx, rpcRequest{
		JSONRPC: "2.0", Method: "notifications/initialized", Params: map[string]any{},
	}, session, protocol, 0); err != nil {
		return "", "", err
	}
	return session, protocol, nil
}

func (c *Client) post(ctx context.Context, payload any, session, protocol string, wantID int) (json.RawMessage, http.Header, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, nil, fmt.Errorf("encode mcp request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, nil, fmt.Errorf("build mcp request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	if session != "" {
		req.Header.Set("Mcp-Session-Id", session)
	}
	if protocol != "" {
		req.Header.Set("Mcp-Protocol-Version", protocol)
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("mcp request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	headers := resp.Header.Clone()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, headers, fmt.Errorf("read mcp response: %w", err)
	}
	if len(data) > maxResponseBytes {
		return nil, headers, fmt.Errorf("mcp response exceeds %d bytes", maxResponseBytes)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet := strings.TrimSpace(string(data))
		if len(snippet) > 200 {
			snippet = snippet[:200]
		}
		if snippet != "" {
			return nil, headers, fmt.Errorf("mcp server HTTP %d: %s", resp.StatusCode, snippet)
		}
		return nil, headers, fmt.Errorf("mcp server HTTP %d", resp.StatusCode)
	}
	if wantID == 0 {
		return nil, headers, nil
	}
	result, err := decodeRPCResponse(data, resp.Header.Get("Content-Type"), wantID)
	if err != nil {
		return nil, headers, err
	}
	return result, headers, nil
}

func decodeRPCResponse(data []byte, contentType string, wantID int) (json.RawMessage, error) {
	var candidates [][]byte
	if strings.Contains(strings.ToLower(contentType), "text/event-stream") {
		candidates = sseDataMessages(data)
	} else {
		candidates = [][]byte{data}
	}
	for _, candidate := range candidates {
		var msg rpcResponse
		if err := json.Unmarshal(candidate, &msg); err != nil {
			continue
		}
		if !rpcIDMatches(msg.ID, wantID) {
			continue
		}
		if msg.Error != nil {
			return nil, fmt.Errorf("mcp error %d: %s", msg.Error.Code, msg.Error.Message)
		}
		if len(msg.Result) == 0 {
			return nil, fmt.Errorf("mcp response missing result")
		}
		return msg.Result, nil
	}
	return nil, fmt.Errorf("mcp response did not contain JSON-RPC result %d", wantID)
}

func rpcIDMatches(raw json.RawMessage, wantID int) bool {
	id, err := strconv.Atoi(strings.Trim(strings.TrimSpace(string(raw)), `"`))
	return err == nil && id == wantID
}

func sseDataMessages(data []byte) [][]byte {
	var out [][]byte
	var lines []string
	flush := func() {
		if len(lines) == 0 {
			return
		}
		out = append(out, []byte(strings.Join(lines, "\n")))
		lines = nil
	}
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSuffix(raw, "\r")
		if line == "" {
			flush()
			continue
		}
		if value, ok := strings.CutPrefix(line, "data:"); ok {
			value = strings.TrimPrefix(value, " ")
			lines = append(lines, value)
		}
	}
	flush()
	return out
}

func decodeToolResult(raw json.RawMessage) (json.RawMessage, error) {
	var result toolCallResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, fmt.Errorf("decode mcp tool result: %w", err)
	}
	if result.IsError {
		text := firstToolText(result.Content)
		if text == "" {
			text = "tool reported an error"
		}
		return nil, fmt.Errorf("reindex_status failed: %s", text)
	}
	if len(result.StructuredContent) > 0 && json.Valid(result.StructuredContent) {
		return result.StructuredContent, nil
	}
	text := firstToolText(result.Content)
	if text == "" {
		return nil, fmt.Errorf("reindex_status returned no content")
	}
	if !json.Valid([]byte(text)) {
		return nil, fmt.Errorf("reindex_status returned non-JSON text")
	}
	return json.RawMessage(text), nil
}

func firstToolText(content []toolContent) string {
	for _, item := range content {
		if item.Type == "text" && strings.TrimSpace(item.Text) != "" {
			return item.Text
		}
	}
	return ""
}

func (c *Client) closeSession(session string) {
	if session == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, c.Endpoint, nil)
	if err != nil {
		return
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	req.Header.Set("Mcp-Session-Id", session)
	resp, err := c.httpClient().Do(req)
	if err == nil && resp != nil {
		_ = resp.Body.Close()
	}
}
