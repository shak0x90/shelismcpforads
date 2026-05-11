// Package mcp implements a minimal Model Context Protocol server over HTTP.
//
// Protocol: JSON-RPC 2.0, transport: Streamable HTTP (single POST endpoint).
// Supports the three methods Claude clients actually need: initialize,
// tools/list, tools/call. Notifications (no id) are accepted and ignored.
//
// No external SDK — keeping the dependency surface zero so it'll still
// compile and run years from now regardless of MCP library churn.
package mcp

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
)

// ProtocolVersion is what we advertise during initialize.
// If the client sends a newer one, we echo theirs (best-effort negotiation).
const ProtocolVersion = "2024-11-05"

// Server holds the tool registry and HTTP handler state.
type Server struct {
	Name    string
	Version string

	mu    sync.RWMutex
	tools map[string]*Tool
	order []string // preserves registration order for /tools/list
}

// Tool is one callable exposed to MCP clients.
type Tool struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	InputSchema map[string]any         `json:"inputSchema"`
	Handler     ToolHandler            `json:"-"`
}

// ToolHandler runs a tool and returns either text content or an error.
// Return the result as a string (typically JSON-stringified) — MCP clients
// render it as the tool's textual output.
type ToolHandler func(args map[string]any) (string, error)

// NewServer creates an empty registry.
func NewServer(name, version string) *Server {
	return &Server{
		Name:    name,
		Version: version,
		tools:   map[string]*Tool{},
	}
}

// Register adds a tool. Re-registering the same name replaces it.
func (s *Server) Register(t *Tool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.tools[t.Name]; !exists {
		s.order = append(s.order, t.Name)
	}
	s.tools[t.Name] = t
}

// JSON-RPC 2.0 message types.

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"` // null id = notification (no response)
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

// JSON-RPC standard error codes.
const (
	errParse      = -32700
	errInvalidReq = -32600
	errMethod     = -32601
	errParams     = -32602
	errInternal   = -32603
)

// ServeHTTP makes Server implement http.Handler.
// Mount it at any path you like (e.g. POST /mcp).
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		// MCP Streamable HTTP also allows GET for server-initiated SSE; we don't need it.
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req rpcRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, nil, errParse, "parse error: "+err.Error())
		return
	}
	if req.JSONRPC != "2.0" {
		writeError(w, req.ID, errInvalidReq, "jsonrpc must be 2.0")
		return
	}

	// Notifications (no id) get no response body.
	isNotif := len(req.ID) == 0 || string(req.ID) == "null"

	result, rpcErr := s.dispatch(req)
	if isNotif {
		w.WriteHeader(http.StatusAccepted)
		return
	}

	resp := rpcResponse{JSONRPC: "2.0", ID: req.ID}
	if rpcErr != nil {
		resp.Error = rpcErr
	} else {
		resp.Result = result
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) dispatch(req rpcRequest) (any, *rpcError) {
	switch req.Method {
	case "initialize":
		return s.handleInitialize(req.Params)
	case "notifications/initialized":
		// Client tells us it's ready. Nothing to do.
		return nil, nil
	case "tools/list":
		return s.handleToolsList()
	case "tools/call":
		return s.handleToolsCall(req.Params)
	case "ping":
		return map[string]any{}, nil
	default:
		return nil, &rpcError{Code: errMethod, Message: "method not supported: " + req.Method}
	}
}

