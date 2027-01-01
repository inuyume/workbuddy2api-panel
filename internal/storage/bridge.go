package storage

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/linguo2625469/workbuddy2api-panel/internal/reqlog"
)

// BlobNamespace 常量集中管理，避免各业务模块键名拼写漂移。
const (
	NamespacePoolState     = "pool_state"
	NamespaceUsageBuckets  = "usage_buckets"
	NamespaceCreditHistory = "credit_history"
	metaLegacyMigrated     = "legacy_files_migrated_v1"
)

// blobStoreAdapter 把 *BlobStore 同时适配为 credithist.BlobBackend 与 usage.BlobBackend。
type blobStoreAdapter struct {
	bs *BlobStore
}

func (a blobStoreAdapter) Load() ([]byte, error) {
	data, _, ok, err := a.bs.Load()
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, os.ErrNotExist
	}
	return data, nil
}

func (a blobStoreAdapter) Save(payload []byte) error {
	_, err := a.bs.Save(payload)
	return err
}

// PoolStateStore 实现 pool.StateBackend（kv_blobs["pool_state"]）。
type PoolStateStore struct {
	bs *BlobStore
}

func (s *PoolStateStore) LoadStateData() ([]byte, time.Time, error) {
	data, ts, ok, err := s.bs.Load()
	if err != nil {
		return nil, time.Time{}, err
	}
	if !ok {
		return nil, time.Time{}, os.ErrNotExist
	}
	return data, ts, nil
}

func (s *PoolStateStore) SaveStateData(data []byte) (time.Time, error) {
	return s.bs.Save(data)
}

// CreditHistoryBackend 返回 credithist.BlobBackend 适配器。
func (d *DB) CreditHistoryBackend() interface {
	Load() ([]byte, error)
	Save([]byte) error
} {
	return blobStoreAdapter{bs: d.NewBlobStore(NamespaceCreditHistory)}
}

// UsageBackend 返回 usage.BlobBackend 适配器。
func (d *DB) UsageBackend() interface {
	Load() ([]byte, error)
	Save([]byte) error
} {
	return blobStoreAdapter{bs: d.NewBlobStore(NamespaceUsageBuckets)}
}

// PoolStateBackend 返回 pool.StateBackend 实现。
func (d *DB) PoolStateBackend() interface {
	LoadStateData() ([]byte, time.Time, error)
	SaveStateData([]byte) (time.Time, error)
} {
	return &PoolStateStore{bs: d.NewBlobStore(NamespacePoolState)}
}

// MigrateResult 一次旧文件迁移统计（供日志与面板展示）。
type MigrateResult struct {
	PoolStateMigrated   bool     `json:"pool_state_migrated"`
	UsageMigrated       bool     `json:"usage_migrated"`
	CreditHistMigrated  bool     `json:"credit_history_migrated"`
	RequestLogsImported int      `json:"request_logs_imported"`
	BackupFiles         []string `json:"backup_files,omitempty"`
	Warnings            []string `json:"warnings,omitempty"`
}

