package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/linguo2625469/workbuddy2api-panel/internal/reqlog"
)

// protocolReply owns one downstream exchange, including any hosted tool turns.
// Text goes straight to the client; only Responses needs completed text again
// in its final event. Function arguments may be interleaved by the upstream.
type protocolReply struct {
	trace                                  *requestTrace
	w                                      http.ResponseWriter
	anthropic, stream, started, failed     bool
	id, model                              string
	created                                int64
	seq                                    int
	writeErr                               error
	output                                 []object
	current                                *replyPart
	calls                                  map[int]*functionCall
	lastCall                               int
	activeCall                             *functionCall
	hosted                                 map[string]object
	turnUsage                              object
	searchCount                            int
	generatedImage                         bool
	parallel                               bool
	noTools                                bool
	stop                                   string
	input, outputTokens, cached, reasoning int
	turnText, turnThinking                 strings.Builder
}

type replyPart struct {
	index    int
	kind, id string
	text     strings.Builder
}

type functionCall struct {
	id, name  string
	args      strings.Builder
	fragments []string
	index     int
	itemID    string
}

func (p *protocolReply) emit(kind string, event object) {
	if !p.stream || p.writeErr != nil {
		return
	}
	event["type"] = kind
	if !p.anthropic {
		event["sequence_number"] = p.seq
		p.seq++
	}
	raw, err := json.Marshal(event)
	if err == nil {
		_, err = fmt.Fprintf(p.w, "event: %s\ndata: %s\n\n", kind, raw)
	}
	if err != nil {
		p.writeErr = err
		return
	}
	if f, ok := p.w.(http.Flusher); ok {
		f.Flush()
	}
}

func (p *protocolReply) usage() object {
	if p.anthropic {
		u := object{"input_tokens": max(0, p.input-p.cached), "output_tokens": p.outputTokens, "cache_read_input_tokens": p.cached}
		if p.searchCount > 0 {
			u["server_tool_use"] = object{"web_search_requests": p.searchCount}
		}
		return u
	}
	return object{"input_tokens": p.input, "output_tokens": p.outputTokens, "total_tokens": p.input + p.outputTokens,
		"input_tokens_details": object{"cached_tokens": p.cached}, "output_tokens_details": object{"reasoning_tokens": p.reasoning}}
}

func (p *protocolReply) response(status string) object {
	res := object{"object": "response", "id": p.id, "created_at": p.created, "status": status, "model": p.model,
		"output": p.output, "error": nil, "incomplete_details": nil, "usage": nil, "store": false, "parallel_tool_calls": p.parallel}
	if status != "in_progress" {
		res["usage"] = p.usage()
	}
	if status == "incomplete" {
		res["incomplete_details"] = object{"reason": "max_output_tokens"}
	}
	return res
}

func (p *protocolReply) message(stop any) object {
	return object{"id": p.id, "type": "message", "role": "assistant", "model": p.model, "content": p.output,
		"stop_reason": stop, "stop_sequence": nil, "usage": p.usage()}
}

func (p *protocolReply) start() {
	if p.started {
		return
	}
	p.started = true
	if !p.stream {
		return
	}
	p.w.Header().Set("Content-Type", "text/event-stream")
	p.w.Header().Set("Cache-Control", "no-cache")
	p.w.Header().Set("X-Accel-Buffering", "no")
	if p.anthropic {
		msg := p.message(nil)
		msg["usage"] = object{"input_tokens": 0, "output_tokens": 0}
		p.emit("message_start", object{"message": msg})
	} else {
		p.emit("response.created", object{"response": p.response("in_progress")})
		p.emit("response.in_progress", object{"response": p.response("in_progress")})
	}
}

func (p *protocolReply) fail(status int, code, msg string) {
	if p.failed {
		return
	}
	p.failed = true
	if p.trace != nil && p.trace.failure == "" {
		p.trace.failure = code
	}
	if !p.started || !p.stream {
		if p.anthropic {
			kind := "api_error"
			switch status {
			case 400:
				kind = "invalid_request_error"
			case 401:
				kind = "authentication_error"
			case 403:
				kind = "permission_error"
			case 413:
				kind = "request_too_large"
			case 429:
				kind = "rate_limit_error"
			case 503:
				kind = "overloaded_error"
			}
			writeMessagesError(p.w, status, kind, msg)
		} else {
			writeOpenAIError(p.w, status, code, msg)
		}
		return
	}
	if p.anthropic {
		p.emit("error", object{"error": object{"type": "api_error", "message": msg}})
	} else {
		res := p.response("failed")
		res["error"] = object{"code": code, "message": msg}
		p.emit("response.failed", object{"response": res})
	}
}

