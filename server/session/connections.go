package session

import (
	"log"
	"net"
	"slices"
	"sync"
	"time"
)

const UserDisconnectGracePeriod = 10 * time.Second

type userSessionMap map[uint64][]*ControllerWs

type pendingDisconnect struct {
	timer   *time.Timer
	fireAt  time.Time
	groupId uint64
}

var UserSessionMap = make(userSessionMap)
var sessionMu sync.RWMutex
var disconnectMu sync.Mutex
var pendingDisconnects = make(map[uint64]*pendingDisconnect)
var handoffActive bool
var webSocketHandlers sync.WaitGroup

// TrackWebSocketHandler tracks a handler through its deferred cleanup.
func TrackWebSocketHandler() func() {
	webSocketHandlers.Add(1)
	return webSocketHandlers.Done
}

// WaitForWebSocketHandlers waits for all tracked WebSocket handlers to finish.
func WaitForWebSocketHandlers() {
	webSocketHandlers.Wait()
}

// CloseAllConnections closes every active WebSocket connection and clears pending disconnects.
func CloseAllConnections() {
	sessionMu.Lock()
	var all []*ControllerWs
	for userId, list := range UserSessionMap {
		all = append(all, list...)
		delete(UserSessionMap, userId)
	}
	sessionMu.Unlock()

	disconnectMu.Lock()
	for userId, entry := range pendingDisconnects {
		entry.timer.Stop()
		delete(pendingDisconnects, userId)
	}
	disconnectMu.Unlock()

	for _, ws := range all {
		ws.Close()
	}
}

// Push data for each connection by user id.
func (conns *userSessionMap) Push(data string, pick EventPick) {
	sessionMu.RLock()
	defer sessionMu.RUnlock()
	for userId := range *conns {
		for _, ws := range (*conns)[userId] {
			if slices.Contains(ws.Subs, pick) {
				continue
			}
			ws.Push(data)
		}
	}
}

// Push data to all active connections for a specific user id.
func (conns *userSessionMap) PushUser(userId uint64, data string) {
	sessionMu.RLock()
	defer sessionMu.RUnlock()
	for _, ws := range (*conns)[userId] {
		ws.Push(data)
	}
}

// Push data to all active connections in a group.
func (conns *userSessionMap) PushGroup(groupId uint64, data string) {
	sessionMu.RLock()
	defer sessionMu.RUnlock()
	for userId := range *conns {
		for _, ws := range (*conns)[userId] {
			if ws.GroupId == groupId {
				ws.Push(data)
			}
		}
	}
}

func (conns userSessionMap) Connections(userId uint64) []*ControllerWs {
	sessionMu.RLock()
	defer sessionMu.RUnlock()
	return conns[userId]
}

// GroupUserIDs returns all unique user IDs that currently have an active connection in the given group.
func (conns *userSessionMap) GroupUserIDs(groupId uint64) []uint64 {
	sessionMu.RLock()
	defer sessionMu.RUnlock()
	var userIds []uint64
	for userId := range *conns {
		for _, ws := range (*conns)[userId] {
			if ws.GroupId == groupId {
				userIds = append(userIds, userId)
				break
			}
		}
	}
	return userIds
}

func (conns userSessionMap) IsOnline(userId uint64) bool {
	sessionMu.RLock()
	defer sessionMu.RUnlock()
	return len(conns[userId]) > 0
}

func (conns userSessionMap) Connect(userId uint64, ws *ControllerWs) {
	disconnectMu.Lock()
	defer disconnectMu.Unlock()
	if entry, ok := pendingDisconnects[userId]; ok {
		entry.timer.Stop()
		delete(pendingDisconnects, userId)
	}

	sessionMu.Lock()
	defer sessionMu.Unlock()
	conns[userId] = append(conns[userId], ws)
}

func (conns userSessionMap) Close(userId uint64, ws *ControllerWs) {
	sessionMu.Lock()
	defer sessionMu.Unlock()
	i := slices.Index(conns[userId], ws)
	if i != -1 {
		conns[userId] = slices.Delete(conns[userId], i, i+1)
	}
}

func (conns userSessionMap) ScheduleDisconnect(userId uint64, delay time.Duration, onDisconnect func()) {
	conns.scheduleDisconnect(userId, 0, delay, onDisconnect)
}

