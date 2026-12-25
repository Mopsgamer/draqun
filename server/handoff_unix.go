//go:build unix

package internal

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"time"

	"github.com/Mopsgamer/draqun/server/routes"
	"github.com/Mopsgamer/draqun/server/session"
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/log"
	"golang.org/x/sys/unix"
)

// performUpgradeHandoff freezes the old process's WebSocket and collaboration
// state and sends it, together with the parked WebSocket descriptors, to the
// new process over a Unix domain socket.
func performUpgradeHandoff(path string) error {
	if path == "" {
		return errors.New("missing upgrade handoff socket path")
	}

	rawConn, err := net.DialTimeout("unix", path, handoffDialTimeout)
	if err != nil {
		return fmt.Errorf("dial upgrade handoff socket: %w", err)
	}
	unixConn, ok := rawConn.(*net.UnixConn)
	if !ok {
		_ = rawConn.Close()
		return errors.New("upgrade handoff connection is not a Unix socket")
	}
	defer unixConn.Close()
	_ = unixConn.SetDeadline(time.Now().Add(handoffIODeadline))

	conns, pending := session.TakeConnectionsForHandoff(handoffParkTimeout)
	defer func() {
		for _, hc := range conns {
			hc.Release()
		}
	}()

	collabState, err := session.CollabHub.MarshalState()
	if err != nil {
		return fmt.Errorf("marshal collaboration state: %w", err)
	}

	snapshot := &handoffEnvelope{
		Kind: "snapshot",
		Snapshot: &handoffSnapshot{
			Collab:             collabState,
			PendingDisconnects: pending,
		},
	}
	if err := sendHandoffEnvelope(unixConn, snapshot, -1); err != nil {
		return fmt.Errorf("send handoff snapshot: %w", err)
	}

	handedOff := 0
	for _, hc := range conns {
		fd, dupErr := session.WSDupFD(hc.Raw)
		if dupErr != nil {
			log.Warnf("Failed to duplicate WebSocket descriptor for user %d: %v", hc.UserId, dupErr)
			continue
		}
		env := &handoffEnvelope{
			Kind: "ws",
			WS: &handoffWS{
				UserId:  hc.UserId,
				GroupId: hc.GroupId,
				Kind:    hc.Kind,
				IP:      hc.IP,
				Subs:    hc.Subs,
				Prefix:  hc.Prefix,
			},
		}
		sendErr := sendHandoffEnvelope(unixConn, env, fd)
		_ = unix.Close(fd)
		if sendErr != nil {
			return fmt.Errorf("hand off WebSocket for user %d: %w", hc.UserId, sendErr)
		}
		handedOff++
	}

	if err := sendHandoffEnvelope(unixConn, &handoffEnvelope{Kind: "done"}, -1); err != nil {
		return fmt.Errorf("finish handoff: %w", err)
	}
	log.Infof("Handed off %d WebSocket connection(s) to the new process.", handedOff)
	return nil
}

func sendHandoffEnvelope(conn *net.UnixConn, env *handoffEnvelope, fd int) error {
	payload, err := json.Marshal(env)
	if err != nil {
		return err
	}
	if len(payload) == 0 || len(payload) > handoffMaxMessageSize {
		return fmt.Errorf("invalid handoff message size %d", len(payload))
	}
	frame := make([]byte, 4+len(payload))
	binary.BigEndian.PutUint32(frame[:4], uint32(len(payload)))
	copy(frame[4:], payload)

	sent := 0
	fdSent := fd < 0
	for sent < len(frame) {
		var oob []byte
		if !fdSent {
			oob = unix.UnixRights(fd)
		}
		n, oobn, writeErr := conn.WriteMsgUnix(frame[sent:], oob, nil)
		if writeErr != nil {
			return writeErr
		}
		if n == 0 && oobn == 0 {
			return io.ErrShortWrite
		}
		if len(oob) == 0 || oobn > 0 {
			fdSent = true
		}
		sent += n
	}
	if !fdSent {
		return errors.New("failed to attach WebSocket descriptor to handoff message")
	}

	var ack [1]byte
	if _, err := io.ReadFull(conn, ack[:]); err != nil {
		return err
	}
	return nil
}

func writeHandoffAck(conn *net.UnixConn) error {
	_, err := conn.Write([]byte{1})
	return err
}

func readHandoffEnvelope(conn *net.UnixConn) (*handoffEnvelope, int, error) {
	var lenBuf [4]byte
	oobBuf := make([]byte, 128)
	fd := -1
	offset := 0
	for offset < len(lenBuf) {
		n, oobn, _, _, err := conn.ReadMsgUnix(lenBuf[offset:], oobBuf)
		if n > 0 {
			offset += n
		}
		if oobn > 0 {
			msgs, parseErr := unix.ParseSocketControlMessage(oobBuf[:oobn])
			if parseErr != nil {
				if fd >= 0 {
					_ = unix.Close(fd)
				}
				return nil, -1, parseErr
			}
			for i := range msgs {
				fds, rightsErr := unix.ParseUnixRights(&msgs[i])
				if rightsErr != nil {
					if fd >= 0 {
						_ = unix.Close(fd)
					}
					return nil, -1, rightsErr
				}
				for _, got := range fds {
					if fd >= 0 {
						_ = unix.Close(got)
					} else {
						fd = got
					}
				}
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) && offset == len(lenBuf) {
				break
			}
			if fd >= 0 {
				_ = unix.Close(fd)
			}
			if errors.Is(err, io.EOF) {
				return nil, -1, io.ErrUnexpectedEOF
			}
			return nil, -1, err
		}
	}

	length := binary.BigEndian.Uint32(lenBuf[:])
	if length == 0 || length > handoffMaxMessageSize {
		if fd >= 0 {
			_ = unix.Close(fd)
		}
		return nil, -1, fmt.Errorf("invalid handoff message length %d", length)
	}
	payload := make([]byte, length)
	if _, err := io.ReadFull(conn, payload); err != nil {
		if fd >= 0 {
			_ = unix.Close(fd)
		}
		return nil, -1, err
	}
	var env handoffEnvelope
	if err := json.Unmarshal(payload, &env); err != nil {
		if fd >= 0 {
			_ = unix.Close(fd)
		}
		return nil, -1, err
	}
	return &env, fd, nil
}

