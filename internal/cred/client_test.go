package cred

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestActiveClientTarget(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	dir := filepath.Join(home, ".gemini")
	require.NoError(t, os.Mkdir(dir, 0700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "credential-user-scope"), nil, 0600))
	target, err := activeClientTarget()
	require.NoError(t, err)
	require.Equal(t, "gemini:antigravity", target)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "antigravity-unified-session"), nil, 0600))
	target, err = activeClientTarget()
	require.NoError(t, err)
	require.Equal(t, "gemini:antigravity-unified", target)
}

func TestMergeUnified(t *testing.T) {
	raw := []byte(`{"token":{"refresh_token":"old","extension":42},"id_token":"stale","id_token_email":"old@example.org","auth_method":"consumer","unified":true,"writer_id":"client"}`)
	p := &CredentialPayload{Token: TokenInfo{AccessToken: "new", RefreshToken: "refresh", TokenType: "Bearer", Expiry: "2026-12-18T12:00:00Z", ExpiresIn: 3599}, IDTokenEmail: "new@example.org", ProjectID: "private"}
	for _, encoded := range []bool{false, true} {
		input := raw
		if encoded {
			input = []byte(keyringPrefix + base64.StdEncoding.EncodeToString(raw))
		}
		got, err := mergeUnified(input, p)
		require.NoError(t, err)
		data, wrapped, err := decodeUnified(got)
		require.NoError(t, err)
		require.False(t, wrapped, "Windows 凭据应直接保存 JSON")
		require.JSONEq(t, `{"token":{"access_token":"new","refresh_token":"refresh","token_type":"Bearer","expiry":"2026-12-18T12:00:00Z","expires_in":3599,"extension":42},"id_token_email":"new@example.org","auth_method":"consumer","unified":true,"writer_id":"client"}`, string(data))
	}
	p.IDToken = "new-id"
	data, err := mergeUnified(raw, p)
	require.NoError(t, err)
	var readback CredentialPayload
	require.NoError(t, json.Unmarshal(data, &readback))
	require.Equal(t, p.IDToken, readback.IDToken)
	for _, bad := range []string{"", "{}", `{"token":null}`, `{"token":"bad"}`, keyringPrefix + "!"} {
		_, err := mergeUnified([]byte(bad), p)
		require.Error(t, err)
	}
}

func TestDesktopSessionMigration(t *testing.T) {
	for _, scenario := range []string{"first", "shutdown writeback", "second write failed", "access denied"} {
		t.Run(scenario, func(t *testing.T) {
			t.Setenv("USERPROFILE", t.TempDir())
			marker, err := sessionMarker()
			require.NoError(t, err)
			original := systemEntries
			t.Cleanup(func() { systemEntries = original })
			store := map[string]string{TargetGeminiAntigravity: "previous"}
			if scenario == "shutdown writeback" {
				store[unifiedTarget] = `{"token":{},"writer":"before"}`
				require.NoError(t, os.MkdirAll(filepath.Dir(marker), 0700))
				require.NoError(t, os.WriteFile(marker, []byte("preserve"), 0600))
			}
			systemEntries = entryStore{
				read: func(key string) ([]byte, string, error) {
					if scenario == "access denied" {
						return nil, "", os.ErrPermission
					}
					v, ok := store[key]
					if !ok {
						return nil, "", ErrNotFound
					}
					return []byte(v), "user", nil
				},
				write: func(key, user string, data []byte) error {
					if scenario != "shutdown writeback" {
						require.NoFileExists(t, marker)
					}
					if scenario == "second write failed" && key == TargetGeminiAntigravity {
						return errors.New("locked")
					}
					store[key] = string(data)
					return nil
				},
				remove: func(key string) error { delete(store, key); return nil },
			}
			p := &CredentialPayload{Token: TokenInfo{AccessToken: "access", RefreshToken: "refresh"}, IDTokenEmail: "account@example.org"}
			update, err := PrepareClientUpdate(p, true)
			if scenario == "access denied" {
				require.ErrorIs(t, err, os.ErrPermission)
				require.NoFileExists(t, marker)
				require.Len(t, store, 1)
				return
			}
			require.NoError(t, err)
			const final = `{"token":{},"writer":"after"}`
			if scenario == "shutdown writeback" {
				store[unifiedTarget] = final
			}
			err = update.Apply()
			if scenario == "second write failed" {
				require.ErrorContains(t, err, "locked")
				require.NoFileExists(t, marker)
			} else {
				require.NoError(t, err)
				require.FileExists(t, marker)
				for _, key := range []string{unifiedTarget, TargetGeminiAntigravity} {
					var got CredentialPayload
					require.NoError(t, json.Unmarshal([]byte(store[key]), &got))
					require.Equal(t, p.IDTokenEmail, got.IDTokenEmail)
					require.Equal(t, p.Token.RefreshToken, got.Token.RefreshToken)
				}
				if scenario == "shutdown writeback" {
					require.Contains(t, store[unifiedTarget], `"writer":"after"`)
				}
			}
			require.NoError(t, update.Rollback())
			require.Equal(t, "previous", store[TargetGeminiAntigravity])
			if scenario == "shutdown writeback" {
				require.Equal(t, final, store[unifiedTarget])
				data, err := os.ReadFile(marker)
				require.NoError(t, err)
				require.Equal(t, "preserve", string(data))
			} else {
				require.NotContains(t, store, unifiedTarget)
				require.NoFileExists(t, marker)
			}
		})
	}
}