// A Messages block and a Responses output item both have a stable index from
// the first event to the final object. Opening reserves that index exactly once.
func (p *protocolReply) open(item object) int {
	p.start()
	i := len(p.output)
	p.output = append(p.output, item)
	if p.anthropic {
		p.emit("content_block_start", object{"index": i, "content_block": item})
	} else {
		p.emit("response.output_item.added", object{"output_index": i, "item": item})
	}
	return i
}

func (p *protocolReply) closeItem(index int) {
	if p.anthropic {
		p.emit("content_block_stop", object{"index": index})
		return
	}
	item := p.output[index]
	item["status"] = "completed"
	p.emit("response.output_item.done", object{"output_index": index, "item": item})
}

func (part *replyPart) event() object {
	e := object{"output_index": part.index, "item_id": part.id}
	if part.kind == "thinking" {
		e["summary_index"] = 0
	} else {
		e["content_index"] = 0
	}
	return e
}

func (part *replyPart) content(text string) object {
	if part.kind == "thinking" {
		return object{"type": "summary_text", "text": text}
	}
	return object{"type": "output_text", "text": text, "annotations": []any{}, "logprobs": []any{}}
}

func (part *replyPart) textEvent() string {
	if part.kind == "thinking" {
		return "response.reasoning_summary_text"
	}
	return "response.output_text"
}

func (p *protocolReply) partEvent(part *replyPart, phase string, content object) {
	kind := "response.content_part."
	if part.kind == "thinking" {
		kind = "response.reasoning_summary_part."
	}
	e := part.event()
	e["part"] = content
	p.emit(kind+phase, e)
}

func (p *protocolReply) text(kind, delta string) {
	if delta == "" {
		return
	}
	if p.current == nil || p.current.kind != kind {
		p.closeText()
		part := &replyPart{kind: kind}
		p.current = part
		if p.anthropic {
			part.index = p.open(object{"type": kind, kind: ""})
		} else {
			item := object{"status": "in_progress"}
			if kind == "thinking" {
				part.id = "rs_" + randomHex(12)
				item["type"], item["summary"] = "reasoning", []any{}
			} else {
				part.id = "msg_" + randomHex(12)
				item["type"], item["role"], item["content"] = "message", "assistant", []any{}
			}
			item["id"] = part.id
			part.index = p.open(item)
			p.partEvent(part, "added", part.content(""))
		}
	}
	part := p.current
	if !p.stream || !p.anthropic {
		part.text.WriteString(delta)
	}
	if len(p.hosted) > 0 {
		if kind == "text" {
			p.turnText.WriteString(delta)
		} else {
			p.turnThinking.WriteString(delta)
		}
	}
	if p.anthropic {
		p.emit("content_block_delta", object{"index": part.index, "delta": object{"type": kind + "_delta", kind: delta}})
	} else {
		e := part.event()
		e["delta"] = delta
		p.emit(part.textEvent()+".delta", e)
	}
}

func (p *protocolReply) closeText() {
	part := p.current
	if part == nil {
		return
	}
	text := part.text.String()
	item := p.output[part.index]
	if p.anthropic {
		item[part.kind] = text
	} else {
		k := "content"
		if part.kind == "thinking" {
			k = "summary"
		}
		content := part.content(text)
		item[k] = []object{content}
		e := part.event()
		e["text"] = text
		p.emit(part.textEvent()+".done", e)
		p.partEvent(part, "done", content)
	}
	p.closeItem(part.index)
	p.current = nil
}

