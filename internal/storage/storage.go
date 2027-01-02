// Package storage 提供网关统一的 SQLite 持久化底座（纯 Go 驱动 modernc.org/sqlite，
// 保持 CGO_ENABLED=0 单文件跨平台编译）。
//
// 存储边界（与需求约定一致）：
//   - 入库：账号池运行态（冷却/熔断/积分/排程游标）、逐请求用量桶、积分变动账本、
//     请求元数据日志（request_logs）、任务执行历史（task_runs）；
//   - 仍留文件：config.json（深合并热生效）与 auths/*.json（凭证原子写回、login.sh 兼容）、
//     model.json / output_probes.json（外部脚本生成的只读参考文件）。
//
// 并发约束：打开文件数据库时限定 SetMaxOpenConns(1)，配合 WAL + busy_timeout，
// 杜绝多连接并发写导致的 SQLITE_BUSY；业务模块各自持有自己的互斥锁与批量队列。
package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// SchemaVersion 当前数据库结构版本（写入 PRAGMA user_version）。
const SchemaVersion = 3

const MaxHistoryRows = 10000

// DB 包装 *sql.DB，附加底层文件路径信息供统计与备份展示。
type DB struct {
	sql  *sql.DB
	path string
}

// Open 打开（不存在则创建）SQLite 数据库并完成 schema 迁移。
// path 为 ":memory:" 时创建纯内存库（测试用）。目录不存在时自动创建。
func Open(path string) (*DB, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return nil, errors.New("storage: sqlite path is empty")
	}
	var dsn string
	if trimmed == ":memory:" {
		dsn = "file::memory:?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(1)"
	} else {
		abs, err := filepath.Abs(trimmed)
		if err != nil {
			return nil, fmt.Errorf("storage: resolve abs path: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			return nil, fmt.Errorf("storage: mkdir %s: %w", filepath.Dir(abs), err)
		}
		q := url.Values{}
		q.Add("_pragma", "busy_timeout(5000)")
		q.Add("_pragma", "journal_mode(WAL)")
		q.Add("_pragma", "synchronous(NORMAL)")
		q.Add("_pragma", "foreign_keys(1)")
		dsn = (&url.URL{Scheme: "file", Path: abs, RawQuery: q.Encode()}).String()
	}
	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("storage: open sqlite: %w", err)
	}
	// 单连接串行化：彻底避免多连接并发写触发 SQLITE_BUSY（死锁保险），
	// 同时保证 :memory: 模式下不会切到空库。
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)
	sqlDB.SetConnMaxLifetime(0)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("storage: ping sqlite: %w", err)
	}
	d := &DB{sql: sqlDB, path: trimmed}
	if err := d.migrate(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	return d, nil
}

// Close 关闭数据库连接（调用方需确保各业务模块已先 Stop/Close 刷完数据）。
func (d *DB) Close() error {
	if d == nil || d.sql == nil {
		return nil
	}
	return d.sql.Close()
}

// Path 返回数据库文件路径（或 ":memory:"）。
func (d *DB) Path() string {
	if d == nil {
		return ""
	}
	return d.path
}

// SQL 暴露底层 *sql.DB（供本包内部或后续扩展模块执行事务）。
func (d *DB) SQL() *sql.DB {
	if d == nil {
		return nil
	}
	return d.sql
}

// Bytes 返回数据库主文件（非 WAL 临时文件）当前字节数；内存库返回 0。
func (d *DB) Bytes() int64 {
	if d == nil || d.path == "" || d.path == ":memory:" {
		return 0
	}
	if st, err := os.Stat(d.path); err == nil {
		return st.Size()
	}
	return 0
}

// Checkpoint 执行一次 WAL 截断（可选备份前或关闭前调用，压缩 WAL 文件体积）。
func (d *DB) Checkpoint(ctx context.Context) {
	if d == nil || d.sql == nil {
		return
	}
	if _, err := d.sql.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		log.Printf("[storage] wal_checkpoint failed: %v", err)
	}
}

// SetMeta / GetMeta 读写 storage_meta 键值表（用于记录一次性导入标记等元数据）。
func (d *DB) SetMeta(key, value string) error {
	_, err := d.sql.Exec(`INSERT INTO storage_meta(key, value, updated_at_ms) VALUES(?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at_ms=excluded.updated_at_ms`,
		key, value, time.Now().UnixMilli())
	return err
}

