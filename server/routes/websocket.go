package routes

import (
	"log/slog"
	"time"

	"github.com/Mopsgamer/draqun/server/model"
	"github.com/Mopsgamer/draqun/server/session"
	"github.com/gofiber/fiber/v3"
)

type wsServeOptions struct {
	adopted bool
}

func runWebSocketLoop(ctxWs *session.ControllerWs) {
	for !ctxWs.IsClosed() && !ctxWs.IsHandoff() {
		messageType, message, err := ctxWs.Conn.ReadMessage()
		if err != nil {
			break
		}
		if ctxWs.IsHandoff() {
			break
		}

		start := time.Now()
		ctxWs.MessageType = messageType
		ctxWs.Message = message
		err = ctxWs.Flush()

		logWS(start, err, ctxWs)

		if err != nil {
			break
		}
	}
}

func serveGroupWebSocket(
	app *fiber.App,
	group model.Group,
	user model.User,
	ctxWs *session.ControllerWs,
	opts wsServeOptions,
) {
	defer session.TrackWebSocketHandler()()

	ctxWs.GroupId = group.Id
	ctxWs.UserId = user.Id
	ctxWs.Kind = session.WSKindGroup

	if !opts.adopted {
		session.UserSessionMap.Connect(user.Id, ctxWs)
		broadcastGroupMembersUpdate(app, group)
	}

	defer func() {
		session.UserSessionMap.Close(user.Id, ctxWs)
		if ctxWs.IsHandoff() {
			return
		}
		if !session.UserSessionMap.IsOnline(user.Id) {
			session.UserSessionMap.ScheduleDisconnectInGroup(user.Id, group.Id, session.UserDisconnectGracePeriod, func() {
				session.CollabHub.DisconnectAll(user.Id)
				session.WebRTCHub.Close(user.Id)
				if err := model.DeleteAllUserCollabSessions(user.Id); err != nil {
					slog.Error("failed to delete disconnected collaboration sessions", "user_id", user.Id, "error", err)
				}
				broadcastGroupChannelsUpdate(app, group)
			})
		}
		broadcastGroupMembersUpdate(app, group)
		ctxWs.Close()
	}()

	runWebSocketLoop(ctxWs)
}

func serveNotificationsWebSocket(
	app *fiber.App,
	user model.User,
	ctxWs *session.ControllerWs,
	opts wsServeOptions,
) {
	defer session.TrackWebSocketHandler()()

	ctxWs.GroupId = 0
	ctxWs.UserId = user.Id
	ctxWs.Kind = session.WSKindNotifications

	if !opts.adopted {
		session.UserSessionMap.Connect(user.Id, ctxWs)
		BroadcastUserPresenceUpdate(app, user.Id)
	}

	defer func() {
		session.UserSessionMap.Close(user.Id, ctxWs)
		if ctxWs.IsHandoff() {
			return
		}
		BroadcastUserPresenceUpdate(app, user.Id)
		ctxWs.Close()
	}()

	runWebSocketLoop(ctxWs)
}

// AdoptGroupWebSocket attaches a WebSocket connection handed over by the old
// server process to a new group connection handler.
func AdoptGroupWebSocket(
	app *fiber.App,
	userId, groupId uint64,
	ip string,
	subs []session.EventPick,
	conn *session.WSConn,
) error {
	user, err := model.NewUserFromId(userId)
	if err != nil {
		return err
	}
	group, err := model.NewGroupFromId(groupId)
	if err != nil {
		return err
	}
	ctxWs := session.NewAdopted(app, ip)
	ctxWs.Subs = subs
	ctxWs.Conn = conn
	ctxWs.UserId = userId
	ctxWs.GroupId = groupId
	ctxWs.Kind = session.WSKindGroup
	session.UserSessionMap.Connect(userId, ctxWs)
	go serveGroupWebSocket(app, group, user, ctxWs, wsServeOptions{adopted: true})
	return nil
}

// AdoptNotificationsWebSocket attaches a handed-over WebSocket connection to a
// new notification connection handler.
func AdoptNotificationsWebSocket(
	app *fiber.App,
	userId uint64,
	ip string,
	subs []session.EventPick,
	conn *session.WSConn,
) error {
	user, err := model.NewUserFromId(userId)
	if err != nil {
		return err
	}
	ctxWs := session.NewAdopted(app, ip)
	ctxWs.Subs = subs
	ctxWs.Conn = conn
	ctxWs.UserId = userId
	ctxWs.Kind = session.WSKindNotifications
	session.UserSessionMap.Connect(userId, ctxWs)
	go serveNotificationsWebSocket(app, user, ctxWs, wsServeOptions{adopted: true})
	return nil
}

// RestorePendingDisconnect re-arms a user's pending collaboration cleanup timer
// after an upgrade handoff.
func RestorePendingDisconnect(app *fiber.App, userId, groupId uint64, delay time.Duration) {
	if delay < 0 {
		delay = 0
	}
	session.UserSessionMap.ScheduleDisconnectInGroup(userId, groupId, delay, func() {
		session.CollabHub.DisconnectAll(userId)
		session.WebRTCHub.Close(userId)
		if err := model.DeleteAllUserCollabSessions(userId); err != nil {
			slog.Error("failed to delete disconnected collaboration sessions", "user_id", userId, "error", err)
		}
		if groupId != 0 {
			if group, err := model.NewGroupFromId(groupId); err == nil {
				broadcastGroupChannelsUpdate(app, group)
			}
		}
	})
}