// consume handles either one normalized stream chunk or the aggregated reply.
func (p *protocolReply) consume(chunk object) error {
	if p.failed {
		return errors.New("stream already failed")
	}
	p.start()
	if u := obj(chunk["usage"]); u != nil {
		p.turnUsage = u
	}
	for _, v := range items(chunk["choices"]) {
		c := obj(v)
		if number(c["index"]) != 0 {
			continue
		}
		d := obj(c["delta"])
		if d == nil {
			d = obj(c["message"])
		}
		if p.activeCall != nil && (str(d["reasoning_content"]) != "" || str(d["content"]) != "" || str(d["refusal"]) != "") {
			// A text block must never overlap a Messages tool block.
			if !json.Valid([]byte(p.activeCall.args.String())) {
				return errors.New("text interrupted tool arguments")
			}
			p.endFunction(p.activeCall)
		}
		p.text("thinking", str(d["reasoning_content"]))
		p.text("text", str(d["content"]))
		p.text("text", str(d["refusal"]))
		if reason := str(c["finish_reason"]); reason != "" {
			p.stop = reason
		}
		calls := items(d["tool_calls"])
		// Aggregate produces []map, while JSON-decoded deltas use []any.
		if list, ok := d["tool_calls"].([]object); ok {
			for _, call := range list {
				calls = append(calls, call)
			}
		}
		if fn := obj(d["function_call"]); fn != nil {
			calls = append(calls, object{"function": fn})
		}
		if p.noTools && len(calls) > 0 {
			return errors.New("unexpected tool call for tool_choice:none")
		}
		for _, raw := range calls {
			tc := obj(raw)
			i := p.lastCall
			id := str(tc["id"])
			if tc["index"] != nil {
				i = number(tc["index"])
			} else if id != "" {
				// Some backends omit index. Reuse a known ID, otherwise start
				// a new call; anonymous continuations belong to the last one.
				i = len(p.calls)
				for p.calls[i] != nil {
					i++
				}
				for index, prior := range p.calls {
					if prior.id == id {
						i = index
						break
					}
				}
			}
			p.lastCall = i
			call := p.calls[i]
			if call == nil {
				call = &functionCall{}
				p.calls[i] = call
			}
			if id != "" {
				if call.id != "" && id != call.id {
					return errors.New("conflicting tool call IDs")
				}
				call.id = id
			}
			fn := obj(tc["function"])
			if name := str(fn["name"]); name != "" {
				if call.name != "" && name != call.name {
					return errors.New("conflicting tool call names")
				}
				call.name = name
			}
			if arg := str(fn["arguments"]); arg != "" {
				if call.itemID != "" && p.activeCall != call {
					return errors.New("arguments after tool block end")
				}
				call.args.WriteString(arg)
				call.fragments = append(call.fragments, arg)
			}
			// Stream the first external function immediately. Parallel calls are
			// serialized at turn end; server tool arguments stay internal.
			if p.stream && p.activeCall == nil && call.itemID == "" && len(p.calls) == 1 && call.id != "" && call.name != "" && p.hosted[call.name] == nil {
				p.closeText()
				p.beginFunction(call)
			}
			if p.activeCall == call {
				p.flushArguments(call)
			}
		}
	}
	return p.writeErr
}

func (p *protocolReply) finishTurn() []*functionCall {
	p.closeText()
	u := p.turnUsage
	p.input += number(u["prompt_tokens"])
	p.outputTokens += number(u["completion_tokens"])
	p.reasoning += number(obj(u["completion_tokens_details"])["reasoning_tokens"])
	hit, _, _ := cacheTokensFromUsage(u)
	p.cached += int(hit)
	indices := make([]int, 0, len(p.calls))
	for i := range p.calls {
		indices = append(indices, i)
	}
	sort.Ints(indices)
	var calls []*functionCall
	seen := map[string]bool{}
	for _, i := range indices {
		call := p.calls[i]
		if call.id == "" {
			call.id = "call_" + randomHex(12)
		}
		if seen[call.id] {
			p.fail(502, "invalid_tool_call", "duplicate tool call ID")
			return nil
		}
		seen[call.id] = true
		if call.args.Len() == 0 {
			call.args.WriteString("{}")
			call.fragments = []string{"{}"}
		}
		if call.name == "" || !strings.HasPrefix(strings.TrimSpace(call.args.String()), "{") || !json.Valid([]byte(call.args.String())) {
			if p.stop != "length" {
				p.fail(502, "invalid_tool_call", "upstream returned an incomplete tool call")
				return nil
			}
			if p.activeCall == call {
				// A truncated stream is incomplete, never a completed function call.
				if p.anthropic {
					p.closeItem(call.index)
				} else {
					item := p.output[call.index]
					item["status"], item["arguments"] = "incomplete", call.args.String()
					p.emit("response.output_item.done", object{"output_index": call.index, "item": item})
				}
				p.activeCall = nil
			}
			continue
		}
		if p.activeCall == call {
			p.endFunction(call)
		}
		calls = append(calls, call)
	}
	return calls
}

func (p *protocolReply) beginFunction(call *functionCall) {
	p.activeCall = call
	if p.anthropic {
		call.itemID = call.id
		call.index = p.open(object{"type": "tool_use", "name": call.name, "id": call.id, "input": object{}})
	} else {
		call.itemID = "fc_" + randomHex(12)
		call.index = p.open(object{"type": "function_call", "id": call.itemID, "name": call.name, "call_id": call.id, "arguments": "", "status": "in_progress"})
	}
}

