package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/linguo2625469/workbuddy2api-panel/internal/auth"
	"github.com/linguo2625469/workbuddy2api-panel/internal/pool"
	"github.com/linguo2625469/workbuddy2api-panel/internal/reqlog"
	"github.com/linguo2625469/workbuddy2api-panel/internal/storage"
	"github.com/linguo2625469/workbuddy2api-panel/internal/upstream"
	"github.com/linguo2625469/workbuddy2api-panel/internal/usage"
)

type toolError struct {
	status        int
	code, message string
}

func invalidTool(msg string) *toolError { return &toolError{400, "invalid_request_error", msg} }

func (h *Handler) toolRequest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var name string
	switch r.URL.Path {
	case "/v1/search":
		name = "web_search"
	case "/v1/fetch":
		name = "web_fetch"
	case "/v1/images/generations":
		name = "generate_image"
	case "/v1/images/edits":
		name = "edit_image"
	case "/v1/videos", "/v1/videos/generations":
		name = "generate_video"
	case "/v1/generation/models":
		name = "list_generation_models"
	default:
		name = "get_video_task"
	}
	args := object{"task_id": r.PathValue("id")}
	if r.Method == http.MethodPost {
		var err error
		args, err = readToolInput(w, r)
		if err != nil {
			writeOpenAIError(w, 400, "invalid_request_error", err.Error())
			return
		}
	}
	result, fail := h.invokeTool(r, name, args)
	if fail != nil {
		writeOpenAIError(w, fail.status, fail.code, fail.message)
		return
	}
	writeJSON(w, 200, result)
}

// REST, MCP and model-selected tools use the same entry point. Never retry a
// submitted generation on a transport error: the first job may already be paid.
func (h *Handler) invokeTool(r *http.Request, name string, args object) (output object, problem *toolError) {
	ctx := r.Context()
	if tr := requestTraceFrom(r); tr != nil {
		tr.model = name
		defer func() {
			if problem != nil && tr.failure == "" {
				tr.failure = problem.code
			}
			if (name == "get_video_task" || name == "generate_video") && output["status"] == "failed" {
				tr.failure = "generation_failed"
			}
		}()
	}
	switch name {
	case "list_generation_models":
		return h.generationModels(ctx)
	case "web_search":
		query := strings.TrimSpace(str(args["query"]))
		if len(query) < upstream.SearchMinQueryLen {
			return nil, invalidTool("search query is too short")
		}
		out, fail := h.runSearch(ctx, query, number(args["max_results"]), searchMetaFromRequest(r))
		if fail != nil {
			if fail.code == "" {
				fail.code = "search_failed"
			}
			return nil, &toolError{fail.status, fail.code, fail.msg}
		}
		return object{"query": query, "results": out.Results, "total_results": out.TotalResults, "provider": out.Provider, "response_time_ms": out.ResponseTimeMs}, nil
	case "web_fetch":
		if !publicURL(str(args["url"])) {
			return nil, invalidTool("expected a public HTTP(S) URL")
		}
		return h.mediaRPC(r, name, object{"url": args["url"]}, "", "", "")
	case "get_video_task":
		return h.queryVideo(r, str(args["task_id"]))
	case "generate_image", "edit_image", "generate_video":
	default:
		return nil, invalidTool("unknown tool")
	}
	if strings.TrimSpace(str(args["prompt"])) == "" {
		return nil, invalidTool("prompt is required")
	}
	if args["model"] != nil && str(args["model"]) == "" {
		return nil, invalidTool("model must be a non-empty string")
	}
	model := strings.TrimSpace(str(args["model"]))
	if model == "" {
		if name == "generate_video" {
			model = "cn:minimax-video-h3"
		} else {
			model = "cn:hunyuan-image-alpha"
		}
	}
	realm, bare := resolveModel(model)
	if bare == "" {
		return nil, invalidTool("missing model name")
	}
	if _, hidden := h.loadLive().HiddenModels[realm+":"+bare]; hidden || (realm == "global" && !h.globalEnabled()) {
		return nil, &toolError{400, "model_unavailable", "generation model unavailable"}
	}
	if name == "generate_video" {
		if h.cfg.MediaDB == nil {
			return nil, &toolError{503, "storage_unavailable", "video submission requires SQLite storage"}
		}
		body, err := videoInput(args, bare)
		if err != nil {
			return nil, invalidTool(err.Error())
		}
		wait := number(args["wait_seconds"])
		if v := args["wait_seconds"]; v != nil && (wait < 0 || wait > 120 || fmt.Sprint(v) != strconv.Itoa(wait)) {
			return nil, invalidTool("wait_seconds must be an integer from 0 to 120")
		}
		result, fail := h.mediaRPC(r, name, body, realm, bare, "")
		if fail != nil || wait == 0 {
			return result, fail
		}
		return h.waitVideo(r, result, time.Duration(wait)*time.Second), nil
	}
	format := str(args["response_format"])
	if format != "" && format != "url" && format != "b64_json" {
		return nil, invalidTool("response_format must be url or b64_json")
	}
	if n := args["n"]; n != nil && fmt.Sprint(n) != "1" {
		return nil, invalidTool("only n=1 is supported")
	}
	if args["mask"] != nil {
		return nil, invalidTool("mask is not supported")
	}
	body := object{"model": bare, "prompt": args["prompt"], "n": 1}
	for _, k := range []string{"size", "quality", "background", "output_format", "negative_prompt"} {
		if val := str(args[k]); val != "" {
			body[k] = val
		}
	}
	if name == "edit_image" {
		inputs := items(args["image"])
		if inputs == nil && args["image"] != nil {
			inputs = []any{args["image"]}
		}
		if len(inputs) == 0 || len(inputs) > 8 {
			return nil, invalidTool("supply 1 to 8 images")
		}
		var urls []string
		total := 0
		for _, image := range inputs {
			data, err := loadImage(ctx, str(image))
			if err != nil {
				return nil, invalidTool(err.Error())
			}
			total += len(data)
			if total > 32<<20 {
				return nil, invalidTool("combined image payload exceeds 32 MiB")
			}
			urls = append(urls, data)
		}
		body["image"] = urls
	}
	result, fail := h.mediaRPC(r, name, body, realm, bare, "")
	if fail != nil {
		return nil, fail
	}
	if len(items(result["data"])) != 1 {
		return nil, &toolError{502, "invalid_image_result", "expected one upstream image"}
	}
	for _, part := range items(result["data"]) {
		image := obj(part)
		if str(image["b64_json"]) == "" && str(image["url"]) == "" {
			return nil, &toolError{502, "invalid_image_result", "empty upstream image"}
		}
		if format == "b64_json" && str(image["b64_json"]) == "" {
			data, err := loadImage(ctx, str(image["url"]))
			if err != nil {
				return nil, &toolError{502, "image_download_failed", err.Error()}
			}
			_, encoded, _ := strings.Cut(data, ",")
			image["b64_json"] = encoded
			delete(image, "url")
		}
	}
	if result["created"] == nil {
		result["created"] = time.Now().Unix()
	}
	return result, nil
}

