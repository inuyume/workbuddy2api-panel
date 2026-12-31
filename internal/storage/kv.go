package storage

import (
	"database/sql"
	"errors"
	"time"
)

// BlobStore 按命名空间存取二进制/JSON 快照，供 pool 状态、usage 桶与 credithist 账本使用。
type BlobStore struct {
	db        *DB
	namespace string
}

// NewBlobStore 创建指定命名空间的存取器（如 "pool_state"、"usage_buckets"、"credit_history"）。
func (d *DB) NewBlobStore(namespace string) *BlobStore {
	return &BlobStore{db: d, namespace: namespace}
}

// Load 读取该命名空间的 payload 与最近写入时间。
func (s *BlobStore) Load() ([]byte, time.Time, bool, error) {
	if s == nil || s.db == nil {
		return nil, time.Time{}, false, nil
	}
	var (
		raw []byte
		ms  int64
	)
	err := s.db.sql.QueryRow(`SELECT payload, updated_at_ms FROM kv_blobs WHERE namespace=?`, s.namespace).Scan(&raw, &ms)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, time.Time{}, false, nil
	}
	if err != nil {
		return nil, time.Time{}, false, err
	}
	return raw, time.UnixMilli(ms), true, nil
}

// Save 原子 UPSERT 该命名空间的 payload，返回写入时刻供调用方同步状态时间戳。
func (s *BlobStore) Save(payload []byte) (time.Time, error) {
	now := time.Now()
	if s == nil || s.db == nil {
		return now, nil
	}
	_, err := s.db.sql.Exec(`INSERT INTO kv_blobs(namespace, payload, updated_at_ms) VALUES(?, ?, ?)
		ON CONFLICT(namespace) DO UPDATE SET payload=excluded.payload, updated_at_ms=excluded.updated_at_ms`,
		s.namespace, payload, now.UnixMilli())
	return now, err
}
