package internal

import (
	"time"

	"github.com/Mopsgamer/draqun/server/session"
)

const (
	handoffSocketEnv = "DRAQUN_HANDOFF_SOCKET"

	handoffParkTimeout    = 5 * time.Second
	handoffDialTimeout    = 5 * time.Second
	handoffIODeadline     = 60 * time.Second
	handoffWaitTimeout    = shutdownTimeout + 15*time.Second
	handoffMaxMessageSize = 64 << 20
)

type handoffEnvelope struct {
	Kind     string           `json:"kind"`
	Snapshot *handoffSnapshot `json:"snapshot,omitempty"`
	WS       *handoffWS       `json:"ws,omitempty"`
}

type handoffSnapshot struct {
	Collab             []byte                          `json:"collab"`
	PendingDisconnects []session.PendingDisconnectInfo `json:"pending_disconnects,omitempty"`
}

type handoffWS struct {
	UserId  uint64              `json:"user_id"`
	GroupId uint64              `json:"group_id"`
	Kind    string              `json:"kind"`
	IP      string              `json:"ip"`
	Subs    []session.EventPick `json:"subs,omitempty"`
	Prefix  []byte              `json:"prefix,omitempty"`
}
