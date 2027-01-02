package storage

import (
	"context"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/linguo2625469/workbuddy2api-panel/internal/reqlog"
)

// TaskRun 一次账号级任务执行记录（签到 / 保活 / 旅行 / 成长任务 / 补偿等）。
type TaskRun struct {
	ID         int64     `json:"id"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
	TaskType   string    `json:"task_type"`
	UID        string    `json:"uid,omitempty"`
	Account    string    `json:"account,omitempty"`
	Status     string    `json:"status"` // success / skipped / failed
	Detail     string    `json:"detail,omitempty"`
}

// Historical detail could be err.Error(), including whole response bodies.
// Accept only scheduler constants and known failure kinds, on write and read.
func taskDetail(detail string) string {
	switch detail {
	case "daily checkin ok", "签到成功":
		return "签到成功"
	case "already checked in today", "今天已签到":
		return "今天已签到"
	case "activity reported", "活跃上报成功":
		return "活跃上报成功"
	case "token refreshed", "凭证已刷新":
		return "凭证已刷新"
	case "session revoked":
		return reqlog.FailureReason("session_revoked")
	case "余额查询失败，保留上次快照", "刷新失败，请检查网络和凭证文件写入权限", "授权已撤销，请重新登录", "连续 3 次 12153，已禁用，请重新登录":
		return detail
	}
	return reqlog.FailureReason(strings.TrimPrefix(detail, "刷新失败："))
}

func (r *TaskRun) sanitize() {
	r.Account = reqlog.SafeLabel(r.Account)
	r.UID = reqlog.SafeID(r.UID)
	r.TaskType = reqlog.SafeID(r.TaskType)
	switch r.Status {
	case "success", "failed", "skipped":
	default:
		r.Status = ""
	}
	if taskDetail(r.Detail) == "" {
		r.Detail = ""
	}
}

// RecordTaskRun 写入一条任务执行记录。
func (d *DB) RecordTaskRun(r TaskRun) error {
	if d == nil {
		return nil
	}
	r.sanitize()
	start := r.StartedAt
	if start.IsZero() {
		start = time.Now()
	}
	fin := r.FinishedAt
	if fin.IsZero() {
		fin = start
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err := d.sql.ExecContext(ctx, `INSERT INTO task_runs
		(started_at_ms, finished_at_ms, task_type, uid, account, status, detail) VALUES(?,?,?,?,?,?,?)`,
		start.UnixMilli(), fin.UnixMilli(), r.TaskType, r.UID, r.Account, r.Status, r.Detail)
	return err
}

// RecentTaskRuns 返回最近 limit 条任务执行历史（新→旧）；可按 taskType / uid 过滤。
func (d *DB) RecentTaskRuns(limit int, taskType, uid string) ([]TaskRun, error) {
	if d == nil {
		return []TaskRun{}, nil
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	return d.TaskRuns(context.Background(), limit, TaskFilter{Type: taskType, UID: uid})
}

type TaskFilter struct {
	Type, UID, Account, Status string
	From, To                   time.Time
}

func (d *DB) TaskRuns(ctx context.Context, limit int, f TaskFilter) ([]TaskRun, error) {
	limit = max(1, min(limit, MaxHistoryRows+1))
	q := `SELECT id, started_at_ms, finished_at_ms, task_type, uid, account, status, detail FROM task_runs WHERE 1=1`
	args := make([]any, 0, 8)
	if f.Type != "" {
		q += ` AND task_type=?`
		args = append(args, f.Type)
	}
	if f.UID != "" {
		q += ` AND uid=?`
		args = append(args, f.UID)
	}
	if f.Account != "" {
		q += ` AND (account LIKE ? ESCAPE '\' OR uid LIKE ? ESCAPE '\')`
		term := "%" + escapeLike(f.Account) + "%"
		args = append(args, term, term)
	}
	if f.Status != "" {
		q += ` AND status=?`
		args = append(args, f.Status)
	}
	if !f.From.IsZero() {
		q += ` AND started_at_ms>=?`
		args = append(args, f.From.UnixMilli())
	}
	if !f.To.IsZero() {
		q += ` AND started_at_ms<=?`
		args = append(args, f.To.UnixMilli())
	}
	q += ` ORDER BY started_at_ms DESC, id DESC LIMIT ?`
	args = append(args, limit)

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	rows, err := d.sql.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TaskRun, 0, limit)
	for rows.Next() {
		var r TaskRun
		var sMs, fMs int64
		if err := rows.Scan(&r.ID, &sMs, &fMs, &r.TaskType, &r.UID, &r.Account, &r.Status, &r.Detail); err != nil {
			return nil, err
		}
		r.StartedAt = time.UnixMilli(sMs)
		r.FinishedAt = time.UnixMilli(fMs)
		r.sanitize()
		r.Detail = taskDetail(r.Detail)
		out = append(out, r)
	}
	return out, rows.Err()
}

// AsyncTaskRunWriter 为 scheduler.RunObserver 提供非阻塞缓冲写入队列。
// 队列满时丢弃并记日志（绝不阻塞签到/保活主流程）；Close 排空残余记录后退出。
type AsyncTaskRunWriter struct {
	db   *DB
	ch   chan TaskRun
	done chan struct{}
	stop chan struct{}
	once sync.Once
	errN atomic.Uint64
}

func NewAsyncTaskRunWriter(d *DB, capacity int) *AsyncTaskRunWriter {
	if capacity <= 0 {
		capacity = 512
	}
	w := &AsyncTaskRunWriter{
		db:   d,
		ch:   make(chan TaskRun, capacity),
		stop: make(chan struct{}),
		done: make(chan struct{}),
	}
	go w.run()
	return w
}

func (w *AsyncTaskRunWriter) run() {
	defer close(w.done)
	flush := func(batch []TaskRun) {
		for _, r := range batch {
			if err := w.db.RecordTaskRun(r); err != nil { // 记录失败不打穿主流程
				if n := w.errN.Add(1); n == 1 || n%50 == 0 {
					log.Printf("[storage] task_runs 写入失败（累计 %d 次）: %v", n, err)
				}
			}
		}
	}
	var batch []TaskRun
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case r := <-w.ch:
			batch = append(batch, r)
			if len(batch) >= 32 {
				flush(batch)
				batch = batch[:0]
			}
		case <-ticker.C:
			if len(batch) > 0 {
				flush(batch)
				batch = batch[:0]
			}
		case <-w.stop:
			for {
				select {
				case r := <-w.ch:
					batch = append(batch, r)
				default:
					flush(batch)
					return
				}
			}
		}
	}
}

// Enqueue 非阻塞提交一条任务执行记录。
func (w *AsyncTaskRunWriter) Enqueue(r TaskRun) {
	if w == nil || w.db == nil {
		return
	}
	select {
	case w.ch <- r:
	default:
	}
}

func (w *AsyncTaskRunWriter) Close() {
	if w == nil {
		return
	}
	w.once.Do(func() {
		close(w.stop)
		<-w.done
	})
}
