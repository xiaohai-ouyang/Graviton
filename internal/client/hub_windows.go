package client

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sync"
)

var hubVersion = regexp.MustCompile(`^2\.[0-9]+\.[0-9]+$`)

// HubDetector shares one scan of the bundled language server across account refreshes.
type HubDetector struct {
	mu                sync.Mutex
	path, version, cl string
	server            os.FileInfo
}

// Detect returns a matching version and changelist, or no pair during an incomplete update.
func (d *HubDetector) Detect(override string) (string, string) {
	d.mu.Lock()
	defer d.mu.Unlock()

	// Quota queries only need the installation, not a verified main PID.
	// Avoid invoking PowerShell per account when the client is in a standard location.
	path := override
	if path == "" {
		path, _ = installedClientPath()
		if path == "" {
			path, _ = DetectClientPath("")
		}
	}
	if _, err := os.Stat(path); err != nil {
		return "", ""
	}
	version := DetectClientVersion(path)
	if !hubVersion.MatchString(version) {
		return "", ""
	}
	server := filepath.Join(filepath.Dir(path), "resources", "bin", "language_server.exe")
	info, err := os.Stat(server)
	if os.IsNotExist(err) {
		server = filepath.Join(filepath.Dir(path), "bin", "language_server.exe")
		info, err = os.Stat(server)
	}
	if err != nil || !info.Mode().IsRegular() {
		return "", ""
	}
	if d.path != server || d.version != version || d.server.Size() != info.Size() ||
		!d.server.ModTime().Equal(info.ModTime()) || !os.SameFile(d.server, info) {
		f, err := os.Open(server)
		if err != nil {
			return "", ""
		}
		defer f.Close()
		cl, err := readHubChangelist(f)
		if err != nil || version != DetectClientVersion(path) {
			return "", ""
		}
		// Cache a missing marker too, but retry transient I/O errors next time.
		d.path, d.version, d.cl, d.server = server, version, cl, info
	}
	if d.cl == "" {
		return "", ""
	}
	return version, d.cl
}

const hubChunkSize = 1024 * 1024

// A changelist can straddle a chunk boundary. Keep the entire possible marker
// until we can distinguish a complete number from a truncated prefix.
func readHubChangelist(r io.Reader) (string, error) {
	const marker = "changelist "
	const overlap = len(marker) + 12
	buf := make([]byte, hubChunkSize+overlap)
	kept := 0
	for {
		n, err := io.ReadFull(r, buf[kept:])
		if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
			return "", err
		}
		data := buf[:kept+n]
		for rest := data; ; {
			i := bytes.Index(rest, []byte(marker))
			if i < 0 {
				break
			}
			rest = rest[i+len(marker):]
			end := 0
			for end < len(rest) && rest[end] >= '0' && rest[end] <= '9' {
				end++
			}
			if end >= 8 && end <= 12 && (end < len(rest) || err != nil) {
				return string(rest[:end]), nil
			}
		}
		if err != nil {
			return "", nil
		}
		kept = copy(buf[:overlap], data[len(data)-overlap:])
	}
}
