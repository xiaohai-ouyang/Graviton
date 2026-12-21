package cred

import (
	"encoding/base64"
	"encoding/json"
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
		require.Equal(t, encoded, wrapped)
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
