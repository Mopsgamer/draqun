package session

import (
	"encoding/json"
	"errors"
	"sync"

	"github.com/gofiber/fiber/v3"
)

const (
	WSKindGroup         = "group"
	WSKindNotifications = "notifications"
)

type ControllerWs struct {
	Conn    *WSConn
	App     *fiber.App
	IP      string
	GroupId uint64
	UserId  uint64
	Kind    string

	MessageType int
	Message     []byte
	PrevMessage string
	dataToFlush []byte
	Closed      bool
	Subs        []EventPick
	handoff     bool
	mu          sync.Mutex
}

func New(ctx fiber.Ctx) *ControllerWs {
	ws := ControllerWs{
		App: ctx.App(),
		IP:  ctx.IP(),
	}

	return &ws
}

func NewAdopted(app *fiber.App, ip string) *ControllerWs {
	return &ControllerWs{
		App: app,
		IP:  ip,
	}
}

func (ws *ControllerWs) GetMessageJSON(out any) error {
	return json.Unmarshal(ws.Message, out)
}

// IsClosed reports whether the connection was closed.
func (ws *ControllerWs) IsClosed() bool {
	ws.mu.Lock()
	defer ws.mu.Unlock()
	return ws.Closed
}

// MarkHandoff marks the connection as being transferred to a new process.
func (ws *ControllerWs) MarkHandoff() {
	ws.mu.Lock()
	ws.handoff = true
	ws.mu.Unlock()
}

// IsHandoff reports whether the connection is being transferred.
func (ws *ControllerWs) IsHandoff() bool {
	ws.mu.Lock()
	defer ws.mu.Unlock()
	return ws.handoff
}

// Close marks the connection as closed and closes the underlying socket.
func (ws *ControllerWs) Close() {
	ws.mu.Lock()
	ws.Closed = true
	conn := ws.Conn
	ws.mu.Unlock()
	if conn != nil {
		_ = conn.Close()
	}
}

// Append new flushing data.
func (ws *ControllerWs) Push(data string) {
	ws.mu.Lock()
	defer ws.mu.Unlock()
	if ws.Closed || ws.handoff {
		return
	}
	ws.dataToFlush = append(ws.dataToFlush, []byte(data)...)
	if ws.Conn != nil {
		_ = ws.Conn.WriteMessage(WSMessageText, ws.dataToFlush)
		ws.dataToFlush = []byte("")
	}
}

// Can flush empty string for HTMX requests, it's normal.
func (ws *ControllerWs) Flush() error {
	ws.mu.Lock()
	defer ws.mu.Unlock()
	if ws.Conn == nil {
		return errors.New("websocket connection is not ready")
	}
	err := ws.Conn.WriteMessage(WSMessageText, ws.dataToFlush)
	if err != nil {
		return err
	}
	ws.dataToFlush = []byte("")
	return nil
}
