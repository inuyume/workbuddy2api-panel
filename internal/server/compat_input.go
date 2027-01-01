package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"
)

// An object is always an ordinary map, including when decoded by encoding/json.
type object = map[string]any

func obj(v any) object  { m, _ := v.(object); return m }
func items(v any) []any { a, _ := v.([]any); return a }
func str(v any) string  { s, _ := v.(string); return s }
func number(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case int64:
		return int(n)
	}
	return 0
}

func jsonText(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func readObject(r io.Reader) (object, error) {
	var data object
	dec := json.NewDecoder(r)
	if dec.Decode(&data) != nil || data == nil || dec.Decode(new(any)) != io.EOF {
		return nil, errors.New("expected a single JSON object")
	}
	return data, nil
}

// count_tokens is local: count text, instructions, schema and images, never an
// upstream request. This is an estimate, not an Anthropic tokenizer.
func (h *Handler) countTokens(w http.ResponseWriter, r *http.Request) {
	in, err := readObject(r.Body)
	if err != nil || len(items(in["messages"])) == 0 {
		writeMessagesError(w, 400, "invalid_request_error", "messages must be a non-empty array")
		return
	}
	var count func(any) int
	count = func(v any) int {
		switch x := v.(type) {
		case string:
			return (len(x) + utf8.RuneCountInString(x) + 5) / 6
		case []any:
			n := 0
			for _, part := range x {
				n += count(part)
			}
			return n
		case object:
			if x["type"] == "image" {
				return 1024
			}
			n := 0
			for k, value := range x {
				n += count(k) + count(value)
			}
			return n
		case nil:
			return 0
		}
		return 1
	}
	w.Header().Set("X-Token-Count-Estimated", "true")
	writeJSON(w, 200, object{"input_tokens": count(in["system"]) + count(in["messages"]) + count(in["tools"])})
}

func chatToolCall(id, name, arguments string) object {
	return object{"id": id, "type": "function", "function": object{"name": name, "arguments": arguments}}
}

// Both protocols carry a mixture of text, images and tool events. Tool results
// become standalone messages so that their IDs survive a round trip.
func convertMessage(role string, content any) ([]any, error) {
	switch role {
	case "user", "assistant", "system", "developer":
	default:
		return nil, fmt.Errorf("unsupported message role %q", role)
	}
	msg := object{"role": role}
	if text, ok := content.(string); ok {
		msg["content"] = text
		return []any{msg}, nil
	}
	var parts, calls, out []any
	var reasoning strings.Builder
	for _, item := range items(content) {
		b := obj(item)
		switch typ := str(b["type"]); typ {
		case "text", "input_text", "output_text":
			parts = append(parts, object{"type": "text", "text": str(b["text"])})
		case "image", "input_image":
			source := obj(b["source"])
			url := str(b["image_url"])
			if typ == "image" {
				url = str(source["url"])
				if source["type"] == "base64" && str(source["data"]) != "" {
					url = "data:" + str(source["media_type"]) + ";base64," + str(source["data"])
				}
			}
			if url == "" {
				return nil, errors.New("image requires a URL or base64 source")
			}
			image := object{"url": url}
			if detail := str(b["detail"]); detail != "" {
				image["detail"] = detail
			}
			parts = append(parts, object{"type": "image_url", "image_url": image})
		case "thinking":
			reasoning.WriteString(str(b["thinking"]))
		case "redacted_thinking", "server_tool_use":
			// Opaque metadata is not part of the user prompt.
		case "tool_use":
			if role != "assistant" || str(b["id"]) == "" || str(b["name"]) == "" || obj(b["input"]) == nil {
				return nil, errors.New("invalid tool_use block")
			}
			calls = append(calls, chatToolCall(str(b["id"]), str(b["name"]), jsonText(b["input"])))
		case "tool_result":
			if role != "user" || str(b["tool_use_id"]) == "" {
				return nil, errors.New("invalid tool_result block")
			}
			out = append(out, object{"role": "tool", "tool_call_id": b["tool_use_id"], "content": jsonText(b["content"])})
		case "web_search_tool_result":
			parts = append(parts, object{"type": "text", "text": jsonText(b["content"])})
		default:
			return nil, fmt.Errorf("unsupported content type %q", typ)
		}
	}
	if len(parts) > 0 {
		var text []string
		for _, part := range parts {
			if obj(part)["type"] == "text" {
				text = append(text, str(obj(part)["text"]))
			}
		}
		if len(text) == len(parts) {
			msg["content"] = strings.Join(text, "\n")
		} else {
			msg["content"] = parts
		}
	}
	if len(calls) > 0 {
		msg["tool_calls"] = calls
	}
	if reasoning.Len() > 0 {
		msg["reasoning_content"] = reasoning.String()
	}
	if len(msg) > 1 {
		out = append(out, msg)
	}
	if len(out) == 0 {
		return nil, errors.New("message content is empty or invalid")
	}
	return out, nil
}

func convertTurns(in object, anthropic bool) ([]any, error) {
	system, input := in["instructions"], in["input"]
	if anthropic {
		system, input = in["system"], in["messages"]
	}
	var turns []any
	if system != nil && system != "" {
		var err error
		turns, err = convertMessage("system", system)
		if err != nil {
			return nil, err
		}
	}
	if !anthropic {
		if in["background"] == true || in["conversation"] != nil {
			return nil, errors.New("stateful responses are not supported; resend input items")
		}
		if str(in["previous_response_id"]) != "" {
			return nil, errors.New("previous_response_id is not supported; resend the conversation as input items")
		}
		if s, ok := input.(string); ok {
			input = []any{object{"role": "user", "content": s}}
		}
	}
	if len(items(input)) == 0 {
		return nil, errors.New("missing messages or input")
	}
	start := len(turns)
	var pendingReasoning strings.Builder
	for _, v := range items(input) {
		m := obj(v)
		if !anthropic {
			switch typ := str(m["type"]); typ {
			case "", "message":
			case "reasoning":
				for _, part := range items(m["summary"]) {
					pendingReasoning.WriteString(str(obj(part)["text"]))
				}
				continue
			case "function_call":
				id, name := str(m["call_id"]), str(m["name"])
				if id == "" || name == "" {
					return nil, errors.New("function_call requires call_id and name")
				}
				call := chatToolCall(id, name, jsonText(m["arguments"]))
				// The common payload pipeline joins parallel function calls before pairing results.
				turn := object{"role": "assistant", "tool_calls": []any{call}}
				if pendingReasoning.Len() > 0 {
					turn["reasoning_content"] = pendingReasoning.String()
					pendingReasoning.Reset()
				}
				turns = append(turns, turn)
				continue
			case "function_call_output":
				if str(m["call_id"]) == "" {
					return nil, errors.New("function_call_output requires call_id")
				}
				turns = append(turns, object{"role": "tool", "tool_call_id": m["call_id"], "content": jsonText(m["output"])})
				continue
			case "web_search_call", "image_generation_call":
				continue
			default:
				return nil, fmt.Errorf("unsupported input item %q", typ)
			}
		}
		messages, err := convertMessage(str(m["role"]), m["content"])
		if err != nil {
			return nil, err
		}
		if m["role"] == "assistant" && pendingReasoning.Len() > 0 {
			obj(messages[0])["reasoning_content"] = pendingReasoning.String()
			pendingReasoning.Reset()
		}
		turns = append(turns, messages...)
	}
	if len(turns) == start {
		return nil, errors.New("no conversation messages")
	}
	return turns, nil
}

func convertChat(in object, anthropic bool) (object, error) {
	if strings.TrimSpace(str(in["model"])) == "" {
		return nil, errors.New("model is required")
	}
	if _, ok := in["stream"].(bool); !ok && in["stream"] != nil {
		return nil, errors.New("stream must be boolean")
	}
	turns, err := convertTurns(in, anthropic)
	if err != nil {
		return nil, err
	}
	chat := object{"messages": turns}
	for _, key := range []string{"model", "stream", "max_tokens", "temperature", "top_p", "metadata", "conversation_id", "parallel_tool_calls", "reasoning_effort", "thinking", "prompt_cache_key"} {
		if v, ok := in[key]; ok {
			chat[key] = v
		}
	}
	if x := in["stop_sequences"]; x != nil {
		chat["stop"] = x
	}
	if obj(in["tool_choice"])["disable_parallel_tool_use"] == true {
		chat["parallel_tool_calls"] = false
	}
	if x := in["max_output_tokens"]; x != nil {
		chat["max_tokens"] = x
	}
	for _, key := range []string{"reasoning", "output_config"} {
		if effort := str(obj(in[key])["effort"]); effort != "" {
			chat["reasoning_effort"] = effort
		}
	}
	if format := obj(obj(in["text"])["format"]); format != nil {
		if format["type"] == "json_schema" {
			delete(format, "type")
			chat["response_format"] = object{"type": "json_schema", "json_schema": format}
		} else {
			chat["response_format"] = format
		}
	}
	return chat, nil
}

func toolChoice(choice any) string {
	if s, ok := choice.(string); ok {
		return s
	}
	c := obj(choice)
	switch typ := str(c["type"]); typ {
	case "any":
		return "required"
	case "function", "tool":
		return str(c["name"])
	case "web_search_preview":
		return "web_search"
	default:
		return typ
	}
}

func convertTools(in, chat object, anthropic bool) (map[string]object, error) {
	hosted := map[string]object{}
	var tools []any
	choice := toolChoice(in["tool_choice"])
	if choice == "none" {
		return hosted, nil
	}
	seen := map[string]bool{}
	if in["tools"] != nil && items(in["tools"]) == nil {
		return nil, errors.New("tools must be an array")
	}
	for _, v := range items(in["tools"]) {
		t := obj(v)
		kind, name := str(t["type"]), str(t["name"])
		schema := t["parameters"]
		if anthropic {
			schema = t["input_schema"]
		}
		desc := str(t["description"])
		serverTool := false
		switch {
		case kind == "web_search" || strings.HasPrefix(kind, "web_search_"):
			if n, ok := t["max_uses"]; ok && (number(n) < 1 || float64(number(n)) != n) {
				return nil, errors.New("max_uses must be a positive integer")
			}
			if t["allowed_domains"] != nil || t["blocked_domains"] != nil || t["filters"] != nil {
				return nil, errors.New("web_search domain filters are not supported")
			}
			name, desc = "web_search", "Search the web. Supply a short query."
			schema = stringToolSchema("query")
			serverTool = true
		case kind == "image_generation" && !anthropic:
			name, desc = "image_generation", "Generate one image from a detailed text prompt."
			schema = stringToolSchema("prompt")
			serverTool = true
		case kind == "function" || (anthropic && (kind == "" || kind == "custom")):
			if schema == nil {
				schema = object{"type": "object", "properties": object{}}
			}
		default:
			return nil, fmt.Errorf("unsupported tool type %q", kind)
		}
		if name == "" || seen[name] || obj(schema) == nil {
			return nil, errors.New("tool needs a unique name and an object schema")
		}
		seen[name] = true
		if choice != "" && choice != "auto" && choice != "required" && choice != name {
			continue
		}
		if serverTool {
			hosted[name] = t
		}
		fn := object{"name": name, "description": desc, "parameters": schema}
		if strict, ok := t["strict"].(bool); ok {
			fn["strict"] = strict
		}
		tools = append(tools, object{"type": "function", "function": fn})
	}
	if len(tools) > 0 {
		chat["tools"] = tools
		if choice != "" {
			chat["tool_choice"] = choice
		}
	} else if choice != "" && choice != "auto" {
		return nil, errors.New("tool_choice does not match a declared tool")
	}
	return hosted, nil
}

func stringToolSchema(name string) object {
	return object{"type": "object", "properties": object{name: object{"type": "string"}}, "required": []string{name}}
}