func (d *DB) GetMeta(key string) (string, bool, error) {
	var v string
	err := d.sql.QueryRow(`SELECT value FROM storage_meta WHERE key=?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return v, true, nil
}

func (d *DB) migrate(ctx context.Context) error {
	var version int
	if err := d.sql.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return fmt.Errorf("storage: read user_version: %w", err)
	}
	if version >= SchemaVersion {
		return nil
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("storage: begin migrate tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	stmts := []string{
		`CREATE TABLE IF NOT EXISTS storage_meta (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL,
			updated_at_ms INTEGER NOT NULL
		)`,
		// kv_blobs：用于池运行态 / 用量桶 / 积分账本快照式 JSON（各自独立 key，隔离不互踩）。
		`CREATE TABLE IF NOT EXISTS kv_blobs (
			namespace TEXT PRIMARY KEY,
			payload BLOB NOT NULL,
			updated_at_ms INTEGER NOT NULL
		)`,
		// request_logs：请求元数据归档（无提示词/响应正文/凭证）。
		// account / model / client_ip / user_agent 按面板筛选口径做子串匹配，time_ms 索引保证区间+倒序性能。
		`CREATE TABLE IF NOT EXISTS request_logs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			time_ms INTEGER NOT NULL,
			request_id TEXT NOT NULL DEFAULT '',
			path TEXT NOT NULL DEFAULT '',
			account TEXT NOT NULL DEFAULT '',
			model TEXT NOT NULL DEFAULT '',
			status INTEGER NOT NULL DEFAULT 0,
			ok INTEGER NOT NULL DEFAULT 0,
			outcome TEXT NOT NULL DEFAULT '',
			duration_ms INTEGER NOT NULL DEFAULT 0,
			ttfb_ms INTEGER NOT NULL DEFAULT 0,
			attempts INTEGER NOT NULL DEFAULT 0,
			prompt_tokens INTEGER NOT NULL DEFAULT 0,
			completion_tokens INTEGER NOT NULL DEFAULT 0,
			total_tokens INTEGER NOT NULL DEFAULT 0,
			credit REAL NOT NULL DEFAULT 0,
			credit_known INTEGER NOT NULL DEFAULT 0,
			cache_hit_tokens INTEGER NOT NULL DEFAULT 0,
			cache_miss_tokens INTEGER NOT NULL DEFAULT 0,
			client_ip TEXT NOT NULL DEFAULT '',
			user_agent TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_request_logs_time ON request_logs(time_ms DESC, id DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_request_logs_request_id ON request_logs(request_id)`,
		`CREATE INDEX IF NOT EXISTS idx_request_logs_outcome_time ON request_logs(outcome, time_ms DESC)`,
		// task_runs：定时/手动任务执行历史（一行一次账号任务执行尝试，供运维回溯与去重核对）。
		`CREATE TABLE IF NOT EXISTS task_runs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			started_at_ms INTEGER NOT NULL,
			finished_at_ms INTEGER NOT NULL DEFAULT 0,
			task_type TEXT NOT NULL,
			uid TEXT NOT NULL DEFAULT '',
			account TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT '',
			detail TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_task_runs_started ON task_runs(started_at_ms DESC, id DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_task_runs_type_uid ON task_runs(task_type, uid, started_at_ms DESC)`,
		// 原始提示词、输入图片和凭证不入库。只保存查询归属及规范化回执。
		`CREATE TABLE IF NOT EXISTS media_tasks (
			task_id TEXT PRIMARY KEY,
			uid TEXT NOT NULL,
			model TEXT NOT NULL,
			status TEXT NOT NULL,
			result BLOB NOT NULL,
			updated_at INTEGER NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_media_updated ON media_tasks(updated_at)`,
	}
	for _, stmt := range stmts {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("storage: migrate stmt: %w\n%s", err, stmt)
		}
	}
	// Add columns independently, including on partially upgraded copies. Older
	// requests have no known reason; keep the empty value rather than guessing.
	for _, col := range []string{"failure_kind", "failure_reason"} {
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pragma_table_info('request_logs') WHERE name=?)`, col).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			if _, err := tx.ExecContext(ctx, `ALTER TABLE request_logs ADD COLUMN `+col+` TEXT NOT NULL DEFAULT ''`); err != nil {
				return fmt.Errorf("storage: add %s: %w", col, err)
			}
		}
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", SchemaVersion)); err != nil {
		return fmt.Errorf("storage: set user_version: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("storage: commit migrate: %w", err)
	}
	log.Printf("[storage] SQLite schema ready (version=%d, path=%s)", SchemaVersion, d.path)
	return nil
}