func (conns userSessionMap) ScheduleDisconnectInGroup(userId, groupId uint64, delay time.Duration, onDisconnect func()) {
	conns.scheduleDisconnect(userId, groupId, delay, onDisconnect)
}

func (conns userSessionMap) scheduleDisconnect(userId, groupId uint64, delay time.Duration, onDisconnect func()) {
	disconnectMu.Lock()
	defer disconnectMu.Unlock()

	sessionMu.RLock()
	online := len(conns[userId]) > 0
	sessionMu.RUnlock()
	if online {
		return
	}

	if entry, ok := pendingDisconnects[userId]; ok {
		entry.timer.Stop()
	}
	entry := &pendingDisconnect{
		fireAt:  time.Now().Add(delay),
		groupId: groupId,
	}
	entry.timer = time.AfterFunc(delay, func() {
		disconnectMu.Lock()
		defer disconnectMu.Unlock()

		if pendingDisconnects[userId] != entry {
			return
		}
		delete(pendingDisconnects, userId)

		sessionMu.RLock()
		online := len(conns[userId]) > 0
		sessionMu.RUnlock()
		if !online {
			onDisconnect()
		}
	})
	pendingDisconnects[userId] = entry
}

// PendingDisconnectInfo is the serializable state of a scheduled disconnect.
type PendingDisconnectInfo struct {
	UserId  uint64 `json:"user_id"`
	GroupId uint64 `json:"group_id"`
	DelayMs int64  `json:"delay_ms"`
}

// HandoffConnection is an active WebSocket connection parked for transfer to
// the new process.
type HandoffConnection struct {
	UserId  uint64
	GroupId uint64
	Kind    string
	IP      string
	Subs    []EventPick
	Prefix  []byte
	WS      *ControllerWs
	Raw     net.Conn
}

// Release closes the old process's copy of the socket.
func (hc *HandoffConnection) Release() {
	if hc.WS != nil && hc.WS.Conn != nil {
		hc.WS.Conn.Release()
		return
	}
	if hc.Raw != nil {
		_ = hc.Raw.Close()
	}
}

// TakeConnectionsForHandoff freezes session pushes, removes all active
// WebSocket connections and their pending disconnect timers from this process,
// and parks every socket so its descriptor can be sent to the new process.
func TakeConnectionsForHandoff(parkTimeout time.Duration) ([]*HandoffConnection, []PendingDisconnectInfo) {
	now := time.Now()
	var pending []PendingDisconnectInfo
	disconnectMu.Lock()
	for userId, entry := range pendingDisconnects {
		entry.timer.Stop()
		remaining := entry.fireAt.Sub(now)
		if remaining < 0 {
			remaining = 0
		}
		pending = append(pending, PendingDisconnectInfo{
			UserId:  userId,
			GroupId: entry.groupId,
			DelayMs: remaining.Milliseconds(),
		})
		delete(pendingDisconnects, userId)
	}
	disconnectMu.Unlock()

	type item struct {
		userId uint64
		ws     *ControllerWs
	}
	var items []item
	sessionMu.Lock()
	handoffActive = true
	for userId, list := range UserSessionMap {
		for _, ws := range list {
			if ws != nil {
				items = append(items, item{userId: userId, ws: ws})
			}
		}
		delete(UserSessionMap, userId)
	}
	sessionMu.Unlock()

	for _, it := range items {
		it.ws.MarkHandoff()
	}

	out := make([]*HandoffConnection, 0, len(items))
	for _, it := range items {
		ws := it.ws
		if ws.Conn == nil {
			ws.Close()
			continue
		}
		prefix, raw, err := ws.Conn.Park(parkTimeout)
		if err != nil {
			log.Printf("cannot hand off websocket for user %d: %v", it.userId, err)
			ws.Conn.ForceClose()
			continue
		}
		out = append(out, &HandoffConnection{
			UserId:  it.userId,
			GroupId: ws.GroupId,
			Kind:    ws.Kind,
			IP:      ws.IP,
			Subs:    append([]EventPick(nil), ws.Subs...),
			Prefix:  prefix,
			WS:      ws,
			Raw:     raw,
		})
	}
	return out, pending
}
