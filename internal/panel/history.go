package panel

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/linguo2625469/workbuddy2api-panel/internal/reqlog"
	"github.com/linguo2625469/workbuddy2api-panel/internal/storage"
)

type historyFilter struct {
	limit    int
	requests reqlog.Filter
	tasks    storage.TaskFilter
}

// Listing and export have identical inclusive time and search semantics. Never
// silently expand a bad interval to the whole archive.
func historyFilters(w http.ResponseWriter, r *http.Request) (historyFilter, bool) {
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	from, to := parseTimeParam(q.Get("from")), parseTimeParam(q.Get("to"))
	if q.Get("from") != "" && from.IsZero() || q.Get("to") != "" && to.IsZero() || !to.IsZero() && from.After(to) {
		writeErr(w, 400, "时间范围无效")
		return historyFilter{}, false
	}
	if len(q.Get("q")) > 512 || len(strings.Fields(q.Get("q"))) > 16 {
		writeErr(w, 400, "搜索条件过长")
		return historyFilter{}, false
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	if limit <= 0 {
		limit = 200
	}
	return historyFilter{
		limit:    min(1000, limit),
		requests: reqlog.Filter{From: from, To: to, Query: q.Get("q"), Account: q.Get("account"), Outcome: q.Get("outcome"), Model: q.Get("model"), ClientIP: q.Get("client_ip"), UserAgent: q.Get("user_agent")},
		tasks:    storage.TaskFilter{From: from, To: to, Account: q.Get("account"), UID: q.Get("uid"), Type: q.Get("task_type"), Status: q.Get("status")},
	}, true
}

func (p *Panel) taskRuns(w http.ResponseWriter, r *http.Request) {
	if p.cfg.StorageDB == nil {
		writeErr(w, 501, "任务存储未启用")
		return
	}
	f, ok := historyFilters(w, r)
	if !ok {
		return
	}
	rows, err := p.cfg.StorageDB.TaskRuns(r.Context(), f.limit, f.tasks)
	if err != nil {
		writeErr(w, 500, "读取任务历史失败")
		return
	}
	writeJSON(w, 200, map[string]any{"entries": rows, "limit": f.limit})
}

func accountAlias(label string) string {
	if label == "" || label == "-" {
		return ""
	}
	digest := sha256.Sum256([]byte(label))
	return fmt.Sprintf("acct-%x", digest[:6])
}

// Export metadata only. Do not use the runtime log ring, the account files,
// video receipts, arbitrary task details or client headers as an export source.
func (p *Panel) exportHistory(w http.ResponseWriter, r *http.Request) {
	if p.cfg.StorageDB == nil {
		writeErr(w, 501, "历史存储未启用")
		return
	}
	f, ok := historyFilters(w, r)
	if !ok {
		return
	}
	if !p.exportMu.TryLock() {
		writeErr(w, 409, "正在导出，请稍后重试")
		return
	}
	defer p.exportMu.Unlock()
	const limit = storage.MaxHistoryRows + 1
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	kind := r.URL.Query().Get("kind")
	tooMany := func(n int) bool {
		if n < limit {
			return false
		}
		writeErr(w, 413, "导出超过 10000 条，请缩小时间范围")
		return true
	}
	switch kind {
	case "requests":
		if p.cfg.RequestLog == nil || !p.cfg.RequestLog.Snapshot().Archive.Enabled {
			writeErr(w, 409, "请求归档已关闭")
			return
		}
		rows, err := p.cfg.StorageDB.RequestLogs(r.Context(), limit, f.requests)
		if err != nil {
			writeErr(w, 500, "读取请求记录失败")
			return
		}
		if tooMany(len(rows)) {
			return
		}
		for _, e := range rows {
			e.ClientIP, e.UserAgent, e.Account = "", "", accountAlias(e.Account)
			if err := enc.Encode(e); err != nil {
				writeErr(w, 500, "导出请求记录失败")
				return
			}
		}
	case "tasks":
		rows, err := p.cfg.StorageDB.TaskRuns(r.Context(), limit, f.tasks)
		if err != nil {
			writeErr(w, 500, "读取任务历史失败")
			return
		}
		if tooMany(len(rows)) {
			return
		}
		for _, e := range rows {
			if e.Account == "" {
				e.Account = e.UID
			}
			e.UID, e.Account = "", accountAlias(e.Account)
			if err := enc.Encode(e); err != nil {
				writeErr(w, 500, "导出任务历史失败")
				return
			}
		}
	default:
		writeErr(w, 400, "请选择请求记录或任务历史")
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+kind+`.ndjson"`)
	w.Header().Set("Content-Length", strconv.Itoa(buf.Len()))
	_, _ = buf.WriteTo(w)
}
