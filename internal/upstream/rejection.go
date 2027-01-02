package upstream

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// Only inspect error fields. Never combine a code from one object with text
// from an unrelated field (e.g. request IDs or an echoed prompt).
func errorFields(body string, match func(code, msg string) bool) bool {
	var root map[string]any
	if json.Unmarshal([]byte(body), &root) != nil {
		return false
	}
	var visit func(map[string]any, int) bool
	visit = func(node map[string]any, depth int) bool {
		if node == nil || depth > 4 {
			return false
		}
		code := strings.ToLower(strings.TrimSpace(fmt.Sprint(node["code"])))
		if match(code, "") {
			return true
		}
		for _, key := range []string{"msg", "message", "error_description", "error", "type"} {
			if v, ok := node[key].(string); ok && match(code, strings.ToLower(strings.TrimSpace(v))) {
				return true
			}
		}
		for _, key := range []string{"error", "data"} {
			child, _ := node[key].(map[string]any)
			if visit(child, depth+1) {
				return true
			}
		}
		return false
	}
	return visit(root, 0)
}

func revokedBody(body string) bool {
	if !strings.HasPrefix(strings.TrimSpace(body), "{") {
		return len(body) < 128 && !strings.Contains(body, "<") && isRevocation(body)
	}
	return errorFields(body, func(code, msg string) bool { return isRevocation(code) || isRevocation(msg) })
}

func deadSessionBody(body, lower string) bool {
	const marker = "offline user session not found"
	if strings.TrimSpace(lower) == marker {
		return true
	}
	if !strings.Contains(lower, "12153") && !strings.Contains(lower, marker) {
		return false
	}
	return errorFields(body, func(code, msg string) bool { return code == "12153" || strings.HasPrefix(msg, marker) })
}

func expiredMarker(s string) bool {
	switch strings.TrimPrefix(strings.TrimSuffix(s, "."), "the ") {
	case "token_expired", "expired_token", "access_token_expired", "access token expired", "access token has expired", "access token is expired", "access_token expired", "token expired", "token has expired", "token is expired", "访问令牌已过期", "token已过期":
		return true
	}
	return false
}

func expiredBody(body string) bool {
	if expiredMarker(strings.ToLower(strings.TrimSpace(body))) {
		return true
	}
	return errorFields(body, func(code, msg string) bool { return expiredMarker(code) || expiredMarker(msg) })
}

func rejectionOnly(raw []byte) bool {
	s := strings.TrimSpace(string(raw))
	if s == "" || expiredMarker(strings.ToLower(s)) {
		return true
	}
	var node map[string]any
	if json.Unmarshal(raw, &node) != nil {
		return false
	}
	for node != nil {
		for _, key := range []string{"usage", "credit", "choices", "data", "result", "output", "task_id", "results", "response", "content", "executed", "charged"} {
			if node[key] != nil {
				return false
			}
		}
		node, _ = node["error"].(map[string]any)
	}
	return true
}

func expiredChallenge(challenge string) bool {
	scheme, fields, _ := strings.Cut(strings.ToLower(challenge), " ")
	if scheme != "bearer" {
		return false
	}
	for _, field := range strings.Split(fields, ",") {
		k, v, _ := strings.Cut(strings.TrimSpace(field), "=")
		if (k == "error" || k == "error_description") && expiredMarker(strings.Trim(strings.TrimSpace(v), `"`)) {
			return true
		}
	}
	return false
}

// Preserve policy signals before the display message is shortened or replaced.
func responseError(resp *http.Response, raw []byte) *Error {
	kind := classifyResponse(resp, raw)
	status := resp.StatusCode
	if kind == ErrAccessExpired && !rejectionOnly(raw) {
		kind = ErrClient // a mixed result is not proof of pre-execution rejection
	}
	if status < 400 {
		status = 400
		if revokedBody(string(raw)) {
			kind = ErrSessionRevoked
		}
	}
	if kind == ErrNone {
		kind = ErrClient
	}
	d, _ := ParseRetryAfter(resp.Header)
	return &Error{Kind: kind, Status: status, Msg: truncate(string(raw), 200), RetryAfter: d, Restricted: kind == ErrAccountFault && IsAccountRestricted(string(raw))}
}
