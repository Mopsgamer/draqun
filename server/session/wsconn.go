package session

import (
	"bufio"
	"bytes"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/gofiber/fiber/v3"
)

// WebSocket message types, matching RFC 6455 and the previous library API.
const (
	WSMessageText   = 1
	WSMessageBinary = 2
)

const (
	wsOpContinuation = 0x0
	wsOpText         = 0x1
	wsOpBinary       = 0x2
	wsOpClose        = 0x8
	wsOpPing         = 0x9
	wsOpPong         = 0xA

	wsAcceptGUID      = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
	wsMaxMessageBytes = 4 << 20
)

var (
	errWSHandoff  = errors.New("websocket handoff in progress")
	errWSClosed   = errors.New("websocket connection is closed")
	errWSProtocol = errors.New("websocket protocol error")
)

// WSConn is a minimal RFC 6455 server connection that can be parked and
// transferred to another process during a binary upgrade.
type WSConn struct {
	conn net.Conn
	br   *bufio.Reader

	closeOnce sync.Once

	writeMu sync.Mutex
	retired bool
	parked  bool

	readMu        sync.Mutex
	inRead        bool
	consumed      int64
	partial       bool
	stopRequested bool
}

// NewWSConn wraps a network connection (optionally with bytes already read
// from it by a previous process).
func NewWSConn(netConn net.Conn, prefix []byte) *WSConn {
	var r io.Reader = netConn
	if len(prefix) > 0 {
		r = io.MultiReader(bytes.NewReader(prefix), netConn)
	}
	return &WSConn{
		conn: netConn,
		br:   bufio.NewReaderSize(r, 4096),
	}
}

// UpgradeWS performs the WebSocket handshake and runs handler on the upgraded
// connection in a separate goroutine (owned by fasthttp's hijack callback).
func UpgradeWS(ctx fiber.Ctx, handler func(*WSConn)) error {
	fctx := ctx.RequestCtx()
	upgrade := strings.ToLower(string(fctx.Request.Header.Peek("Upgrade")))
	connection := strings.ToLower(string(fctx.Request.Header.Peek("Connection")))
	if len(fctx.Request.Header.Peek("Upgrade")) == 0 && !strings.Contains(connection, "upgrade") {
		return fiber.ErrUpgradeRequired
	}
	key := string(fctx.Request.Header.Peek("Sec-WebSocket-Key"))
	version := string(fctx.Request.Header.Peek("Sec-WebSocket-Version"))
	if key == "" || !strings.Contains(upgrade, "websocket") || !strings.Contains(connection, "upgrade") {
		fctx.Response.Header.Set("Sec-WebSocket-Version", "13")
		return fiber.NewError(fiber.StatusBadRequest, "invalid websocket handshake")
	}
	if version != "13" {
		fctx.Response.Header.Set("Sec-WebSocket-Version", "13")
		return fiber.ErrUpgradeRequired
	}

	fctx.SetStatusCode(fiber.StatusSwitchingProtocols)
	fctx.Response.Header.Set("Upgrade", "websocket")
	fctx.Response.Header.Set("Connection", "Upgrade")
	fctx.Response.Header.Set("Sec-WebSocket-Accept", computeWSAccept(key))
	fctx.Hijack(func(netConn net.Conn) {
		conn := NewWSConn(netConn, nil)
		handler(conn)
		_ = conn.Close()
	})
	return nil
}

func computeWSAccept(key string) string {
	sum := sha1.Sum([]byte(key + wsAcceptGUID))
	return base64.StdEncoding.EncodeToString(sum[:])
}

// Close closes the underlying socket unless the connection is parked for
// handoff (in that case the handoff coordinator calls Release after sending
// the socket to the new process).
func (c *WSConn) Close() error {
	c.writeMu.Lock()
	parked := c.parked
	c.retired = true
	c.writeMu.Unlock()
	if parked {
		return nil
	}
	var err error
	c.closeOnce.Do(func() {
		err = c.conn.Close()
	})
	return err
}

