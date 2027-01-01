package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/linguo2625469/workbuddy2api-panel/internal/reqlog"
)

// Stateless Streamable HTTP: requests get a JSON reply, notifications a 202.
const mcpVersion = "2025-06-18"

func mcpTools() []object {
	s := object{"type": "string"}
	n := object{"type": "integer", "minimum": 1}
	tool := func(name, description string, properties object, required ...string) object {
		schema := object{"type": "object", "properties": properties, "additionalProperties": false}
		if len(required) > 0 {
			schema["required"] = required
		}
		return object{"name": name, "description": description, "inputSchema": schema}
	}
	return []object{
		tool("web_search", "Search the web for sources and snippets.", object{"query": s, "max_results": n}, "query"),
		tool("web_fetch", "Fetch a public web page as Markdown.", object{"url": s}, "url"),
		tool("list_generation_models", "List available image and video models and regions.", object{}),
		tool("generate_image", "Generate one image and return its URL. Uses account credits.", object{"model": s, "prompt": s, "size": s, "quality": s}, "prompt"),
		tool("edit_image", "Edit an image from a URL or data URL. Uses account credits.", object{"model": s, "prompt": s, "image": s, "size": s, "quality": s}, "prompt", "image"),
		tool("generate_video", "Submit one video job. Uses credits; poll get_video_task using the returned ID.", object{"model": s, "prompt": s, "image": s, "last_image": s, "seconds": n, "resolution": s, "aspect_ratio": s, "enable_audio": object{"type": "boolean"}}, "prompt"),
		tool("get_video_task", "Check an existing video job by ID.", object{"task_id": s}, "task_id"),
	}
}

func (h *Handler) mcp(w http.ResponseWriter, r *http.Request) {
	if origin := r.Header.Get("Origin"); origin != "" {
		u, err := url.Parse(origin)
		if err != nil || u.Scheme != "http" && u.Scheme != "https" || !strings.EqualFold(u.Host, r.Host) || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || len(r.Header.Values("Origin")) != 1 {
			http.Error(w, "origin not allowed", 403)
			return
		}
	}
	if header := r.Header.Get("MCP-Protocol-Version"); header != "" && !supportedMCP(header) {
		http.Error(w, "unsupported MCP protocol version", 400)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	var packet struct {
		Version string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id"`
		Method  string          `json:"method"`
		Params  object          `json:"params"`
	}
	fail := func(code int, msg string) {
		if tr := requestTraceFrom(r); tr != nil {
			tr.stat = &chatStat{model: "mcp", outcome: reqlog.OutcomeHTTPError}
		}
		writeJSON(w, 200, object{"jsonrpc": "2.0", "id": packet.ID, "error": object{"code": code, "message": msg}})
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32<<20))
	if err != nil || !json.Valid(raw) {
		fail(-32700, "parse error")
		return
	}
	if json.Unmarshal(raw, &packet) != nil || packet.Version != "2.0" || packet.Method == "" {
		packet.ID = nil
		fail(-32600, "invalid request")
		return
	}
	if packet.ID == nil {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if _, err := strconv.ParseInt(string(packet.ID), 10, 64); err != nil && packet.ID[0] != '"' {
		packet.ID = nil
		fail(-32600, "invalid request ID")
		return
	}
	var result object
	switch packet.Method {
	case "initialize":
		v := str(packet.Params["protocolVersion"])
		if !supportedMCP(v) {
			v = mcpVersion
		}
		result = object{"protocolVersion": v, "capabilities": object{"tools": object{"listChanged": false}}, "serverInfo": object{"name": ServiceName, "version": h.cfg.Version}}
	case "ping":
		result = object{}
	case "tools/list":
		result = object{"tools": mcpTools()}
	case "tools/call":
		name := str(packet.Params["name"])
		args := obj(packet.Params["arguments"])
		if args == nil && packet.Params["arguments"] != nil {
			fail(-32602, "arguments must be an object")
			return
		}
		if args == nil {
			args = object{}
		}
		var schema object
		for _, t := range mcpTools() {
			if t["name"] == name {
				schema = obj(t["inputSchema"])
				break
			}
		}
		if schema == nil {
			fail(-32602, "unknown tool")
			return
		}
		required, _ := schema["required"].([]string)
		for _, key := range required {
			if strings.TrimSpace(str(args[key])) == "" {
				fail(-32602, "missing "+key)
				return
			}
		}
		for k, v := range args {
			valid := false
			switch obj(obj(schema["properties"])[k])["type"] {
			case "string":
				_, valid = v.(string)
			case "integer":
				valid = number(v) > 0 && float64(number(v)) == v
			case "boolean":
				_, valid = v.(bool)
			}
			if !valid {
				fail(-32602, "invalid argument: "+k)
				return
			}
		}
		data, problem := h.invokeTool(r, name, args)
		if problem != nil {
			if tr := requestTraceFrom(r); tr != nil {
				if tr.stat == nil {
					tr.stat = &chatStat{model: name}
				}
				tr.stat.outcome = reqlog.OutcomeHTTPError
			}
			result = object{"isError": true, "content": []object{{"type": "text", "text": problem.message}}}
		} else {
			result = object{"isError": false, "structuredContent": data, "content": []object{{"type": "text", "text": jsonText(data)}}}
		}
	default:
		fail(-32601, "method not found")
		return
	}
	writeJSON(w, 200, object{"jsonrpc": "2.0", "id": packet.ID, "result": result})
}

func supportedMCP(v string) bool {
	return v == "2025-03-26" || v == mcpVersion || v == "2025-11-25"
}
