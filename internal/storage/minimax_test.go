package storage

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMiniMaxAccounts_SaveAndLoad(t *testing.T) {
	sm, err := NewStorageManager(t.TempDir())
	require.NoError(t, err)

	// Missing file returns empty slice without error
	records, report, err := sm.LoadMiniMaxAccounts()
	require.NoError(t, err)
	assert.Empty(t, report)
	assert.Empty(t, records)

	input := []MiniMaxAccountRecord{
		{
			ID:             "mm-1",
			Name:           "主力订阅",
			KeyPreview:     "sk-cp-1...abcd",
			KeyFingerprint: "deadbeef",
			Region:         "china",
			CreatedAt:      "2026-11-28T08:00:00Z",
			Quota: MiniMaxQuotaSnapshot{
				ModelName: "MiniMax-M*",
				Interval: MiniMaxQuotaWindow{
					TotalCount:       1500,
					UsedCount:        228,
					RemainingCount:   1272,
					RemainingPercent: 84.8,
					HasCounts:        true,
					Status:           1,
					ResetAt:          "2026-11-28T13:00:00Z",
				},
				Weekly: MiniMaxQuotaWindow{
					TotalCount:       700,
					RemainingCount:   500,
					RemainingPercent: 71.4,
					HasCounts:        true,
					Status:           1,
					ResetAt:          "2026-12-05T00:00:00Z",
				},
				WeeklyBoostPermille: 1500,
				LastRefreshedAt:     "2026-11-28T08:05:00Z",
			},
		},
	}

	require.NoError(t, sm.SaveMiniMaxAccounts(input))

	loaded, report, err := sm.LoadMiniMaxAccounts()
	require.NoError(t, err)
	assert.Empty(t, report)
	require.Len(t, loaded, 1)
	assert.Equal(t, input[0], loaded[0])
}

func TestMiniMaxAccounts_CorruptFileBackedUp(t *testing.T) {
	dir := t.TempDir()
	sm, err := NewStorageManager(dir)
	require.NoError(t, err)

	p := filepath.Join(dir, MiniMaxAccountsFileName)
	require.NoError(t, os.WriteFile(p, []byte("not valid toml === [[["), 0600))

	records, report, err := sm.LoadMiniMaxAccounts()
	require.NoError(t, err)
	assert.Empty(t, records)
	assert.Contains(t, report, "corrupted")
}

func TestMiniMaxAccounts_FutureVersionBackedUp(t *testing.T) {
	dir := t.TempDir()
	sm, err := NewStorageManager(dir)
	require.NoError(t, err)

	p := filepath.Join(dir, MiniMaxAccountsFileName)
	require.NoError(t, os.WriteFile(p, []byte("format_version = 999\naccounts = []\n"), 0600))

	records, report, err := sm.LoadMiniMaxAccounts()
	require.NoError(t, err)
	assert.Empty(t, records)
	assert.Contains(t, report, "format version 999")
}
