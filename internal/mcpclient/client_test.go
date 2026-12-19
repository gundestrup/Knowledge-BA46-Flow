package mcpclient

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func jsonResponse(status int, body string, headers map[string]string) *http.Response {
	h := http.Header{"Content-Type": []string{"application/json"}}
	for k, v := range headers {
		h.Set(k, v)
	}
	return &http.Response{
		StatusCode: status, Status: http.StatusText(status),
		Header: h, Body: io.NopCloser(strings.NewReader(body)),
	}
}

func TestReindexStatusPerformsMcpHandshake(t *testing.T) {
	step := 0
	var seenSession, seenProtocol string
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/mcp" {
			t.Fatalf("path = %q, want /mcp", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer secret-token" {
			t.Fatalf("Authorization = %q", got)
		}
		switch r.Method {
		case http.MethodDelete:
			if r.Header.Get("Mcp-Session-Id") != "sess-1" {
				t.Fatalf("DELETE session header = %q", r.Header.Get("Mcp-Session-Id"))
			}
			return jsonResponse(http.StatusNoContent, "", nil), nil
		case http.MethodPost:
			var req rpcRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatal(err)
			}
			step++
			switch step {
			case 1:
				if req.Method != "initialize" {
					t.Fatalf("first method = %q", req.Method)
				}
				if r.Header.Get("Accept") != "application/json, text/event-stream" {
					t.Fatalf("Accept = %q", r.Header.Get("Accept"))
				}
				return jsonResponse(http.StatusOK,
					`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-06-18"}}`,
					map[string]string{"Mcp-Session-Id": "sess-1"}), nil
			case 2:
				if req.Method != "notifications/initialized" || req.ID != nil {
					t.Fatalf("notification = %+v", req)
				}
				if r.Header.Get("Mcp-Session-Id") != "sess-1" {
					t.Fatalf("notification session = %q", r.Header.Get("Mcp-Session-Id"))
				}
				return jsonResponse(http.StatusAccepted, "", nil), nil
			case 3:
				if req.Method != "tools/call" {
					t.Fatalf("method = %q", req.Method)
				}
				seenSession = r.Header.Get("Mcp-Session-Id")
				seenProtocol = r.Header.Get("Mcp-Protocol-Version")
				params, _ := req.Params.(map[string]any)
				if params["name"] != "reindex_status" {
					t.Fatalf("tool name = %v", params["name"])
				}
				args, _ := params["arguments"].(map[string]any)
				if args["knowledge_base_name"] != "shelf" || args["model_name"] != "model-x" {
					t.Fatalf("arguments = %+v", args)
				}
				body := "event: message\n" +
					`data: {"jsonrpc":"2.0","id":2,"result":{"content":[{"type":"text","text":"{\"model_id\":\"embed-model\",\"write_lock\":{\"held\":true}}"}]}}` + "\n\n"
				return &http.Response{
					StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"text/event-stream"}},
					Body: io.NopCloser(strings.NewReader(body)),
				}, nil
			}
		}
		t.Fatalf("unexpected MCP request step=%d method=%s", step, r.Method)
		return nil, nil
	})
	client := New("http://mcp.test/mcp", "secret-token")
	client.HTTPClient = &http.Client{Transport: transport}
	raw, err := client.ReindexStatus(context.Background(), "model-x", "shelf")
	if err != nil {
		t.Fatal(err)
	}
	var status struct {
		ModelID   string `json:"model_id"`
		WriteLock struct {
			Held bool `json:"held"`
		} `json:"write_lock"`
	}
	if err := json.Unmarshal(raw, &status); err != nil {
		t.Fatal(err)
	}
	if status.ModelID != "embed-model" || !status.WriteLock.Held {
		t.Fatalf("status = %+v", status)
	}
	if seenSession != "sess-1" || seenProtocol != "2025-06-18" {
		t.Fatalf("session=%q protocol=%q", seenSession, seenProtocol)
	}
	if step != 3 {
		t.Fatalf("steps = %d, want initialize + initialized + tools/call", step)
	}
}

func TestNewAndClientDefaults(t *testing.T) {
	client := New("http://mcp.test/mcp", "token")
	if client.Endpoint != "http://mcp.test/mcp" || client.Token != "token" || client.HTTPClient == nil {
		t.Fatalf("New client = %+v", client)
	}
	if client.HTTPClient.Timeout != defaultTimeout {
		t.Fatalf("timeout = %v, want %v", client.HTTPClient.Timeout, defaultTimeout)
	}
	fallback := &Client{}
	if got := fallback.httpClient(); got == nil || got.Timeout != defaultTimeout {
		t.Fatalf("fallback http client = %+v", got)
	}
}

func TestReindexStatusRequiresEndpoint(t *testing.T) {
	if _, err := New("   ", "token").ReindexStatus(context.Background(), "", ""); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("empty endpoint error = %v", err)
	}
}