// Release closes the original process's socket after a parked connection has
// been duplicated into the new process. It is also used to discard a
// connection that could not be handed off.
func (c *WSConn) Release() {
	c.writeMu.Lock()
	c.retired = true
	c.writeMu.Unlock()
	c.closeOnce.Do(func() {
		_ = c.conn.Close()
	})
}

// ForceClose discards a connection during or after a failed handoff.
func (c *WSConn) ForceClose() {
	c.Release()
}

// Park stops the read loop and returns any buffered unread bytes together
// with the raw connection so it can be handed to another process.
func (c *WSConn) Park(timeout time.Duration) (prefix []byte, raw net.Conn, err error) {
	c.writeMu.Lock()
	c.parked = true
	c.writeMu.Unlock()

	c.readMu.Lock()
	c.stopRequested = true
	if c.inRead {
		_ = c.conn.SetReadDeadline(time.Now())
	}
	c.readMu.Unlock()

	deadline := time.Now().Add(timeout)
	for {
		c.readMu.Lock()
		reading := c.inRead
		c.readMu.Unlock()
		if !reading {
			break
		}
		if time.Now().After(deadline) {
			return nil, nil, errors.New("timed out waiting for websocket read to pause")
		}
		time.Sleep(2 * time.Millisecond)
	}

	c.readMu.Lock()
	partial := c.partial
	c.readMu.Unlock()
	if partial {
		return nil, nil, errors.New("websocket connection was in the middle of a frame")
	}

	c.writeMu.Lock()
	c.retired = true
	c.writeMu.Unlock()

	_ = c.conn.SetReadDeadline(time.Time{})

	n := c.br.Buffered()
	if n > 0 {
		prefix = make([]byte, n)
		_, _ = io.ReadFull(c.br, prefix)
	}
	return prefix, c.conn, nil
}

// ReadMessage reads the next complete text or binary message from the client.
func (c *WSConn) ReadMessage() (int, []byte, error) {
	c.readMu.Lock()
	c.consumed = 0
	c.partial = false
	if c.stopRequested {
		c.readMu.Unlock()
		return 0, nil, errWSHandoff
	}
	c.inRead = true
	c.readMu.Unlock()

	messageType, message, err := c.readMessage()

	c.readMu.Lock()
	c.inRead = false
	if err != nil && c.consumed > 0 {
		c.partial = true
	}
	c.readMu.Unlock()
	return messageType, message, err
}

func (c *WSConn) readMessage() (int, []byte, error) {
	var message []byte
	messageType := 0
	for {
		fin, opcode, payload, err := c.readFrame()
		if err != nil {
			return 0, nil, err
		}
		switch opcode {
		case wsOpPing:
			_ = c.writeControl(wsOpPong, payload)
			continue
		case wsOpPong:
			continue
		case wsOpClose:
			_ = c.writeControl(wsOpClose, wsCloseEcho(payload))
			return 0, nil, errWSClosed
		case wsOpContinuation:
			if messageType == 0 {
				_ = c.writeControl(wsOpClose, wsClosePayload(1002))
				return 0, nil, errWSProtocol
			}
			if len(message)+len(payload) > wsMaxMessageBytes {
				_ = c.writeControl(wsOpClose, wsClosePayload(1009))
				return 0, nil, errWSProtocol
			}
			message = append(message, payload...)
		case wsOpText, wsOpBinary:
			if messageType != 0 {
				_ = c.writeControl(wsOpClose, wsClosePayload(1002))
				return 0, nil, errWSProtocol
			}
			if opcode == wsOpText {
				messageType = WSMessageText
			} else {
				messageType = WSMessageBinary
			}
			if len(payload) > wsMaxMessageBytes {
				_ = c.writeControl(wsOpClose, wsClosePayload(1009))
				return 0, nil, errWSProtocol
			}
			message = append(message, payload...)
		default:
			_ = c.writeControl(wsOpClose, wsClosePayload(1002))
			return 0, nil, errWSProtocol
		}
		if fin {
			return messageType, message, nil
		}
	}
}