func (h *Handler) generationModels(ctx context.Context) (object, *toolError) {
	var list []object
	live := h.loadLive()
	for _, realm := range []string{"cn", "global"} {
		if realm == "global" && !h.globalEnabled() {
			continue
		}
		uids := h.cfg.Pool.AvailableUIDsForRealm(realm)
		if len(uids) == 0 {
			continue
		}
		var a *auth.Auth
		for _, uid := range uids {
			if candidate := h.cfg.Pool.AuthByUID(uid); candidate != nil && candidate.CredentialRealm() == realm && h.cfg.Pool.Acquire(uid) {
				a = candidate
				break
			}
		}
		if a == nil {
			continue
		}
		var models map[string]upstream.ModelInfo
		err, stop := h.callAccount(ctx, a, "", true, func() error {
			var err error
			models, err = h.cfg.Upstream.GenerationModels(ctx, a)
			return err
		})
		h.cfg.Pool.Release(a.UID)
		if stop != nil {
			return nil, stop
		}
		if err != nil {
			var ue *upstream.Error
			if errors.As(err, &ue) {
				h.applyErrorPolicy(a.UID, ue.Kind, ue.Msg, "", ue)
			}
			return nil, &toolError{502, "catalog_unavailable", "cannot load " + realm + " generation catalog"}
		}
		for _, m := range models {
			id := realm + ":" + m.ID
			if _, hidden := live.HiddenModels[id]; hidden {
				continue
			}
			list = append(list, applyModelInfoFields(object{"id": id, "object": "model", "kind": upstream.GenerationKind(m.Tags)}, m))
		}
	}
	sort.Slice(list, func(i, j int) bool { return str(list[i]["id"]) < str(list[j]["id"]) })
	if list == nil {
		list = []object{}
	}
	return object{"object": "list", "data": list}, nil
}

