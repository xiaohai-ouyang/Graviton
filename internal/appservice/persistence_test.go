package appservice

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"graviton/internal/storage"
)

func TestSaveAccountsReportsFailure(t *testing.T) {
	root := t.TempDir()
	sm, err := storage.NewStorageManager(root)
	require.NoError(t, err)
	require.NoError(t, os.Mkdir(filepath.Join(root, storage.AccountsFileName), 0700))
	err = NewAppService(sm, nil).saveAccounts(nil)
	var appErr *AppError
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, "SAVE_FAILED", appErr.Code)
}