func (p *protocolReply) flushArguments(call *functionCall) {
	for _, fragment := range call.fragments {
		if p.anthropic {
			p.emit("content_block_delta", object{"index": call.index, "delta": object{"type": "input_json_delta", "partial_json": fragment}})
		} else {
			p.emit("response.function_call_arguments.delta", object{"item_id": call.itemID, "output_index": call.index, "delta": fragment})
		}
	}
	call.fragments = nil
}

func (p *protocolReply) endFunction(call *functionCall) {
	p.flushArguments(call)
	args := call.args.String()
	if p.anthropic {
		p.output[call.index]["input"] = json.RawMessage(args)
	} else {
		p.emit("response.function_call_arguments.done", object{"item_id": call.itemID, "output_index": call.index, "name": call.name, "arguments": args})
		p.output[call.index]["arguments"] = args
	}
	p.closeItem(call.index)
	p.activeCall = nil
}

func (p *protocolReply) finish(hasTools bool) {
	if p.failed || p.writeErr != nil {
		return
	}
	if len(p.output) == 0 && p.stop != "length" {
		p.fail(502, "upstream_parse", "upstream returned no output")
		return
	}
	if p.anthropic {
		stop := "end_turn"
		if hasTools {
			stop = "tool_use"
		}
		if p.stop == "length" {
			stop = "max_tokens"
		}
		if p.stream {
			p.emit("message_delta", object{"delta": object{"stop_reason": stop, "stop_sequence": nil}, "usage": p.usage()})
			p.emit("message_stop", object{})
		} else {
			writeJSON(p.w, 200, p.message(stop))
		}
	} else {
		status := "completed"
		if p.stop == "length" {
			status = "incomplete"
		}
		if p.stream {
			p.emit("response."+status, object{"response": p.response(status)})
		} else {
			writeJSON(p.w, 200, p.response(status))
		}
	}
}

func (h *Handler) compatChat(w http.ResponseWriter, r *http.Request, raw []byte) {
	anthropic := r.URL.Path == "/v1/messages"
	p := &protocolReply{w: w, anthropic: anthropic, created: time.Now().Unix(), id: "resp_" + randomHex(12), output: []object{}}
	if anthropic {
		p.id = "msg_" + randomHex(12)
	}
	if tr := requestTraceFrom(r); tr != nil {
		p.trace = tr
		defer func() {
			if tr.stat == nil {
				return
			}
			switch {
			case p.writeErr != nil || r.Context().Err() != nil:
				tr.stat.outcome = reqlog.OutcomeInterrupted
			case p.failed && p.stream && p.started:
				tr.stat.outcome = reqlog.OutcomeStreamError
			case p.failed:
				tr.stat.outcome = reqlog.OutcomeHTTPError
			}
		}()
	}
	var in object
	if json.Unmarshal(raw, &in) != nil || in == nil {
		p.fail(400, "invalid_request_error", "expected a single JSON object")
		return
	}
	chat, err := convertChat(in, anthropic)
	if err != nil {
		p.fail(400, "invalid_request_error", err.Error())
		return
	}
	p.model = str(in["model"])
	p.parallel = in["parallel_tool_calls"] != false
	p.noTools = toolChoice(in["tool_choice"]) == "none"
	p.stream, _ = in["stream"].(bool)
	p.hosted, err = convertTools(in, chat, anthropic)
	if err != nil {
		p.fail(400, "invalid_request_error", err.Error())
		return
	}
	for turn := 0; ; turn++ {
		p.calls = make(map[int]*functionCall)
		p.lastCall = 0
		p.turnUsage = nil
		p.stop = ""
		p.turnText.Reset()
		p.turnThinking.Reset()
		body, err := json.Marshal(chat)
		if err != nil {
			p.fail(400, "invalid_request_error", err.Error())
			return
		}
		h.executeChat(w, r, body, p)
		if p.failed || p.writeErr != nil || r.Context().Err() != nil {
			return
		}
		calls := p.finishTurn()
		if p.failed {
			return
		}
		var hosted, external []*functionCall
		for _, call := range calls {
			if _, ok := p.hosted[call.name]; ok {
				hosted = append(hosted, call)
			} else {
				external = append(external, call)
			}
		}
		if len(hosted) > 0 && p.stop == "length" {
			p.finish(false)
			return
		}
		if len(hosted) > 0 && !h.runHostedTools(r, chat, p, hosted, turn) {
			return
		}
		if len(external) > 0 || len(hosted) == 0 {
			for _, call := range external {
				if call.itemID == "" {
					p.beginFunction(call)
					p.endFunction(call)
				}
			}
			p.finish(len(external) > 0)
			return
		}
	}
}