func videoInput(args object, model string) (object, error) {
	body := object{"model": model, "prompt": args["prompt"], "watermark": true}
	if v := args["seconds"]; v != nil {
		n, err := strconv.Atoi(fmt.Sprint(v))
		if err != nil || n <= 0 {
			return nil, errors.New("seconds must be a positive integer")
		}
		body["seconds"] = n
	}
	if v := str(args["negative_prompt"]); v != "" {
		body["negative_prompt"] = v
	}
	for _, k := range []string{"image", "last_image"} {
		if (args[k] != nil && str(args[k]) == "") || (args[k+"_url"] != nil && str(args[k+"_url"]) == "") {
			return nil, fmt.Errorf("%s requires a public image URL", k)
		}
		src := str(args[k])
		if src == "" {
			src = str(args[k+"_url"])
		}
		if src == "" {
			continue
		}
		if !publicURL(src) {
			return nil, fmt.Errorf("%s requires a public image URL", k)
		}
		body[k+"_url"] = src
	}
	for _, k := range []string{"image", "audio", "video"} {
		key := "reference_" + k + "s"
		if args[key] != nil && items(args[key]) == nil {
			return nil, fmt.Errorf("%s requires an array", key)
		}
		var refs []object
		for _, v := range items(args[key]) {
			u := str(v)
			if u == "" {
				u = str(obj(v)[k+"_url"])
			}
			if u == "" {
				u = str(obj(v)["url"])
			}
			if !publicURL(u) {
				return nil, fmt.Errorf("invalid %s URL", key)
			}
			refs = append(refs, object{k + "_url": u})
		}
		if len(refs) > 0 {
			body[key] = refs
		}
	}
	extra := object{}
	for _, k := range []string{"aspect_ratio", "enable_audio", "resolution"} {
		if k == "aspect_ratio" && body["image_url"] != nil {
			continue
		}
		if args[k] != nil {
			if k == "enable_audio" {
				v, err := strconv.ParseBool(fmt.Sprint(args[k]))
				if err != nil {
					return nil, errors.New("enable_audio must be boolean")
				}
				extra[k] = v
			} else if s := str(args[k]); s != "" {
				extra[k] = s
			} else {
				return nil, fmt.Errorf("%s must be a string", k)
			}
		}
	}
	if len(extra) > 0 {
		body["extra_parameters"] = extra
	}
	return body, nil
}

func (h *Handler) mediaRPC(r *http.Request, op string, body object, realm, model, uid string) (object, *toolError) {
	var a *auth.Auth
	if uid != "" {
		// Checking a paid job never selects a new account or consumes generation quota.
		a = h.cfg.Pool.AuthByUID(uid)
		st, ok := h.cfg.Pool.Status(uid)
		if a == nil || !ok || st.Realm != realm || a.CredentialRealm() != realm || st.Disabled || (realm == "global" && !h.globalEnabled()) {
			return nil, &toolError{409, "owner_unavailable", "video account is unavailable"}
		}
		if d := h.cfg.Pool.RetryAfter(uid); d > 0 {
			setRetryAfter(r.Context(), d)
			return nil, &toolError{429, "soft_rate", "upstream rate limit exceeded; retry later"}
		}
	} else {
		// Generations incur per-job costs even when no token rate is advertised.
		excluded := map[string]bool{}
		if floor := h.cfg.Pool.CreditFloor(); model != "" && floor > 0 {
			for _, st := range h.cfg.Pool.List() {
				if st.CreditsTotal != -1 && st.Credits < floor {
					excluded[st.UID] = true
				}
			}
		}
		for {
			a = h.cfg.Pool.PickExcludingForRealm(excluded, model, realm)
			if a == nil || realm == "" || a.CredentialRealm() == realm {
				break
			}
			excluded[a.UID] = true
		}
	}
	if a == nil || !h.cfg.Pool.Acquire(a.UID) {
		return nil, &toolError{503, "no_healthy_account", "no available account"}
	}
	defer h.cfg.Pool.Release(a.UID)
	if tr := requestTraceFrom(r); tr != nil && model != "" {
		tr.model = realm + ":" + model
	}
	started := time.Now()
	meta := searchMetaFromRequest(r)
	var result object
	readOnly := op == "web_fetch" || op == "get_video_task"
	err, stop := h.callAccount(r.Context(), a, model, readOnly, func() error {
		var err error
		result, err = h.cfg.Upstream.Tool(r.Context(), a, op, body, meta)
		return err
	})
	if stop != nil {
		return nil, stop
	}
	if err != nil {
		var ue *upstream.Error
		if errors.As(err, &ue) {
			if ue.Kind != upstream.ErrClient && ue.Kind != upstream.ErrNotFound {
				h.applyErrorPolicy(a.UID, ue.Kind, ue.Msg, model, ue)
			}
			status := ue.Status
			if ue.Kind == upstream.ErrSoftRate {
				status = 429
			}
			return nil, &toolError{status, ue.Kind.String(), ue.Msg}
		}
		return nil, &toolError{502, "tool_unavailable", "upstream tool request failed"}
	}
	if op == "generate_video" || op == "get_video_task" {
		result, err = h.trackVideo(r.Context(), a.UID, realm+":"+model, str(body["task_id"]), result)
		if errors.Is(err, errAlreadyRecorded) {
			return result, nil
		}
		if err != nil {
			return nil, &toolError{502, "video_tracking_failed", err.Error()}
		}
		if result["status"] != "completed" {
			return result, nil
		}
	}
	if model != "" {
		h.recordMedia(r, a, model, obj(result["usage"]), time.Since(started))
	}
	return result, nil
}

