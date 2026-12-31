package panel

import (
	"net/http"

	"github.com/linguo2625469/workbuddy2api-panel/internal/storage"
)

// getStorage 返回 SQLite 数据库概览与最近 50 条定时任务执行记录（只读，无敏感凭证）。
func (p *Panel) getStorage(w http.ResponseWriter, r *http.Request) {
	if p.cfg.StorageDB == nil {
		writeErr(w, http.StatusNotImplemented, "sqlite storage not available")
		return
	}
	var runs []storage.TaskRun
	if v := r.URL.Query().Get("task_runs_limit"); v != "0" {
		runs, _ = p.cfg.StorageDB.RecentTaskRuns(50, r.URL.Query().Get("task_type"), r.URL.Query().Get("uid"))
	}
	if runs == nil {
		runs = []storage.TaskRun{}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"storage":   p.cfg.StorageDB.Summary(),
		"task_runs": runs,
	})
}
