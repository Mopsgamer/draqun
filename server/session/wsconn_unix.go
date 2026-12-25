//go:build unix

package session

import (
	"errors"
	"net"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

type unsafeConnProvider interface {
	UnsafeConn() net.Conn
}

// WSDupFD duplicates the underlying socket descriptor of a raw WebSocket
// connection (fasthttp hijack connections are unwrapped through UnsafeConn).
func WSDupFD(conn net.Conn) (int, error) {
	if u, ok := conn.(unsafeConnProvider); ok {
		conn = u.UnsafeConn()
	}
	sc, ok := conn.(syscall.Conn)
	if !ok {
		return -1, errors.New("websocket connection does not expose syscall.Conn")
	}
	raw, err := sc.SyscallConn()
	if err != nil {
		return -1, err
	}
	var dupFD int
	var dupErr error
	if err := raw.Control(func(fd uintptr) {
		dupFD, dupErr = unix.Dup(int(fd))
	}); err != nil {
		return -1, err
	}
	if dupErr != nil {
		return -1, dupErr
	}
	unix.CloseOnExec(dupFD)
	return dupFD, nil
}

// WSConnFromFD adopts a received socket descriptor into a Go network
// connection. The descriptor is always closed; the returned connection owns a
// duplicate.
func WSConnFromFD(fd int) (net.Conn, error) {
	f := os.NewFile(uintptr(fd), "draqun-ws-handoff")
	if f == nil {
		_ = unix.Close(fd)
		return nil, errors.New("invalid websocket handoff descriptor")
	}
	conn, err := net.FileConn(f)
	_ = f.Close()
	if err != nil {
		return nil, err
	}
	return conn, nil
}