func (h *Handler) recordMedia(r *http.Request, a *auth.Auth, model string, u object, elapsed time.Duration) {
	credit, known := u["credit"].(float64)
	d := usage.Delta{Credit: credit, HasCredit: known, LatencyMs: elapsed.Milliseconds(), HasLatency: true}
	for _, key := range []string{"input_tokens", "prompt_tokens"} {
		if v, ok := u[key].(float64); ok {
			d.PromptTokens, d.HasPromptTokens = int64(v), true
			break
		}
	}
	for _, key := range []string{"output_tokens", "completion_tokens", "output_video_tokens", "output_image_tokens"} {
		if v, ok := u[key].(float64); ok {
			d.CompletionTokens, d.HasCompletion = int64(v), true
			break
		}
	}
	if v, ok := u["total_tokens"].(float64); ok {
		d.TotalTokens, d.HasTotal = int64(v), true
	}
	if !d.HasTotal && (d.HasCompletion || d.HasPromptTokens) {
		d.TotalTokens, d.HasTotal = d.PromptTokens+d.CompletionTokens, true
	}
	h.cfg.Usage.Add(time.Now(), a.Realm(), a.UID, model, d, true)
	h.cfg.Pool.RecordTokenUsage(a.UID, pool.TokenUsageDelta{Model: model, TotalTokens: d.TotalTokens, HasTotalTokens: d.HasTotal, PromptTokens: d.PromptTokens, HasPromptTokens: d.HasPromptTokens, CompletionTokens: d.CompletionTokens, HasCompletionTokens: d.HasCompletion})
	if known {
		h.cfg.Pool.NoteCharge(a.UID, credit)
	}
	if tr := requestTraceFrom(r); tr != nil {
		media := &chatStat{uid: a.UID, nick: a.NicknameValue(), model: a.Realm() + ":" + model, attempts: 1, credit: credit, hasCredit: known, promptTokens: d.PromptTokens, completionTokens: d.CompletionTokens, totalTokens: d.TotalTokens}
		if tr.stat == nil {
			tr.stat = media
		} else {
			tr.stat.includePrevious(media)
		}
	}
}

// A timeout or transient poll failure must still give the caller the ID of
// the paid task. Never hold a lease while waiting for the next poll.
func (h *Handler) waitVideo(r *http.Request, result object, wait time.Duration) object {
	ctx, cancel := context.WithTimeout(r.Context(), wait)
	defer cancel()
	for delay := 2 * time.Second; result["status"] == "queued" || result["status"] == "in_progress"; delay = min(delay*2, 10*time.Second) {
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return result
		case <-timer.C:
		}
		next, err := h.queryVideo(r.WithContext(ctx), str(result["id"]))
		if err != nil {
			// Keep the paid job ID even when an owner poll receives a terminal
			// rejection. Never turn this into a second submission.
			if err.code == "session_revoked" || err.code == "account_restricted" || err.code == "session_dead" || err.code == "access_expired" || err.code == "upstream_auth" || err.status == 429 {
				result["error"] = object{"code": err.code, "message": err.message}
			} else if tr := requestTraceFrom(r); tr != nil {
				tr.failure = ""
			}
			return result
		}
		result = next
	}
	return result
}

