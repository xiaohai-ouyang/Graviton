package client

import (
	"database/sql"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLegacyDetectionFailureStopsBeforeWrite(t *testing.T) {
	cs := NewClientSwitcher(t.TempDir())
	expected := errors.New("snapshot failed")
	cs.findMain = func() (*ProcessInfo, error) { return nil, expected }
	path := filepath.Join(t.TempDir(), "state.vscdb")
	_, err := cs.switchLegacy(nil, "client.exe", path)
	require.ErrorIs(t, err, expected)
	require.NoFileExists(t, path)
}

func TestSwitchRecovery(t *testing.T) {
	for _, fail := range []bool{true, false} {
		name := "commit"
		if fail {
			name = "rollback"
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "state.vscdb")
			config := filepath.Join(dir, "storage.json")
			createTestItemTable(t, path)
			db, err := sql.Open("sqlite", path)
			require.NoError(t, err)
			defer db.Close()
			_, err = db.Exec("PRAGMA journal_mode=WAL; INSERT INTO ItemTable VALUES ('setting','before')")
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(config, []byte("before"), 0600))
			restored, reopened := false, false
			recovery := switchRecovery{
				undoCredential: func() error { restored = true; return nil },
				reopen:         func() error { require.True(t, restored); reopened = true; return nil },
			}
			require.NoError(t, recovery.captureStorage(dir))
			_, err = db.Exec("UPDATE ItemTable SET value='after'")
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(config, []byte("after"), 0600))
			var result error
			want := "after"
			failure := errors.New("launch failed")
			if fail {
				result = failure
				want = "before"
			}
			recovery.finish(&result)
			if fail {
				require.Equal(t, failure, result)
			} else {
				require.NoError(t, result)
			}
			require.Equal(t, fail, restored)
			require.Equal(t, fail, reopened)
			data, err := os.ReadFile(config)
			require.NoError(t, err)
			require.Equal(t, want, string(data))
			var got string
			require.NoError(t, db.QueryRow("SELECT value FROM ItemTable WHERE key='setting'").Scan(&got))
			require.Equal(t, want, got)
		})
	}
}

func TestSwitchRecoveryReportsFailure(t *testing.T) {
	r := switchRecovery{undoCredential: func() error { return errors.New("write denied") }}
	dir := t.TempDir()
	require.NoError(t, r.captureStorage(dir))
	path := filepath.Join(dir, "storage.json")
	require.NoError(t, os.WriteFile(path, []byte("{}"), 0600))
	original := errors.New("launch failed")
	err := original
	r.finish(&err)
	require.ErrorIs(t, err, original)
	require.ErrorContains(t, err, "write denied")
	require.NoFileExists(t, path)
}

func TestRecoveryDoesNotUndoLiveSession(t *testing.T) {
	// Use an already exited test process to model an updater handoff.
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	require.NoError(t, cmd.Run())
	unexpected := func() error {
		t.Fatal("启动完成后不应恢复旧账号或重新打开旧客户端")
		return nil
	}
	r := switchRecovery{launched: cmd.Process, undoCredential: unexpected, reopen: unexpected}
	err := errors.New("尚未确认登录")
	r.finish(&err)
	require.EqualError(t, err, "尚未确认登录")
}