func (c *WSConn) readFrame() (fin bool, opcode byte, payload []byte, err error) {
	var hdr [2]byte
	if err = c.readFull(hdr[:]); err != nil {
		return
	}
	fin = hdr[0]&0x80 != 0
	if hdr[0]&0x70 != 0 {
		err = errWSProtocol
		return
	}
	opcode = hdr[0] & 0x0f
	isControl := opcode >= 0x8
	if hdr[1]&0x80 == 0 {
		err = errWSProtocol
		return
	}
	length := uint64(hdr[1] & 0x7f)
	if isControl && (!fin || length > 125) {
		err = errWSProtocol
		return
	}
	switch length {
	case 126:
		var b [2]byte
		if err = c.readFull(b[:]); err != nil {
			return
		}
		length = uint64(binary.BigEndian.Uint16(b[:]))
	case 127:
		var b [8]byte
		if err = c.readFull(b[:]); err != nil {
			return
		}
		if b[0]&0x80 != 0 {
			err = errWSProtocol
			return
		}
		length = binary.BigEndian.Uint64(b[:])
	}
	if isControl && length > 125 {
		err = errWSProtocol
		return
	}
	if length > wsMaxMessageBytes {
		err = errWSProtocol
		return
	}
	var mask [4]byte
	if err = c.readFull(mask[:]); err != nil {
		return
	}
	payload = make([]byte, length)
	if length > 0 {
		if err = c.readFull(payload); err != nil {
			return
		}
		for i := range payload {
			payload[i] ^= mask[i%4]
		}
	}
	return
}

func (c *WSConn) readFull(buf []byte) error {
	for len(buf) > 0 {
		n, err := c.br.Read(buf)
		if n > 0 {
			c.readMu.Lock()
			c.consumed += int64(n)
			c.readMu.Unlock()
			buf = buf[n:]
			if len(buf) == 0 {
				return nil
			}
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// WriteMessage writes a complete text or binary message to the client.
func (c *WSConn) WriteMessage(messageType int, data []byte) error {
	var opcode byte
	switch messageType {
	case WSMessageText:
		opcode = wsOpText
	case WSMessageBinary:
		opcode = wsOpBinary
	default:
		return errWSProtocol
	}
	return c.writeFrame(opcode, data)
}

func (c *WSConn) writeControl(opcode byte, payload []byte) error {
	if len(payload) > 125 {
		payload = payload[:125]
	}
	return c.writeFrame(opcode, payload)
}

func (c *WSConn) writeFrame(opcode byte, payload []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if c.retired {
		return errWSClosed
	}

	header := make([]byte, 0, 10)
	header = append(header, 0x80|opcode)
	n := len(payload)
	switch {
	case n <= 125:
		header = append(header, byte(n))
	case n <= 65535:
		header = append(header, 126, 0, 0)
		binary.BigEndian.PutUint16(header[len(header)-2:], uint16(n))
	default:
		header = append(header, 127, 0, 0, 0, 0, 0, 0, 0, 0)
		binary.BigEndian.PutUint64(header[len(header)-8:], uint64(n))
	}
	if err := writeAll(c.conn, header); err != nil {
		return err
	}
	if n > 0 {
		if err := writeAll(c.conn, payload); err != nil {
			return err
		}
	}
	return nil
}

func writeAll(w io.Writer, data []byte) error {
	for len(data) > 0 {
		n, err := w.Write(data)
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		data = data[n:]
	}
	return nil
}

func wsClosePayload(code uint16) []byte {
	b := make([]byte, 2)
	binary.BigEndian.PutUint16(b, code)
	return b
}

func wsCloseEcho(payload []byte) []byte {
	if len(payload) >= 2 {
		return payload[:2]
	}
	return wsClosePayload(1000)
}
