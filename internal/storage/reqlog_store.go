package storage

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/linguo2625469/workbuddy2api-panel/internal/reqlog"
)

const (
	sqliteDefaultQueue    = 2048
	sqliteDefaultRetDays  = 7
	sqliteDefaultMaxBytes = 100 << 20
	sqliteBatchMax        = 64
)

// ReqLogOptions 控制请求日志 SQLite 归档的写入队列与清理策略。
type ReqLogOptions struct {
	Enabled       bool
	RetentionDays int
	MaxBytes      int64
	QueueSize     int
}

// ReqLogStore 把请求元数据写入 SQLite，支持按条件 SQL 下推过滤查询。
// 队列满时丢弃并计数（绝不阻塞模型聊天热路径）；后台 goroutine 小批量事务提交。
type ReqLogStore struct {
	db        *DB
	opts      ReqLogOptions
	ch        chan reqlog.Event
	stop      chan struct{}
	done      chan struct{}
	closeOnce sync.Once
	dropped   atomic.Uint64
	inserted  atomic.Uint64
	errMu     sync.Mutex
	lastErr   string
}

// NewReqLogStore 启动 SQLite 请求日志归档器。Enabled=false 时仅作空操作（stats.Enabled=false）。
func NewReqLogStore(d *DB, opts ReqLogOptions) *ReqLogStore {
	if opts.RetentionDays <= 0 {
		opts.RetentionDays = sqliteDefaultRetDays
	}
	if opts.MaxBytes <= 0 {
		opts.MaxBytes = sqliteDefaultMaxBytes
	}
	if opts.QueueSize <= 0 {
		opts.QueueSize = sqliteDefaultQueue
	}
	s := &ReqLogStore{
		db:   d,
		opts: opts,
		stop: make(chan struct{}),
		done: make(chan struct{}),
	}
	if !opts.Enabled || d == nil {
		s.opts.Enabled = false
		close(s.done)
		return s
	}
	s.ch = make(chan reqlog.Event, opts.QueueSize)
	go s.run()
	return s
}

func (s *ReqLogStore) setErr(err error) {
	if err == nil {
		return
	}
	s.errMu.Lock()
	s.lastErr = err.Error()
	s.errMu.Unlock()
}

func (s *ReqLogStore) errString() string {
	s.errMu.Lock()
	defer s.errMu.Unlock()
	return s.lastErr
}

// Enqueue 非阻塞投递一条事件（队列满时计 dropped_writes）。
func (s *ReqLogStore) Enqueue(e reqlog.Event) {
	if s == nil || !s.opts.Enabled {
		return
	}
	select {
	case s.ch <- e:
	default:
		s.dropped.Add(1)
	}
}

func (s *ReqLogStore) run() {
	defer close(s.done)
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	batch := make([]reqlog.Event, 0, sqliteBatchMax)
	for {
		select {
		case e := <-s.ch:
			batch = append(batch, e)
			// 凑满小批次或当前队列已排空时提交，降低单条 fsync 开销。
			if len(batch) < sqliteBatchMax && len(s.ch) > 0 {
				continue
			}
			s.flushBatch(batch)
			batch = batch[:0]
		case <-ticker.C:
			if len(batch) > 0 {
				s.flushBatch(batch)
				batch = batch[:0]
			}
			s.prune()
		case <-s.stop:
			// 停机排空：继续收空 channel 内残余事件直到排空后退出。
			for {
				select {
				case e := <-s.ch:
					batch = append(batch, e)
				default:
					if len(batch) > 0 {
						s.flushBatch(batch)
					}
					return
				}
			}
		}
	}
}

const insertReqLogSQL = `INSERT INTO request_logs(
	time_ms, request_id, path, account, model, status, ok, outcome,
	duration_ms, ttfb_ms, attempts, prompt_tokens, completion_tokens, total_tokens,
	credit, credit_known, cache_hit_tokens, cache_miss_tokens, client_ip, user_agent, failure_kind, failure_reason
) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`

func requestValues(e reqlog.Event) []any {
	e = e.Sanitized()
	return []any{
		e.Time.UnixMilli(), e.RequestID, e.Path, e.Account, e.Model, e.Status, boolToInt(e.OK), e.Outcome,
		e.DurationMs, e.TTFBMs, e.Attempts, e.PromptTokens, e.CompletionTokens, e.TotalTokens,
		e.Credit, boolToInt(e.HasCredit), e.CacheHitTokens, e.CacheMissTokens, e.ClientIP, e.UserAgent,
		e.FailureKind, e.FailureReason,
	}
}