// MigrateLegacyFiles 在首次启用 SQLite 时把 dataDir 下旧版文件一次性导入数据库：
//   - state.json            → kv_blobs["pool_state"]
//   - usage.json            → kv_blobs["usage_buckets"]
//   - credit-history.json   → kv_blobs["credit_history"]
//   - request-logs/*.jsonl  → request_logs 表
//
// 防重与安全性保证：
//  1. 以 storage_meta["legacy_files_migrated_v1"] 做全局幂等标记：成功后再次启动直接跳过，
//     绝不会把旧备份重复导入；
//  2. 每个文件只有在「对应表/命名空间当前为空 且 文件解析成功」时才导入——避免覆盖 SQLite 里
//     已经产生的新数据；
//  3. 导入成功的旧文件**不删除**，而是原子改名为 `<原文件名>.migrated-bak` 留存，便于人工核对与回滚；
//     解析失败（内容损坏）的文件不改名、不导入，只记 warning 与日志，不阻塞启动。
func (d *DB) MigrateLegacyFiles(dataDir string) MigrateResult {
	res := MigrateResult{}
	if d == nil || strings.TrimSpace(dataDir) == "" {
		return res
	}
	if _, done, err := d.GetMeta(metaLegacyMigrated); err == nil && done {
		return res
	}

	// 1. state.json（要求至少能 unmarshal 成对象）
	importStateFile := func() {
		p := filepath.Join(dataDir, "state.json")
		raw, err := os.ReadFile(p)
		if err != nil {
			return
		}
		if !looksLikeObject(raw) {
			res.Warnings = append(res.Warnings, "state.json 内容非 JSON 对象，已跳过并保留原文件")
			return
		}
		bs := d.NewBlobStore(NamespacePoolState)
		if _, _, ok, lerr := bs.Load(); lerr == nil && !ok {
			if _, serr := bs.Save(raw); serr != nil {
				res.Warnings = append(res.Warnings, "导入 state.json 写入失败: "+serr.Error())
				return
			}
			res.PoolStateMigrated = true
		}
		if res.PoolStateMigrated {
			if bak, berr := backupFile(p); berr == nil {
				res.BackupFiles = append(res.BackupFiles, bak)
			}
		}
	}
	importStateFile()

	// 2. usage.json
	importUsageFile := func() {
		p := filepath.Join(dataDir, "usage.json")
		raw, err := os.ReadFile(p)
		if err != nil {
			return
		}
		var probe struct {
			Buckets []json.RawMessage `json:"buckets"`
		}
		if json.Unmarshal(raw, &probe) != nil {
			res.Warnings = append(res.Warnings, "usage.json 解析失败，已跳过并保留原文件")
			return
		}
		bs := d.NewBlobStore(NamespaceUsageBuckets)
		if _, _, ok, lerr := bs.Load(); lerr == nil && !ok {
			if _, serr := bs.Save(raw); serr != nil {
				res.Warnings = append(res.Warnings, "导入 usage.json 写入失败: "+serr.Error())
				return
			}
			res.UsageMigrated = true
		}
		if res.UsageMigrated {
			if bak, berr := backupFile(p); berr == nil {
				res.BackupFiles = append(res.BackupFiles, bak)
			}
		}
	}
	importUsageFile()

	// 3. credit-history.json
	importCreditHist := func() {
		p := filepath.Join(dataDir, "credit-history.json")
		raw, err := os.ReadFile(p)
		if err != nil {
			return
		}
		var probe map[string]json.RawMessage
		if json.Unmarshal(raw, &probe) != nil {
			res.Warnings = append(res.Warnings, "credit-history.json 解析失败，已跳过并保留原文件")
			return
		}
		bs := d.NewBlobStore(NamespaceCreditHistory)
		if _, _, ok, lerr := bs.Load(); lerr == nil && !ok {
			if _, serr := bs.Save(raw); serr != nil {
				res.Warnings = append(res.Warnings, "导入 credit-history.json 写入失败: "+serr.Error())
				return
			}
			res.CreditHistMigrated = true
		}
		if res.CreditHistMigrated {
			if bak, berr := backupFile(p); berr == nil {
				res.BackupFiles = append(res.BackupFiles, bak)
			}
		}
	}
	importCreditHist()

	// 4. request-logs/*.jsonl（仅在 request_logs 表为空时导入）
	res.RequestLogsImported = d.importLegacyRequestLogs(filepath.Join(dataDir, "request-logs"), &res)

	if err := d.SetMeta(metaLegacyMigrated, time.Now().UTC().Format(time.RFC3339)); err != nil {
		res.Warnings = append(res.Warnings, "写入迁移标记失败: "+err.Error())
	}
	if res.PoolStateMigrated || res.UsageMigrated || res.CreditHistMigrated || res.RequestLogsImported > 0 {
		log.Printf("[storage] 旧文件迁移完成: state=%v usage=%v credit_history=%v request_logs=%d 行, 备份 %d 个",
			res.PoolStateMigrated, res.UsageMigrated, res.CreditHistMigrated, res.RequestLogsImported, len(res.BackupFiles))
	}
	return res
}