func (h *Handler) queryVideo(r *http.Request, id string) (object, *toolError) {
	if id == "" {
		return nil, invalidTool("task_id is required")
	}
	if h.cfg.MediaDB == nil {
		return nil, &toolError{503, "storage_unavailable", "video storage unavailable"}
	}
	task, err := h.cfg.MediaDB.Video(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, &toolError{404, "task_not_found", "unknown video task"}
	}
	if err != nil {
		return nil, &toolError{500, "storage_error", "cannot read video task"}
	}
	if task.Status == "completed" || task.Status == "failed" {
		var result object
		if json.Unmarshal(task.Result, &result) != nil {
			return nil, &toolError{500, "storage_error", "invalid video task"}
		}
		if task.Status == "failed" || durableVideoURLs(items(result["data"])) {
			return result, nil
		}
		// Signed URLs are only sent to the caller of the live operation. Ask
		// the same owner for a fresh URL; terminal receipts cannot charge again.
	}
	realm, model := resolveModel(task.Model)
	return h.mediaRPC(r, "get_video_task", object{"task_id": id}, realm, model, task.UID)
}

func durableVideoURLs(data []any) bool {
	for _, part := range data {
		raw := str(obj(part)["url"])
		u, err := url.Parse(raw)
		if err != nil || !publicURL(raw) || u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" || strings.ContainsAny(u.Path, "=;") {
			return false
		}
	}
	return len(data) > 0
}

func (h *Handler) trackVideo(ctx context.Context, uid, model, existing string, result object) (object, error) {
	id := str(result["id"])
	if id == "" {
		id = str(result["task_id"])
	}
	if existing != "" {
		if id != "" && id != existing {
			return nil, errors.New("video task ID mismatch")
		}
		id = existing
	}
	if id == "" || reqlog.SafeID(id) == "" || reqlog.SafeID(model) == "" {
		return nil, errors.New("upstream did not return a video ID")
	}
	out := object{"id": id, "task_id": id, "model": model, "object": "video", "progress": 0}
	for _, key := range []string{"created_at", "completed_at", "size", "progress"} {
		switch result[key].(type) {
		case float64:
			out[key] = result[key]
		case string:
			if v := reqlog.SafeID(str(result[key])); v != "" {
				out[key] = v
			}
		}
	}
	u := object{}
	for _, k := range []string{"credit", "input_tokens", "output_tokens", "prompt_tokens", "completion_tokens", "output_video_tokens", "total_tokens"} {
		if n, ok := obj(result["usage"])[k].(float64); ok && n >= 0 {
			u[k] = n
		}
	}
	if len(u) > 0 {
		out["usage"] = u
	}
	if seconds, err := strconv.Atoi(fmt.Sprint(result["seconds"])); err == nil && seconds > 0 {
		out["seconds"] = strconv.Itoa(seconds)
	}
	var urls []any
	for _, v := range items(result["data"]) {
		if u := str(obj(v)["url"]); u != "" {
			urls = append(urls, object{"url": u})
		}
	}
	if len(urls) == 0 {
		for _, key := range []string{"url", "video_url"} {
			if u := str(result[key]); u != "" {
				urls = append(urls, object{"url": u})
				break
			}
		}
	}
	status := "in_progress"
	switch strings.ToLower(str(result["status"])) {
	case "queued", "pending", "submitted", "created":
		status = "queued"
	case "completed", "succeeded", "success", "done", "finished":
		status = "completed"
	case "cancelled", "canceled", "failed", "error", "expired":
		status = "failed"
	case "":
		if len(urls) > 0 {
			status = "completed"
		} else if existing == "" {
			status = "queued"
		}
	}
	if status == "completed" {
		if len(urls) == 0 {
			return nil, errors.New("completed task has no download URL")
		}
		out["progress"] = 100
		if durableVideoURLs(urls) {
			out["data"] = urls
		}
	} else if status == "failed" {
		// Free-form upstream errors may contain the submitted prompt or image.
		out["error"] = object{"code": "generation_failed", "message": "video generation failed"}
	}
	out["status"] = status
	raw, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	task := storage.VideoTask{ID: id, UID: uid, Model: model, Status: status, Result: raw}
	// A disconnect after submission must not lose ownership of a paid task.
	save, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if existing == "" {
		err = h.cfg.MediaDB.CreateVideo(save, task)
	} else {
		var won bool
		raw, won, err = h.cfg.MediaDB.UpdateVideo(save, task)
		if err == nil {
			out = nil
			if json.Unmarshal(raw, &out) != nil {
				return nil, errors.New("cannot reload video result")
			}
			if out["status"] == "completed" && status == "completed" {
				out["data"] = urls
			}
			if !won {
				return out, errAlreadyRecorded
			}
		}
	}
	if err != nil {
		return nil, fmt.Errorf("cannot persist task %s; do not resubmit automatically", id)
	}
	if status == "completed" {
		out["data"] = urls
	}
	return out, nil
}

var errAlreadyRecorded = errors.New("video result already recorded")
