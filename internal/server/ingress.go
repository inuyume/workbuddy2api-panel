package server

import (
	"context"
	"errors"
	"io"
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/linguo2625469/workbuddy2api-panel/internal/livecfg"
)

// Keep the counter across configuration changes, including while unlimited.
// Only admitted requests spend a token; concurrency rejections never drain it.
type chatGate struct {
	mu     sync.Mutex
	active int
	last   time.Time
	credit float64 // each request costs 60 units, refill per second = per_min
	rate   int
}

func (g *chatGate) enter(l livecfg.ChatLimit, now time.Time) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	if l.MaxConcurrent > 0 && g.active >= l.MaxConcurrent {
		return 1
	}
	if l.PerMin > 0 {
		burst := l.Burst
		if burst == 0 {
			burst = l.PerMin
		}
		capacity := 60 * float64(burst)
		if g.rate == 0 {
			g.credit = capacity
		} else {
			g.credit = min(capacity, g.credit+max(0, now.Sub(g.last).Seconds())*float64(g.rate))
		}
		if now.After(g.last) {
			g.last = now
		}
		g.rate = l.PerMin
		if g.credit < 60 {
			return int(math.Ceil((60 - g.credit) / float64(l.PerMin)))
		}
		g.credit -= 60
	} else {
		g.rate = 0
	}
	g.active++
	return 0
}

func (g *chatGate) leave() {
	g.mu.Lock()
	g.active--
	g.mu.Unlock()
}

// This is the only admission point. Account retries and hosted turns enter
// executeChat directly and keep the original lease, including during SSE.
func (h *Handler) chatIngress(w http.ResponseWriter, r *http.Request) {
	live := h.loadLive()
	p := protocolReply{w: w, anthropic: r.URL.Path == "/v1/messages"}
	if retry := h.inbound.enter(live.InboundChatLimit, time.Now()); retry > 0 {
		if tr := requestTraceFrom(r); tr != nil {
			tr.failure = "inbound_limit"
		}
		w.Header().Set("Retry-After", strconv.Itoa(retry))
		p.fail(429, "rate_limit_exceeded", "gateway chat request limit reached")
		return
	}
	// A shared refresh flight may outlive the client. Exactly one path releases.
	leave := sync.OnceFunc(h.inbound.leave)
	stop := context.AfterFunc(r.Context(), leave)
	defer leave()
	defer stop()
	limit := live.MaxPayloadBytes
	if limit <= 0 {
		limit = livecfg.DefaultMaxPayloadBytes
	}
	if r.ContentLength > limit {
		p.fail(413, "request_too_large", "chat request body exceeds gateway limit")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			p.fail(413, "request_too_large", "chat request body exceeds gateway limit")
		} else {
			p.fail(400, "invalid_request_error", "cannot read request body")
		}
		return
	}
	if r.URL.Path == "/v1/chat/completions" {
		h.executeChat(w, r, body, nil)
	} else {
		h.compatChat(w, r, body)
	}
}
