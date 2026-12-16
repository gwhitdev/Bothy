package bothy

import (
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
)

// The MCP server uses Streamable HTTP with JSON replies and no session.
var mcpVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26"}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

func (a *App) serveMCP(w http.ResponseWriter, r *http.Request) {
	fail := func(status, code int, id json.RawMessage, msg string) {
		if id == nil {
			id = json.RawMessage("null")
		}
		sendJSON(w, status, map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": code, "message": msg}})
	}
	c, err := a.machineCtx(w, r)
	if err != nil {
		fail(401, -32001, nil, err.Error())
		return
	}
	defer c.finish(false)
	if v := r.Header.Get("MCP-Protocol-Version"); v != "" && !slices.Contains(mcpVersions, v) {
		fail(400, -32600, nil, "This protocol version is not supported.")
		return
	}
	b, err := readJSON(r)
	if err != nil {
		p := a.problem(r, err)
		fail(p.Status, -32600, nil, p.Message)
		return
	}
	if !json.Valid(b) {
		fail(400, -32700, nil, "The request is not JSON.")
		return
	}
	var q rpcRequest
	if err := json.Unmarshal(b, &q); err != nil || q.JSONRPC != "2.0" || q.Method == "" {
		fail(400, -32600, nil, "The request is not JSON-RPC 2.0.")
		return
	}
	if q.ID == nil { // A notification gets no reply.
		w.WriteHeader(http.StatusAccepted)
		return
	}
	reply := func(v any) { sendJSON(w, 200, map[string]any{"jsonrpc": "2.0", "id": q.ID, "result": v}) }
	switch q.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		json.Unmarshal(q.Params, &p)
		if !slices.Contains(mcpVersions, p.ProtocolVersion) {
			p.ProtocolVersion = mcpVersions[0]
		}
		reply(map[string]any{"protocolVersion": p.ProtocolVersion, "capabilities": map[string]any{"tools": map[string]any{}},
			"serverInfo": map[string]any{"name": a.cfg.Name, "version": "1"}})
	case "ping":
		reply(map[string]any{})
	case "tools/list":
		tools := []any{}
		for _, x := range a.visible(c) {
			about := x.about
			if x.askHuman {
				about += " A person must approve each call. The reply gives an approval id. Use check_approval to read the result."
			}
			tools = append(tools, map[string]any{"name": x.name, "title": x.title(), "description": about, "inputSchema": schemaOf(x.fields),
				"annotations": map[string]any{"readOnlyHint": x.reads, "destructiveHint": x.askHuman}})
		}
		reply(map[string]any{"tools": tools})
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		json.Unmarshal(q.Params, &p)
		x := a.actions[p.Name]
		if x == nil || x.humansOnly {
			fail(200, -32602, q.ID, "This tool does not exist.")
			return
		}
		if string(p.Arguments) == "null" {
			p.Arguments = nil
		}
		out, err := a.do(c, x, func() (reflect.Value, error) { return x.fromJSON(p.Arguments) })
		res := map[string]any{"result": out}
		if err != nil {
			res = map[string]any{"error": a.problem(r, err)}
		}
		txt, jerr := json.Marshal(res)
		if jerr != nil {
			fail(200, -32603, q.ID, "The result cannot be JSON.")
			return
		}
		reply(map[string]any{"content": []any{map[string]any{"type": "text", "text": string(txt)}}, "structuredContent": res, "isError": err != nil})
	default:
		fail(200, -32601, q.ID, "This method does not exist.")
	}
}
