package cred

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTelecomCredentialEncoding(t *testing.T) {
	for _, session := range []string{"short", strings.Repeat("long-cookie", 320)} {
		src := &TelecomCredentialPayload{Carrier: "mobile", Cookie: "session=" + session}
		blob, err := encodeTelecomCredential(src)
		require.NoError(t, err)
		require.LessOrEqual(t, len(blob), maxTelecomBlobSize)
		require.Equal(t, session == "short", json.Valid(blob))
		got, err := decodeTelecomCredential(blob)
		require.NoError(t, err)
		require.Equal(t, src, got)
	}
}
