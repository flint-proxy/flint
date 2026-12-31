package agent

import (
	"errors"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"golang.org/x/sys/unix"

	"github.com/flint-proxy/flint/internal/build"
	"github.com/flint-proxy/flint/internal/say"
)

// SocketName is the socket of the running app, in SocketDir.
const SocketName = "app.sock"

// SocketDir is the folder of the socket: in the session's runtime folder,
// which only this person can enter, and closed to others itself.
func SocketDir() (string, error) {
	dir := filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), build.Slug())
	if os.Getenv("XDG_RUNTIME_DIR") == "" {
		dir = filepath.Join(os.TempDir(), build.Slug()+"-"+strconv.Itoa(os.Getuid()))
	}
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return "", err
	}
	// A folder someone else made, or a link, is not trusted with the socket.
	var st unix.Stat_t
	if err := unix.Lstat(dir, &st); err != nil {
		return "", err
	}
	if st.Mode&unix.S_IFMT != unix.S_IFDIR || int(st.Uid) != os.Getuid() {
		return "", say.New("another program holds the address Flint listens on")
	}
	if st.Mode&0o077 != 0 {
		if err := os.Chmod(dir, 0o700); err != nil {
			return "", err
		}
	}
	return dir, nil
}

// dial reaches the app of this person that runs.
func dial(wait time.Duration) (net.Conn, error) {
	dir, err := SocketDir()
	if err != nil {
		return nil, err
	}
	return net.DialTimeout("unix", filepath.Join(dir, SocketName), wait)
}
