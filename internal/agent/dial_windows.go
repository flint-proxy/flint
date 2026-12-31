package agent

import (
	"net"
	"time"
	"unsafe"

	"github.com/tailscale/go-winio"
	"golang.org/x/sys/windows"

	"github.com/flint-proxy/flint/internal/build"
	"github.com/flint-proxy/flint/internal/say"
)

var procGetNamedPipeServerProcessId = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetNamedPipeServerProcessId")

// PipeName is the pipe of the app of the person with this SID.
func PipeName(sid string) string { return `\\.\pipe\` + build.Slug() + `-app-` + sid }

// Ours says whether the other end of a pipe is a process of this user: the
// name of the pipe is known, and anyone could have taken it first.
func Ours(conn net.Conn, sid string) (uint32, bool) {
	f, ok := conn.(interface{ Fd() uintptr })
	if !ok {
		return 0, false
	}
	var pid uint32
	if r, _, _ := procGetNamedPipeServerProcessId.Call(f.Fd(), uintptr(unsafe.Pointer(&pid))); r == 0 {
		return 0, false
	}
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return 0, false
	}
	defer windows.CloseHandle(process)
	var token windows.Token
	if windows.OpenProcessToken(process, windows.TOKEN_QUERY, &token) != nil {
		return 0, false
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	return pid, err == nil && user.User.Sid.String() == sid
}

// dial reaches the app of this person that runs.
func dial(wait time.Duration) (net.Conn, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	sid := user.User.Sid.String()
	conn, err := winio.DialPipe(PipeName(sid), &wait)
	if err != nil {
		return nil, err
	}
	if _, ok := Ours(conn, sid); !ok {
		conn.Close()
		return nil, say.New("another program holds the address Flint listens on")
	}
	return conn, nil
}
