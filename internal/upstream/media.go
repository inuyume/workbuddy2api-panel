package upstream

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/linguo2625469/workbuddy2api-panel/internal/auth"
)

func GenerationKind(tags []string) string {
	for _, tag := range tags {
		switch tag {
		case "text-to-image", "image-to-image":
			return "image"
		case "text-to-video", "image-to-video":
			return "video"
		}
	}
	return ""
}

func (c *Client) GenerationModels(ctx context.Context, a *auth.Auth) (map[string]ModelInfo, error) {
	return c.fetchCatalog(ctx, a, "", true)
}

// Tool calls use a fixed endpoint table. Media replies normally have a
// code/data envelope; web fetch and some image endpoints return a bare object.
func (c *Client) Tool(ctx context.Context, a *auth.Auth, op string, args map[string]any, meta ChatMeta) (map[string]any, error) {
	if a.Retired() {
		return nil, retiredError()
	}
	var path string
	switch op {
	case "generate_image":
		path = "/v2/images/generations"
	case "edit_image":
		path = "/v2/images/edits"
	case "generate_video":
		path = "/v2/videos/generations"
	case "get_video_task":
		path = "/v2/videos/tasks"
	case "web_fetch":
		path = "/agenttool/v1/webfetch"
	default:
		return nil, errors.New("unknown upstream operation")
	}
	raw, err := json.Marshal(args)
	if err != nil {
		return nil, err
	}
	deadline := 120 * time.Second
	if op == "web_fetch" {
		deadline = searchTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, deadline)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.chatBase(a)+path, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	if op == "web_fetch" {
		c.SearchHeaders(req, a, "", meta)
	} else {
		c.BillingHeaders(req, a)
	}
	// 307/308 redirects could replay a paid POST, including its account headers.
	client := *c.HTTP
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return nil, errors.New("unexpected tool redirect")
	}
	const maxResult = 32 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResult+1))
	if err != nil || len(data) > maxResult {
		return nil, errors.New("cannot read tool response or response too large")
	}
	var result map[string]any
	parseErr := json.Unmarshal(data, &result)
	code, hasCode := result["code"]
	if resp.StatusCode >= 400 || (hasCode && fmt.Sprint(code) != "0") || result["error"] != nil && result["status"] == nil {
		status := resp.StatusCode
		if status < 400 {
			status = http.StatusBadRequest
		}
		kind := Classify(status, string(data))
		if resp.StatusCode >= 400 {
			kind = classifyResponse(resp, data)
		}
		msg, _ := result["msg"].(string)
		if msg == "" {
			msg, _ = result["message"].(string)
		}
		if msg == "" {
			msg = http.StatusText(status)
		}
		e := &Error{Kind: kind, Status: status, Msg: truncate(strings.TrimSpace(msg), 300)}
		e.RetryAfter, _ = ParseRetryAfter(resp.Header)
		return nil, e
	}
	if parseErr != nil || result == nil {
		return nil, errors.New("invalid upstream tool response")
	}
	if nested, ok := result["data"].(map[string]any); ok {
		return nested, nil
	}
	return result, nil
}