func (s *Server) handleInitialize(params json.RawMessage) (any, *rpcError) {
	var p struct {
		ProtocolVersion string `json:"protocolVersion"`
		ClientInfo      struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"clientInfo"`
	}
	_ = json.Unmarshal(params, &p) // tolerant — empty params are fine

	negotiated := ProtocolVersion
	if p.ProtocolVersion != "" {
		// Echo the client's version — they'll fail fast if we don't support it.
		negotiated = p.ProtocolVersion
	}

	if p.ClientInfo.Name != "" {
		log.Printf("mcp: initialize from client=%s/%s protocol=%s", p.ClientInfo.Name, p.ClientInfo.Version, p.ProtocolVersion)
	}

	return map[string]any{
		"protocolVersion": negotiated,
		"capabilities": map[string]any{
			"tools": map[string]any{
				"listChanged": false,
			},
		},
		"serverInfo": map[string]any{
			"name":    s.Name,
			"version": s.Version,
		},
	}, nil
}

func (s *Server) handleToolsList() (any, *rpcError) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	tools := make([]map[string]any, 0, len(s.order))
	for _, name := range s.order {
		t := s.tools[name]
		tools = append(tools, map[string]any{
			"name":        t.Name,
			"description": t.Description,
			"inputSchema": t.InputSchema,
		})
	}
	return map[string]any{"tools": tools}, nil
}

func (s *Server) handleToolsCall(params json.RawMessage) (any, *rpcError) {
	var p struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, &rpcError{Code: errParams, Message: "invalid params: " + err.Error()}
	}
	if p.Name == "" {
		return nil, &rpcError{Code: errParams, Message: "tool name required"}
	}

	s.mu.RLock()
	t, ok := s.tools[p.Name]
	s.mu.RUnlock()
	if !ok {
		return nil, &rpcError{Code: errMethod, Message: "unknown tool: " + p.Name}
	}

	if p.Arguments == nil {
		p.Arguments = map[string]any{}
	}

	out, err := t.Handler(p.Arguments)
	if err != nil {
		// MCP convention: tool errors come back as isError=true content,
		// not JSON-RPC errors. This lets the model see and reason about the failure.
		return map[string]any{
			"isError": true,
			"content": []map[string]any{
				{"type": "text", "text": err.Error()},
			},
		}, nil
	}

	return map[string]any{
		"content": []map[string]any{
			{"type": "text", "text": out},
		},
	}, nil
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Printf("mcp: write response: %v", err)
	}
}

func writeError(w http.ResponseWriter, id json.RawMessage, code int, msg string) {
	resp := rpcResponse{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: code, Message: msg}}
	writeJSON(w, http.StatusOK, resp)
}

// stringArg pulls a string from MCP args, with optional default.
func StringArg(args map[string]any, key, def string) string {
	if v, ok := args[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return def
}

// IntArg pulls an int64 from MCP args. JSON numbers come through as float64.
func IntArg(args map[string]any, key string, def int64) int64 {
	if v, ok := args[key]; ok {
		switch t := v.(type) {
		case float64:
			return int64(t)
		case int:
			return int64(t)
		case int64:
			return t
		case string:
			var n int64
			fmt.Sscan(t, &n)
			return n
		}
	}
	return def
}

// SliceArg pulls a []string from MCP args, accepting either []any or comma-string.
func SliceArg(args map[string]any, key string) []string {
	v, ok := args[key]
	if !ok || v == nil {
		return nil
	}
	switch t := v.(type) {
	case []any:
		out := make([]string, 0, len(t))
		for _, item := range t {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	case string:
		if t == "" {
			return nil
		}
		// allow "a,b,c" as a convenience
		return splitCSV(t)
	}
	return nil
}

// MapArg pulls a map[string]any directly.
func MapArg(args map[string]any, key string) map[string]any {
	if v, ok := args[key]; ok {
		if m, ok := v.(map[string]any); ok {
			return m
		}
	}
	return nil
}

func splitCSV(s string) []string {
	out := []string{}
	cur := ""
	for i := 0; i < len(s); i++ {
		if s[i] == ',' {
			if cur != "" {
				out = append(out, trim(cur))
			}
			cur = ""
			continue
		}
		cur += string(s[i])
	}
	if cur != "" {
		out = append(out, trim(cur))
	}
	return out
}

func trim(s string) string {
	start, end := 0, len(s)
	for start < end && (s[start] == ' ' || s[start] == '\t') {
		start++
	}
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t') {
		end--
	}
	return s[start:end]
}
