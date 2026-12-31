package agent

import (
	"crypto/sha256"
	"encoding/hex"
	"net"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"

	"github.com/flint-proxy/flint/internal/build"
	"github.com/flint-proxy/flint/internal/say"
	"github.com/flint-proxy/flint/internal/store"
)

// socketPath is the socket of the running app: in the folder of its data,
// which only this person can enter.
func socketPath() (string, error) {
	dir, err := store.Dir()
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "app.sock")
	if len(path) < maxSocketPath {
		return path, nil
	}
	// A folder too deep for the address of a socket, as a portable copy's may
	// be: another of this person's alone.
	caches, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	name := sha256.Sum256([]byte(dir))
	return filepath.Join(caches, build.Slug()+"-"+hex.EncodeToString(name[:6])+".sock"), nil
}

// maxSocketPath is what the system has room for, its ending zero included.
const maxSocketPath = len(unix.RawSockaddrUnix{}.Path)

// Listen takes the socket of the app, for the command line: the window needs
// none, being in the same process.
func Listen() (net.Listener, error) {
	path, err := socketPath()
	if err != nil {
		return nil, err
	}
	if conn, err := net.DialTimeout("unix", path, time.Second); err == nil {
		conn.Close()
		return nil, say.New("another program holds the address Flint listens on")
	}
	// One left by an app that was killed.
	_ = os.Remove(path)
	old := unix.Umask(0o177)
	defer unix.Umask(old)
	return net.Listen("unix", path)
}

func dial(wait time.Duration) (net.Conn, error) {
	path, err := socketPath()
	if err != nil {
		return nil, err
	}
	return net.DialTimeout("unix", path, wait)
}
