package client

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHubChangelistBoundary(t *testing.T) {
	// The first read ends after eight digits, which alone would also look valid.
	data := strings.Repeat("x", hubChunkSize-len("changelist 12345678")) + "changelist 1234567890 with baseline "
	cl, err := readHubChangelist(strings.NewReader(data))
	require.NoError(t, err)
	require.Equal(t, "1234567890", cl)
}

func TestHubDetectorFollowsClientUpdate(t *testing.T) {
	root := t.TempDir()
	t.Setenv("LOCALAPPDATA", root)
	dir := filepath.Join(root, "Programs", "Antigravity")
	exe := filepath.Join(dir, "Antigravity.exe")
	version := filepath.Join(dir, "version")
	server := filepath.Join(dir, "resources", "bin", "language_server.exe")
	require.NoError(t, os.MkdirAll(filepath.Dir(server), 0700))
	write := func(path, data string) { require.NoError(t, os.WriteFile(path, []byte(data), 0600)) }
	write(exe, "") // With no Windows version resource, use the adjacent version file.
	var detector HubDetector
	check := func(wantVersion, wantCL string) {
		t.Helper()
		v, cl := detector.Detect(exe)
		require.Equal(t, wantVersion, v)
		require.Equal(t, wantCL, cl)
	}
	write(version, "2.43.1")
	check("", "")
	write(server, "changelist 1234567890123")
	check("", "")
	write(server, "changelist 1051944599 with baseline ")
	check("2.43.1", "1051944599")
	v, cl := detector.Detect("")
	require.Equal(t, "2.43.1", v)
	require.Equal(t, "1051944599", cl)
	write(server, "update changelist 1051944600 with baseline ")
	check("2.43.1", "1051944600")
	write(version, "2.44.0")
	write(server, "changelist 1051944601")
	check("2.44.0", "1051944601")
	write(version, "44.5.1")
	check("", "")
}