// startUpgradeHandoffReceiver opens the handoff socket in a fresh upgrade child
// process and adopts incoming connections until the old process sends "done".
// The global UpgradeGate is opened once the handoff completes or fails.
func startUpgradeHandoffReceiver(app *fiber.App, path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove stale handoff socket: %w", err)
	}
	addr := &net.UnixAddr{Name: path, Net: "unix"}
	ln, err := net.ListenUnix("unix", addr)
	if err != nil {
		return err
	}
	_ = os.Chmod(path, 0o600)

	go func() {
		defer os.Remove(path)
		defer ln.Close()
		_ = ln.SetDeadline(time.Now().Add(handoffWaitTimeout))
		for {
			conn, acceptErr := ln.AcceptUnix()
			if acceptErr != nil {
				if netErr, ok := acceptErr.(net.Error); ok && netErr.Timeout() {
					log.Errorf("Timed out waiting for the old process to hand off WebSocket connections.")
					session.UpgradeGate.Open()
					return
				}
				if errors.Is(acceptErr, net.ErrClosed) {
					return
				}
				log.Warnf("Upgrade handoff accept failed: %v", acceptErr)
				continue
			}
			_ = conn.SetDeadline(time.Now().Add(handoffIODeadline))
			complete, handoffErr := handleHandoffConn(app, conn)
			_ = conn.Close()
			if handoffErr != nil {
				log.Errorf("Upgrade handoff failed: %v", handoffErr)
				session.UpgradeGate.Open()
				return
			}
			if complete {
				return
			}
		}
	}()
	return nil
}

func handleHandoffConn(app *fiber.App, conn *net.UnixConn) (bool, error) {
	var pending []session.PendingDisconnectInfo
	for {
		env, fd, err := readHandoffEnvelope(conn)
		if err != nil {
			return false, err
		}
		consumedFD := false
		switch env.Kind {
		case "snapshot":
			if fd >= 0 {
				_ = unix.Close(fd)
				fd = -1
			}
			if env.Snapshot == nil {
				return false, errors.New("handoff snapshot is missing")
			}
			if err := session.CollabHub.RestoreState(env.Snapshot.Collab); err != nil {
				return false, fmt.Errorf("restore collaboration state: %w", err)
			}
			pending = env.Snapshot.PendingDisconnects
		case "ws":
			if fd < 0 {
				return false, errors.New("handoff websocket message has no descriptor")
			}
			if env.WS == nil {
				_ = unix.Close(fd)
				return false, errors.New("handoff websocket message is missing metadata")
			}
			netConn, connErr := session.WSConnFromFD(fd)
			consumedFD = true
			fd = -1
			if connErr != nil {
				return false, fmt.Errorf("adopt websocket descriptor: %w", connErr)
			}
			wsConn := session.NewWSConn(netConn, env.WS.Prefix)
			if adoptErr := adoptHandoffWS(app, env.WS, wsConn); adoptErr != nil {
				log.Warnf("Dropping handed-off websocket for user %d: %v", env.WS.UserId, adoptErr)
				wsConn.Release()
			}
		case "done":
			if fd >= 0 {
				_ = unix.Close(fd)
				fd = -1
			}
			for _, p := range pending {
				routes.RestorePendingDisconnect(app, p.UserId, p.GroupId, time.Duration(p.DelayMs)*time.Millisecond)
			}
			session.UpgradeGate.Open()
			log.Infof("Upgrade handoff complete; the new process is now serving all connections.")
			if err := writeHandoffAck(conn); err != nil {
				return true, err
			}
			return true, nil
		default:
			if fd >= 0 {
				_ = unix.Close(fd)
			}
			return false, fmt.Errorf("unknown handoff message kind %q", env.Kind)
		}
		if fd >= 0 && !consumedFD {
			_ = unix.Close(fd)
		}
		if err := writeHandoffAck(conn); err != nil {
			return false, err
		}
	}
}

func adoptHandoffWS(app *fiber.App, ws *handoffWS, conn *session.WSConn) error {
	switch ws.Kind {
	case session.WSKindGroup:
		return routes.AdoptGroupWebSocket(app, ws.UserId, ws.GroupId, ws.IP, ws.Subs, conn)
	case session.WSKindNotifications:
		return routes.AdoptNotificationsWebSocket(app, ws.UserId, ws.IP, ws.Subs, conn)
	default:
		return fmt.Errorf("unknown websocket kind %q", ws.Kind)
	}
}
