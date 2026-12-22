package client

import (
	"bytes"
	"database/sql/driver"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"graviton/internal/storage"
	"modernc.org/sqlite"
)

// Keep snapshots in memory until the whole switch completes, including launch
// and readback. The SQLite online backup includes committed WAL pages.
type switchRecovery struct {
	files          []fileSnapshot
	db             driver.Conn
	dbPath         string
	undoCredential func() error
	launched       *os.Process
	reopen         func() error
}

type fileSnapshot struct {
	path   string
	data   []byte
	exists bool
}

func (r *switchRecovery) capture(path string) error {
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	r.files = append(r.files, fileSnapshot{path, data, err == nil})
	return nil
}

func (f fileSnapshot) restore() error {
	if !f.exists {
		if err := os.Remove(f.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	if now, err := os.ReadFile(f.path); err == nil && bytes.Equal(f.data, now) {
		return nil
	}
	return storage.AtomicWrite(f.path, f.data)
}

func copySQLite(src driver.Conn, dst string) (driver.Conn, error) {
	backup, err := src.(interface {
		NewBackup(string) (*sqlite.Backup, error)
	}).NewBackup(dst)
	if err != nil {
		return nil, err
	}
	if _, err = backup.Step(-1); err != nil {
		_ = backup.Finish()
		return nil, err
	}
	return backup.Commit()
}

func (r *switchRecovery) captureStorage(dir string) error {
	if err := r.capture(filepath.Join(dir, "storage.json")); err != nil {
		return err
	}
	r.dbPath = filepath.Join(dir, "state.vscdb")
	if _, err := os.Stat(r.dbPath); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	db, err := new(sqlite.Driver).Open(r.dbPath)
	if err != nil {
		return err
	}
	defer db.Close()
	r.db, err = copySQLite(db, ":memory:")
	return err
}

func (r *switchRecovery) finish(result *error) {
	if r.launched != nil {
		defer r.launched.Release()
	}
	if r.db != nil {
		defer r.db.Close()
	}
	if *result == nil {
		return
	}
	if r.launched != nil {
		if err := closeAndWait(uint32(r.launched.Pid), 10*time.Second, nil); err != nil {
			*result = fmt.Errorf("%w；新客户端可能仍在运行，未覆盖正在使用的数据，请核对当前账号: %v", *result, err)
			return
		}
	}
	var failures []error
	if r.db != nil {
		db, err := copySQLite(r.db, r.dbPath)
		if err == nil {
			err = db.Close()
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("恢复数据库失败: %w", err))
		}
	}
	for _, file := range r.files {
		if err := file.restore(); err != nil {
			failures = append(failures, fmt.Errorf("恢复 %s 失败: %w", filepath.Base(file.path), err))
		}
	}
	if r.undoCredential != nil {
		if err := r.undoCredential(); err != nil {
			failures = append(failures, fmt.Errorf("恢复原登录凭据失败: %w", err))
		}
	}
	if err := errors.Join(failures...); err != nil {
		*result = fmt.Errorf("%w；回滚未完成，请核对客户端状态: %v", *result, err)
		return
	}
	if r.reopen != nil {
		if err := r.reopen(); err != nil {
			*result = fmt.Errorf("%w；已恢复原数据，但重新打开原客户端失败: %v", *result, err)
		}
	}
}
