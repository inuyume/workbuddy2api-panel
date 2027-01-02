package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/linguo2625469/workbuddy2api-panel/internal/auth"
	"github.com/linguo2625469/workbuddy2api-panel/internal/logfmt"
	"github.com/linguo2625469/workbuddy2api-panel/internal/upstream"
)

// The caller holds the account lease throughout. A terminal rejection (stop)
// must bypass rotation. No stream or generation result is ever replayed.
func (h *Handler) callAccount(ctx context.Context, a *auth.Auth, model string, canRetry bool, call func() error) (err error, stop *toolError) {
	tr := requestTraceFromContext(ctx)
	if tr != nil {
		tr.account = logfmt.Label(a.UID, a.NicknameValue())
		tr.failure = ""
		defer func() {
			if stop != nil {
				tr.failure = stop.code
			}
		}()
	}
	refresh := func(token string) *toolError {
		if tr != nil {
			if tr.refreshed == nil {
				tr.refreshed = make(map[string]bool)
			}
			tr.refreshed[a.UID] = true
		}
		if err := h.cfg.Upstream.RefreshIfCurrent(a, token); err != nil {
			if problem := h.stopFailure(ctx, a, model, err); problem != nil {
				return problem
			}
			return &toolError{503, "refresh_failed", "account refresh failed"}
		}
		st, ok := h.cfg.Pool.Status(a.UID)
		if !ok || st.Disabled || a.Retired() || h.cfg.Pool.AuthByUID(a.UID) != a {
			return &toolError{503, "refresh_failed", "account credential changed"}
		}
		return nil
	}
	if ctx.Err() != nil {
		return nil, &toolError{503, "interrupted", "request canceled"}
	}
	token := a.AccessTokenValue()
	already := tr != nil && tr.refreshed[a.UID]
	if !already && a.NeedsRefresh(h.cfg.RefreshSkew) {
		if problem := refresh(token); problem != nil {
			return nil, problem
		}
		already = true
	}
	if ctx.Err() != nil {
		return nil, &toolError{503, "interrupted", "request canceled"}
	}
	token = a.AccessTokenValue()
	err = call()
	var ue *upstream.Error
	replayed := false
	if canRetry && !already && ctx.Err() == nil && errors.As(err, &ue) && ue.Status == 401 && ue.Kind == upstream.ErrAccessExpired {
		if problem := refresh(token); problem != nil {
			return nil, problem
		}
		if ctx.Err() == nil && a.AccessTokenValue() != token {
			replayed = true
			err = call()
		}
	}
	if err == nil {
		return nil, nil
	}
	if problem := h.stopFailure(ctx, a, model, err); problem != nil {
		return nil, problem
	}
	// A failed same-account replay exhausts the recovery budget. Never send
	// the request a third time on another account after a 5xx or lost result.
	if replayed {
		if errors.As(err, &ue) {
			h.applyErrorPolicy(a.UID, ue.Kind, ue.Msg, model, ue)
			status := ue.Status
			if status < 400 || status > 599 {
				status = 502
			}
			if ue.Kind == upstream.ErrSoftRate {
				status = 429
			}
			return nil, &toolError{status, ue.Kind.String(), "upstream rejected the refreshed request"}
		}
		return nil, &toolError{502, "transport", "upstream request failed after refresh"}
	}
	if tr != nil {
		tr.failure = "transport"
		if errors.As(err, &ue) {
			tr.failure = ue.Kind.String()
		} else if ctx.Err() != nil {
			tr.failure = "interrupted"
		} else if isUpstreamTimeout(err, false) {
			tr.failure = "upstream_timeout"
		}
	}
	return err, nil
}

// Interpret the same signals on refresh, HTTP and business errors, and SSE
// frames. Never turn an upstream 401 into a downstream API key challenge.
func (h *Handler) stopFailure(ctx context.Context, a *auth.Auth, model string, err error) *toolError {
	var ue *upstream.Error
	if !errors.As(err, &ue) {
		return nil
	}
	var problem *toolError
	switch {
	case ue.Kind == upstream.ErrSessionRevoked:
		h.cfg.Pool.DisableRevoked(a)
		problem = &toolError{503, "session_revoked", "upstream session revoked; please sign in again"}
	case ue.Restricted || ue.Kind == upstream.ErrAccountFault && upstream.IsAccountRestricted(ue.Msg):
		if h.cfg.Pool.AuthByUID(a.UID) == a {
			h.applyErrorPolicy(a.UID, ue.Kind, ue.Msg, model, ue)
		}
		problem = &toolError{403, "account_restricted", "upstream account restricted (11140); contact WorkBuddy support"}
	case ue.Kind == upstream.ErrSessionDead:
		h.applyErrorPolicy(a.UID, ue.Kind, ue.Msg, model, ue)
		problem = &toolError{503, "session_dead", "upstream session unavailable; please sign in again"}
	case ue.Kind == upstream.ErrAccessExpired:
		problem = &toolError{502, "access_expired", "upstream access token expired"}
	case ue.Status == http.StatusUnauthorized:
		problem = &toolError{502, "upstream_auth", "upstream authentication failed"}
	case ue.Kind == upstream.ErrSoftRate && ue.RetryAfter > 0:
		h.applyErrorPolicy(a.UID, ue.Kind, ue.Msg, model, ue)
		setRetryAfter(ctx, ue.RetryAfter)
		problem = &toolError{429, "soft_rate", "upstream rate limit exceeded; retry later"}
	}
	if tr := requestTraceFromContext(ctx); tr != nil && problem != nil {
		tr.failure = problem.code
	}
	return problem
}

func setRetryAfter(ctx context.Context, d time.Duration) {
	if tr := requestTraceFromContext(ctx); tr != nil && tr.header != nil {
		seconds := (d + time.Second - 1) / time.Second
		tr.header.Set("Retry-After", strconv.FormatInt(int64(seconds), 10))
	}
}