func (s *ReqLogStore) flushBatch(events []reqlog.Event) {
	if len(events) == 0 || s.db == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tx, err := s.db.sql.BeginTx(ctx, nil)
	if err != nil {
		s.setErr(err)
		return
	}
	stmt, err := tx.PrepareContext(ctx, insertReqLogSQL)
	if err != nil {
		_ = tx.Rollback()
		s.setErr(err)
		return
	}
	for _, e := range events {
		if e.Time.IsZero() {
			e.Time = time.Now()
		}
		_, err = stmt.ExecContext(ctx, requestValues(e)...)
		if err != nil {
			_ = stmt.Close()
			_ = tx.Rollback()
			s.setErr(err)
			return
		}
	}
	if err := stmt.Close(); err != nil {
		_ = tx.Rollback()
		s.setErr(err)
		return
	}
	if err := tx.Commit(); err != nil {
		s.setErr(err)
		return
	}
	s.inserted.Add(uint64(len(events)))
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// prune 按保留天数与最大字节上限清理最旧的请求日志，并在清理大量行后触发增量收缩。
func (s *ReqLogStore) prune() {
	if s.db == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cutoffMs := time.Now().AddDate(0, 0, -s.opts.RetentionDays).UnixMilli()
	res, err := s.db.sql.ExecContext(ctx, `DELETE FROM request_logs WHERE time_ms < ?`, cutoffMs)
	if err != nil {
		s.setErr(err)
		return
	}
	deleted, _ := res.RowsAffected()

	// 全库大小只做快速排除。达到上限时只估算日志本身（含定长字段、行头及索引），
	// 避免视频回执、用量快照或已释放的页导致日志被连续清空。
	var used, count, logBytes int64
	if err := s.db.sql.QueryRowContext(ctx, `SELECT (page_count-freelist_count)*page_size FROM pragma_page_count,pragma_freelist_count,pragma_page_size`).Scan(&used); err != nil {
		s.setErr(err)
		return
	}
	if s.opts.MaxBytes > 0 && used > s.opts.MaxBytes {
		err := s.db.sql.QueryRowContext(ctx, `SELECT count(*),coalesce(sum(128 + length(CAST((request_id||path||account||model||outcome||client_ip||user_agent||failure_kind||failure_reason) AS BLOB))),0) FROM request_logs`).Scan(&count, &logBytes)
		if err != nil {
			s.setErr(err)
			return
		}
	}
	if logBytes > s.opts.MaxBytes && count > 0 {
		cut := max(int64(1), count-int64(float64(count)*float64(s.opts.MaxBytes)/float64(logBytes)*0.95))
		r, err := s.db.sql.ExecContext(ctx, `DELETE FROM request_logs WHERE id IN (SELECT id FROM request_logs ORDER BY time_ms ASC, id ASC LIMIT ?)`, cut)
		if err != nil {
			s.setErr(err)
			return
		}
		n, _ := r.RowsAffected()
		deleted += n
	}
	if deleted > 0 {
		// 增量回收空闲页，避免删完数据文件仍只增不减。
		if _, err := s.db.sql.ExecContext(ctx, `PRAGMA incremental_vacuum(512)`); err != nil {
			// 未开启 auto_vacuum 时只是提示级失败，不记为致命错误。
			log.Printf("[storage] incremental_vacuum skipped: %v", err)
		}
	}
}

// Read 按过滤条件从 SQLite 查询，按事件时间倒序（同毫秒用自增 id 保证后写的在前），最多返回 limit 条。
// SQL 下推过滤取代了「每次全量读出再排序」，降低面板轮询开销。
func (s *ReqLogStore) Read(limit int, f reqlog.Filter) ([]reqlog.Event, error) {
	if s == nil || s.db == nil || !s.opts.Enabled {
		return nil, nil
	}
	if limit <= 0 {
		limit = 200
	}
	if limit > 1000 {
		limit = 1000
	}
	return s.db.RequestLogs(context.Background(), limit, f)
}

// RequestLogs also serves bounded exports, independent of the UI page size.
func (d *DB) RequestLogs(ctx context.Context, limit int, f reqlog.Filter) ([]reqlog.Event, error) {
	limit = max(1, min(limit, MaxHistoryRows+1))
	var sb strings.Builder
	sb.WriteString(`SELECT time_ms, request_id, path, account, model, status, ok, outcome,
		duration_ms, ttfb_ms, attempts, prompt_tokens, completion_tokens, total_tokens,
		credit, credit_known, cache_hit_tokens, cache_miss_tokens, client_ip, user_agent, failure_kind, failure_reason
		FROM request_logs WHERE 1=1`)
	args := make([]any, 0, 12)
	if f.Outcome != "" {
		sb.WriteString(` AND outcome = ?`)
		args = append(args, f.Outcome)
	}
	addLike := func(col, needle string) {
		if strings.TrimSpace(needle) == "" {
			return
		}
		// LIKE 默认对 ASCII 大小写不敏感（与旧 containsFold 对英文/数字一致）；
		// 转义 % 与 _ 避免用户输入通配符意外扩大匹配。
		esc := escapeLike(strings.ToLower(needle))
		sb.WriteString(` AND LOWER(` + col + `) LIKE ? ESCAPE '\'`)
		args = append(args, "%"+esc+"%")
	}
	addLike("account", f.Account)
	addLike("model", f.Model)
	addLike("client_ip", f.ClientIP)
	addLike("user_agent", f.UserAgent)
	for _, term := range strings.Fields(f.Query) {
		addLike(`account||' '||model||' '||client_ip||' '||user_agent||' '||request_id||' '||path||' '||failure_kind||' '||failure_reason`, term)
	}
	if !f.From.IsZero() {
		sb.WriteString(` AND time_ms >= ?`)
		args = append(args, f.From.UnixMilli())
	}
	if !f.To.IsZero() {
		sb.WriteString(` AND time_ms <= ?`)
		args = append(args, f.To.UnixMilli())
	}
	sb.WriteString(` ORDER BY time_ms DESC, id DESC LIMIT ?`)
	args = append(args, limit)

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	rows, err := d.sql.QueryContext(ctx, sb.String(), args...)
	if err != nil {
		return nil, fmt.Errorf("query request_logs: %w", err)
	}
	defer rows.Close()

	out := make([]reqlog.Event, 0, limit)
	for rows.Next() {
		var (
			e      reqlog.Event
			ms     int64
			ok, ck int
		)
		if err := rows.Scan(
			&ms, &e.RequestID, &e.Path, &e.Account, &e.Model, &e.Status, &ok, &e.Outcome,
			&e.DurationMs, &e.TTFBMs, &e.Attempts, &e.PromptTokens, &e.CompletionTokens, &e.TotalTokens,
			&e.Credit, &ck, &e.CacheHitTokens, &e.CacheMissTokens, &e.ClientIP, &e.UserAgent,
			&e.FailureKind, &e.FailureReason,
		); err != nil {
			return nil, err
		}
		e.Time = time.UnixMilli(ms)
		e.OK = ok != 0
		e.HasCredit = ck != 0
		out = append(out, e.Sanitized())
	}
	return out, rows.Err()
}

func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

// Stats 返回归档状态（与面板 ArchiveStats 契约兼容：Files=数据库文件个数，Bytes=数据库文件体积）。
func (s *ReqLogStore) Stats() reqlog.ArchiveStats {
	if s == nil {
		return reqlog.ArchiveStats{}
	}
	out := reqlog.ArchiveStats{
		Enabled:       s.opts.Enabled,
		Dir:           "",
		DroppedWrites: s.dropped.Load(),
		LastError:     s.errString(),
		Backend:       "sqlite",
	}
	if s.db != nil {
		out.Dir = s.db.Path()
		if s.opts.Enabled {
			out.Files = 1
			out.Bytes = s.db.Bytes()
		}
	}
	return out
}

// Close 停止归档 goroutine 并排空已入队事件（幂等）。
func (s *ReqLogStore) Close() {
	if s == nil {
		return
	}
	s.closeOnce.Do(func() {
		if s.opts.Enabled {
			close(s.stop)
			<-s.done
		}
	})
}

// 编译期接口检查：确认满足 reqlog 定义的存储后端接口（在 reqlog 侧声明）。
var _ interface {
	Enqueue(reqlog.Event)
	Read(int, reqlog.Filter) ([]reqlog.Event, error)
	Stats() reqlog.ArchiveStats
	Close()
} = (*ReqLogStore)(nil)

var _ = sql.ErrNoRows