func looksLikeObject(raw []byte) bool {
	var m map[string]json.RawMessage
	return json.Unmarshal(bytes.TrimSpace(raw), &m) == nil
}

func backupFile(src string) (string, error) {
	// 重名时自动追加序号，避免覆盖更早留下的 .migrated-bak。
	bak := src + ".migrated-bak"
	for i := 1; fileExistsErr(bak) == nil; i++ {
		bak = fmt.Sprintf("%s.migrated-bak.%d", src, i)
	}
	if err := os.Rename(src, bak); err != nil {
		return "", err
	}
	return bak, nil
}

func fileExistsErr(p string) error {
	_, err := os.Stat(p)
	return err
}

func (d *DB) importLegacyRequestLogs(dir string, res *MigrateResult) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	// 仅当 request_logs 表当前为空时导入，避免重复插入。
	var count int
	if err := d.sql.QueryRow(`SELECT COUNT(*) FROM request_logs`).Scan(&count); err != nil || count > 0 {
		return 0
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), "requests-") && strings.HasSuffix(e.Name(), ".jsonl") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		return 0
	}
	total := 0
	for _, name := range names {
		p := filepath.Join(dir, name)
		n, err := d.importOneJSONL(p)
		if err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s 导入中断（已导入 %d 行）: %v", name, n, err))
		}
		total += n
		if err == nil {
			if bak, berr := backupFile(p); berr == nil {
				res.BackupFiles = append(res.BackupFiles, bak)
			}
		}
	}
	return total
}

func (d *DB) importOneJSONL(path string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	tx, err := d.sql.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	stmt, err := tx.Prepare(insertReqLogSQL)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64<<10), 2<<20)
	n := 0
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var e reqlog.Event
		if err := json.Unmarshal(line, &e); err != nil {
			continue // 跳过损坏的单行（旧轮转偶发半行），其余行继续导入
		}
		t := e.Time
		if t.IsZero() {
			continue
		}
		if _, err := stmt.Exec(
			t.UnixMilli(), e.RequestID, e.Path, e.Account, e.Model, e.Status, boolToInt(e.OK), e.Outcome,
			e.DurationMs, e.TTFBMs, e.Attempts, e.PromptTokens, e.CompletionTokens, e.TotalTokens,
			e.Credit, boolToInt(e.HasCredit), e.CacheHitTokens, e.CacheMissTokens, e.ClientIP, e.UserAgent,
		); err != nil {
			return n, err
		}
		n++
	}
	if err := scanner.Err(); err != nil {
		return n, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return n, nil
}

// StoreSummary 面板只读接口用的存储概览（不含敏感数据）。
type StoreSummary struct {
	Enabled       bool           `json:"enabled"`
	Path          string         `json:"path,omitempty"`
	Bytes         int64          `json:"bytes"`
	RequestLogs   int64          `json:"request_logs_rows"`
	TaskRuns      int64          `json:"task_runs_rows"`
	MediaTasks    int64          `json:"media_tasks_rows"`
	AccountStates int64          `json:"pool_state_saved"` // 0/1：池状态是否已写入 SQLite
	RecentMigrate *MigrateResult `json:"recent_migration,omitempty"`
}

// Summary 汇总数据库规模与行数供运维观测。
func (d *DB) Summary() StoreSummary {
	s := StoreSummary{Enabled: d != nil}
	if d == nil {
		return s
	}
	s.Path = d.Path()
	s.Bytes = d.Bytes()
	_ = d.sql.QueryRow(`SELECT COUNT(*) FROM request_logs`).Scan(&s.RequestLogs)
	_ = d.sql.QueryRow(`SELECT COUNT(*) FROM task_runs`).Scan(&s.TaskRuns)
	_ = d.sql.QueryRow(`SELECT COUNT(*) FROM media_tasks`).Scan(&s.MediaTasks)
	var one int
	if err := d.sql.QueryRow(`SELECT 1 FROM kv_blobs WHERE namespace=? LIMIT 1`, NamespacePoolState).Scan(&one); err == nil {
		s.AccountStates = 1
	}
	return s
}

var _ = errors.Is
