package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// VideoTask.Model includes the account realm. New terminal receipts omit
// temporary URLs; a read-only owner poll can supply them without a new charge.
type VideoTask struct {
	ID, UID, Model, Status string
	Result                 json.RawMessage
}

func (d *DB) CreateVideo(ctx context.Context, task VideoTask) error {
	_, err := d.sql.ExecContext(ctx, `INSERT INTO media_tasks(task_id,uid,model,status,result,updated_at) VALUES(?,?,?,?,?,?)`,
		task.ID, task.UID, task.Model, task.Status, []byte(task.Result), time.Now().Unix())
	return err
}

func (d *DB) Video(ctx context.Context, id string) (VideoTask, error) {
	task := VideoTask{ID: id}
	err := d.sql.QueryRowContext(ctx, `SELECT uid,model,status,result FROM media_tasks WHERE task_id=?`, id).
		Scan(&task.UID, &task.Model, &task.Status, &task.Result)
	return task, err
}

// Terminal results are immutable. Only the winner of concurrent polls may
// charge usage, and a late progress reply must never erase a finished video.
func (d *DB) UpdateVideo(ctx context.Context, task VideoTask) (json.RawMessage, bool, error) {
	// Usage may arrive only on submission or on a progress response. Merge
	// fields in the same statement as the status transition, even across polls.
	var raw []byte
	err := d.sql.QueryRowContext(ctx, `UPDATE media_tasks
		SET result=CAST(json_patch(CAST(result AS TEXT), ?) AS BLOB),status=?,updated_at=?
		WHERE task_id=? AND uid=? AND model=? AND status NOT IN ('completed','failed') RETURNING result`,
		string(task.Result), task.Status, time.Now().Unix(), task.ID, task.UID, task.Model).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		err = d.sql.QueryRowContext(ctx, `SELECT result FROM media_tasks WHERE task_id=? AND uid=? AND model=?`, task.ID, task.UID, task.Model).Scan(&raw)
		return raw, false, err
	}
	return raw, err == nil, err
}
