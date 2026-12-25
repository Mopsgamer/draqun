//go:build !unix

package session

import (
	"errors"
	"net"
)

// WSDupFD is not supported on this platform.
func WSDupFD(net.Conn) (int, error) {
	return -1, errors.New("websocket handoff is only supported on Unix")
}

// WSConnFromFD is not supported on this platform.
func WSConnFromFD(int) (net.Conn, error) {
	return nil, errors.New("websocket handoff is only supported on Unix")
}