func TestDecodeRPCResponseBranches(t *testing.T) {
	if got, err := decodeRPCResponse([]byte(`{"jsonrpc":"2.0","id":2,"result":{"ok":true}}`), "application/json", 2); err != nil || string(got) != `{"ok":true}` {
		t.Fatalf("plain result = %q, %v", got, err)
	}
	sse := "event: message\ndata: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/progress\"}\n\ndata: {\"jsonrpc\":\"2.0\",\"id\":2,\"result\":{\"ok\":true}}\n\n"
	if got, err := decodeRPCResponse([]byte(sse), "text/event-stream", 2); err != nil || string(got) != `{"ok":true}` {
		t.Fatalf("SSE result = %q, %v", got, err)
	}
	if _, err := decodeRPCResponse([]byte(`{"jsonrpc":"2.0","id":2,"error":{"code":-32601,"message":"no tool"}}`), "application/json", 2); err == nil || !strings.Contains(err.Error(), "mcp error -32601: no tool") {
		t.Fatalf("rpc error = %v", err)
	}
	if _, err := decodeRPCResponse([]byte(`{"jsonrpc":"2.0","id":1,"result":{}}`), "application/json", 2); err == nil || !strings.Contains(err.Error(), "did not contain") {
		t.Fatalf("id mismatch error = %v", err)
	}
	if _, err := decodeRPCResponse([]byte(`{"jsonrpc":"2.0","id":2}`), "application/json", 2); err == nil || !strings.Contains(err.Error(), "missing result") {
		t.Fatalf("missing result error = %v", err)
	}
	if _, err := decodeRPCResponse([]byte(`not json`), "application/json", 2); err == nil {
		t.Fatal("malformed response accepted")
	}
}

func TestDecodeToolResultBranches(t *testing.T) {
	if got, err := decodeToolResult(json.RawMessage(`{"structuredContent":{"ok":1}}`)); err != nil || string(got) != `{"ok":1}` {
		t.Fatalf("structured result = %q, %v", got, err)
	}
	if got, err := decodeToolResult(json.RawMessage(`{"content":[{"type":"text","text":"{\"ok\":2}"}]}`)); err != nil || string(got) != `{"ok":2}` {
		t.Fatalf("text result = %q, %v", got, err)
	}
	cases := map[string]struct {
		raw  string
		want string
	}{
		"tool error":       {`{"content":[{"type":"text","text":"KB_NOT_FOUND"}],"isError":true}`, "reindex_status failed: KB_NOT_FOUND"},
		"empty tool error": {`{"content":[],"isError":true}`, "tool reported an error"},
		"no content":       {`{"content":[]}`, "returned no content"},
		"non JSON text":    {`{"content":[{"type":"text","text":"not json"}]}`, "returned non-JSON text"},
		"malformed result": {`not json`, "decode mcp tool result"},
	}
	for name, tc := range cases {
		if _, err := decodeToolResult(json.RawMessage(tc.raw)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error = %v, want %q", name, err, tc.want)
		}
	}
}

func TestInitializeProtocolFallbackAndOversizedResponse(t *testing.T) {
	step := 0
	var protocolHeader string
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		step++
		switch step {
		case 1:
			return jsonResponse(http.StatusOK, `{"jsonrpc":"2.0","id":1,"result":{}}`, map[string]string{"Mcp-Session-Id": "s"}), nil
		case 2:
			protocolHeader = r.Header.Get("Mcp-Protocol-Version")
			return jsonResponse(http.StatusAccepted, "", nil), nil
		default:
			return jsonResponse(http.StatusOK, `{"jsonrpc":"2.0","id":2,"result":{"content":[{"type":"text","text":"{\"ok\":true}"}]}}`, nil), nil
		}
	})
	client := New("http://mcp.test/mcp", "token")
	client.HTTPClient = &http.Client{Transport: transport}
	if _, err := client.ReindexStatus(context.Background(), "", ""); err != nil {
		t.Fatal(err)
	}
	if protocolHeader != protocolVersion {
		t.Fatalf("fallback protocol header = %q, want %q", protocolHeader, protocolVersion)
	}

	big := New("http://mcp.test/mcp", "token")
	big.HTTPClient = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}},
			Body: io.NopCloser(strings.NewReader(strings.Repeat("x", maxResponseBytes+1))),
		}, nil
	})}
	if _, err := big.ReindexStatus(context.Background(), "", ""); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("oversized response error = %v", err)
	}
}

func TestReindexStatusReportsHTTPAndToolErrors(t *testing.T) {
	t.Run("http error", func(t *testing.T) {
		client := &Client{
			Endpoint: "http://mcp.test/mcp", Token: "secret-token",
			HTTPClient: &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				return jsonResponse(http.StatusUnauthorized, "unauthorized", nil), nil
			})},
		}
		_, err := client.ReindexStatus(context.Background(), "", "")
		if err == nil || !strings.Contains(err.Error(), "HTTP 401") {
			t.Fatalf("error = %v, want HTTP 401", err)
		}
	})

	t.Run("tool error", func(t *testing.T) {
		step := 0
		client := &Client{
			Endpoint: "http://mcp.test/mcp", Token: "secret-token",
			HTTPClient: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if r.Method == http.MethodDelete {
					return jsonResponse(http.StatusNoContent, "", nil), nil
				}
				step++
				switch step {
				case 1:
					return jsonResponse(http.StatusOK,
						`{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-06-18"}}`,
						map[string]string{"Mcp-Session-Id": "sess-1"}), nil
				case 2:
					return jsonResponse(http.StatusAccepted, "", nil), nil
				default:
					return jsonResponse(http.StatusOK,
						`{"jsonrpc":"2.0","id":2,"result":{"content":[{"type":"text","text":"KB_NOT_FOUND"}],"isError":true}}`,
						nil), nil
				}
			})},
		}
		_, err := client.ReindexStatus(context.Background(), "", "missing")
		if err == nil || !strings.Contains(err.Error(), "reindex_status failed: KB_NOT_FOUND") {
			t.Fatalf("error = %v", err)
		}
	})
}
