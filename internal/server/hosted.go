package server

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/linguo2625469/workbuddy2api-panel/internal/upstream"
)

// Only server tools explicitly declared by the caller can be executed. Ordinary
// client functions, even ones with the same name, go back to the caller.
func (h *Handler) runHostedTools(r *http.Request, chat object, p *protocolReply, calls []*functionCall, turn int) bool {
	if turn >= 3 || len(calls) > 4 {
		p.fail(502, "tool_limit", "hosted tool round limit reached")
		return false
	}
	// Validate the entire batch before spending credits on the first call.
	searches, images := p.searchCount, 0
	if p.generatedImage {
		images++
	}
	for _, call := range calls {
		switch call.name {
		case "web_search":
			searches++
		case "image_generation":
			images++
		}
	}
	limit := number(p.hosted["web_search"]["max_uses"])
	if images > 1 || limit > 0 && searches > limit {
		p.fail(502, "tool_limit", "hosted tool usage limit reached")
		return false
	}
	var requested, results []any
	for _, call := range calls {
		if r.Context().Err() != nil || p.writeErr != nil {
			return false
		}
		var input object
		if json.Unmarshal([]byte(call.args.String()), &input) != nil || input == nil {
			p.fail(502, "tool_arguments", "missing tool arguments")
			return false
		}
		requested = append(requested, chatToolCall(call.id, call.name, call.args.String()))
		conf := p.hosted[call.name]
		var content string
		switch call.name {
		case "web_search":
			p.searchCount++
			query := strings.TrimSpace(str(input["query"]))
			id := "srvtoolu_" + randomHex(12)
			var index int
			if p.anthropic {
				index = p.open(object{"type": "server_tool_use", "id": id, "name": "web_search", "input": object{"query": query}})
				p.closeItem(index)
			} else {
				id = "ws_" + randomHex(12)
				index = p.open(object{"type": "web_search_call", "id": id, "status": "in_progress", "action": object{"type": "search", "query": query}})
				p.emit("response.web_search_call.in_progress", object{"item_id": id, "output_index": index})
				p.emit("response.web_search_call.searching", object{"item_id": id, "output_index": index})
			}
			if p.writeErr != nil || r.Context().Err() != nil {
				return false
			}
			res, fail := h.invokeTool(r, "web_search", object{"query": query})
			if fail != nil {
				p.fail(fail.status, fail.code, fail.message)
				return false
			}
			hits, _ := res["results"].([]upstream.SearchResult)
			sources := make([]object, 0, len(hits))
			for _, hit := range hits {
				if p.anthropic {
					sources = append(sources, object{"type": "web_search_result", "url": hit.URL, "title": hit.Title, "cited_text": hit.Snippet})
				} else {
					sources = append(sources, object{"type": "url", "url": hit.URL})
				}
			}
			if p.anthropic {
				index = p.open(object{"type": "web_search_tool_result", "tool_use_id": id, "content": sources})
			} else {
				obj(p.output[index]["action"])["sources"] = sources
				p.emit("response.web_search_call.completed", object{"item_id": id, "output_index": index})
			}
			p.closeItem(index)
			content = jsonText(hits)
		case "image_generation":
			p.generatedImage = true
			id := "ig_" + randomHex(12)
			index := p.open(object{"id": id, "type": "image_generation_call", "status": "in_progress", "result": nil})
			p.emit("response.image_generation_call.in_progress", object{"item_id": id, "output_index": index})
			args := object{"prompt": input["prompt"], "model": conf["model"], "size": conf["size"], "quality": conf["quality"], "response_format": "b64_json"}
			if p.writeErr != nil || r.Context().Err() != nil {
				return false
			}
			res, fail := h.invokeTool(r, "generate_image", args)
			if fail != nil {
				p.fail(fail.status, fail.code, fail.message)
				return false
			}
			p.output[index]["result"] = obj(items(res["data"])[0])["b64_json"]
			p.emit("response.image_generation_call.completed", object{"item_id": id, "output_index": index})
			p.closeItem(index)
			content = `{"status":"completed","image_returned_to_client":true}`
		}
		results = append(results, object{"role": "tool", "tool_call_id": call.id, "content": content})
	}
	assistant := object{"role": "assistant", "content": p.turnText.String(), "tool_calls": requested}
	if p.turnThinking.Len() > 0 {
		assistant["reasoning_content"] = p.turnThinking.String()
	}
	chat["messages"] = append(append(items(chat["messages"]), assistant), results...)
	delete(chat, "tool_choice")
	// Remove exhausted tools from the follow-up request so the model can answer
	// without trying the same forced choice a second time.
	var remaining []any
	for _, raw := range items(chat["tools"]) {
		name := str(obj(obj(raw)["function"])["name"])
		limit := number(p.hosted[name]["max_uses"])
		if (name == "image_generation" && p.generatedImage) || (name == "web_search" && limit > 0 && p.searchCount >= limit) {
			continue
		}
		remaining = append(remaining, raw)
	}
	if len(remaining) == 0 {
		delete(chat, "tools")
	} else {
		chat["tools"] = remaining
	}
	return p.writeErr == nil && r.Context().Err() == nil
}
