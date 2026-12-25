package session

import (
	"encoding/json"
	"sync"

	"github.com/gofiber/contrib/v3/websocket"
	"github.com/gofiber/fiber/v3"
)

type ControllerWs struct {
	Conn    *websocket.Conn
	App     *fiber.App
	IP      string
	GroupId uint64

	MessageType int
	Message     []byte
	PrevMessage string
	dataToFlush []byte
	Closed      bool
	Subs        []EventPick
	mu          sync.Mutex
}

func New(ctx fiber.Ctx) *ControllerWs {
	ws := ControllerWs{
		App: ctx.App(),
		IP:  ctx.IP(),
	}

	return &ws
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
	ws.dataToFlush = append(ws.dataToFlush, []byte(data)...)
	if ws.Conn != nil && !ws.Closed {
		_ = ws.Conn.WriteMessage(websocket.TextMessage, ws.dataToFlush)
		ws.dataToFlush = []byte("")
	}
}

// Can flush empty string for HTMX requests, it's normal.
func (ws *ControllerWs) Flush() error {
	ws.mu.Lock()
	defer ws.mu.Unlock()
	err := ws.Conn.WriteMessage(websocket.TextMessage, ws.dataToFlush)
	if err != nil {
		return err
	}
	ws.dataToFlush = []byte("")
	return nil
}
