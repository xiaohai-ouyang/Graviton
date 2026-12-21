package cred

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestClientReadbackFailureKeepsUndo(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	require.NoError(t, os.Mkdir(filepath.Join(home, ".gemini"), 0700))
	original := systemEntries
	defer func() { systemEntries = original }()
	value := "before"
	reads := 0
	systemEntries = entryStore{
		read: func(string) ([]byte, string, error) {
			reads++
			if reads == 2 {
				return nil, "", errors.New("read failed")
			}
			return []byte(value), "user", nil
		},
		write: func(_ string, _ string, data []byte) error { value = string(data); return nil },
	}
	u := ClientUpdate{target: TargetGeminiAntigravity, user: "user", data: []byte("after")}
	require.Error(t, u.Apply())
	require.NoError(t, u.Rollback())
	require.Equal(t, "before", value)
}

func TestAccountCommitFailure(t *testing.T) {
	original := systemEntries
	defer func() { systemEntries = original }()
	for _, existing := range []string{"", "previous"} {
		value, user := existing, "original"
		systemEntries = entryStore{
			read: func(target string) ([]byte, string, error) {
				require.Equal(t, BuildAccountTarget("unit"), target)
				if value == "" {
					return nil, "", ErrNotFound
				}
				return []byte(value), user, nil
			},
			write: func(_ string, u string, data []byte) error { value, user = string(data), u; return nil },
			remove: func(target string) error {
				require.Equal(t, BuildAccountTarget("unit"), target)
				value = ""
				return nil
			},
		}
		failure := errors.New("list save failed")
		err := SaveAccountWithCredential("unit", &CredentialPayload{IDTokenEmail: "new@example.org"}, func() error {
			require.NotEqual(t, existing, value)
			return failure
		})
		require.ErrorIs(t, err, failure)
		require.Equal(t, existing, value)
		if existing != "" {
			require.Equal(t, "original", user)
		}
		undo, err := systemEntries.replace(BuildAccountTarget("unit"), "unit", []byte("new"))
		require.NoError(t, err)
		value = "third-party"
		require.Error(t, undo())
		require.Equal(t, "third-party", value)
	}
}
