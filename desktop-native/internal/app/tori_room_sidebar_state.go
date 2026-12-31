package app

import (
	"slices"

	"github.com/yetone/alma/desktop-native/internal/api"
)

// roomSidebarStatus is display evidence, not a run/goal/admission decision.
// Unknown means no current room snapshot (or unsupported runtime fields);
// callers must not present its zero-value counts as an idle room.
type roomSidebarStatus struct {
	Known           bool
	Working, Queued int
	Paused          bool
}

// roomReadScope captures the UI-owned client, socket epoch and the live
// transport generation at request start. Session is zero while disconnected.
type roomReadScope struct {
	client  *api.Client
	socket  *api.Socket
	epoch   uint64
	session uint64
}

func (a *App) botsRoomScope() roomReadScope {
	scope := roomReadScope{client: a.client, socket: a.socket, epoch: a.bots.roomEpoch}
	if scope.socket != nil {
		scope.session = scope.socket.Session()
	}
	return scope
}

func (a *App) botsRoomLive(scope roomReadScope) bool {
	return a.connected && scope.client != nil && scope.socket != nil && scope.session != 0 && scope.session == a.bots.roomSession
}

func (a *App) botsRoomUnknown() {
	if a.bots.roomsFresh {
		a.sbTouch()
	}
	a.bots.roomsFresh = false
	a.bots.roomsFreshClient = nil
}

// botsRoomInvalidate separates connection epochs. An explicit-empty event
// from the old connection is no more authoritative than an old REST read.
func (a *App) botsRoomInvalidate() {
	a.botsRefreshCancel()
	a.botPicInvalidate()
	a.bots.roomEpoch++
	a.bots.roomSession = 0
	a.botsRoomUnknown()
	clear(a.bots.thinking)
	clear(a.bots.thinkingAt)
	clear(a.bots.speaking)
	a.sbTouch()
}

// botsRoomClientChanged runs on the UI thread before replacing the selected
// client/socket. Old room IDs must not become navigation targets on a new host.
func (a *App) botsRoomClientChanged() {
	a.connected = false
	a.genSnapSeen = false
	a.botsRoomInvalidate()
	a.bots.rooms = nil
	a.bots.bots = nil
	a.bots.proposals = nil
	a.bots.templates = nil
	a.bots.groupTargets = nil
	a.bots.groupMemberships = nil
	a.bots.channelBindings = nil
	a.bots.loaded = false
	a.bots.failure = ""
	a.bots.newRoom = botsNewRoom{}
	a.bots.roomCreate = botRoomCreate{}
	a.bots.order = botsOrder{}
	a.bots.del = botDeleteConfirm{}
	a.bots.roomMemberAddOpen, a.bots.roomMembersFor = "", ""
	a.bots.roomMembersPres = presence{}
}

// botsRoomSocketCurrent validates a queued UI callback against the source
// that actually produced it. A reconnect reuses a Socket but not its Session.
func (a *App) botsRoomSocketCurrent(client *api.Client, sock *api.Socket, session uint64) bool {
	return client == a.client && sock == a.socket && sock != nil && sock.Session() == session
}

func (a *App) botsRoomSocketConnected(client *api.Client, sock *api.Socket, session uint64) bool {
	if session == 0 || !a.botsRoomSocketCurrent(client, sock, session) {
		return false
	}
	a.botsRoomInvalidate()
	a.bots.roomSession = session
	a.connected = true
	return true
}

func (a *App) botsRoomSocketClosed(client *api.Client, sock *api.Socket) {
	if !a.botsRoomSocketCurrent(client, sock, 0) {
		return
	}
	if a.connected || a.bots.roomsFresh {
		a.botsRoomInvalidate()
	}
	a.connected = false
	a.genSnapSeen = false
}

// botsRoomSocketEvent guards room/roster events at the UI queue boundary.
// High-frequency streamed deltas retain their original coalesced path.
func (a *App) botsRoomSocketEvent(client *api.Client, sock *api.Socket, ev api.Event) {
	switch ev.Type {
	case "room_state_changed", "bot_state_changed", "thread_generating":
		session := sock.Session()
		ev.Read()
		a.update(func() {
			if session != 0 && a.connected && a.bots.roomSession == session && a.botsRoomSocketCurrent(client, sock, session) {
				a.handleEvent(ev)
			}
		})
	default:
		a.onSocketEvent(ev)
	}
}

func (a *App) roomSidebarStatus(room *api.BotRoom) roomSidebarStatus {
	scope := a.botsRoomScope()
	if room == nil || room.ThreadID == "" || !a.bots.roomsFresh ||
		a.bots.roomsFreshClient != scope.client || a.bots.roomsFreshEpoch != scope.epoch ||
		a.bots.roomsFreshSession != scope.session || !a.botsRoomLive(scope) {
		return roomSidebarStatus{}
	}
	// The modern wire format uses explicit [] even while idle. Missing
	// fields are not evidence of an empty queue or an idle older server.
	if room.Runtime.QueuedBotIDs == nil {
		return roomSidebarStatus{}
	}
	ids, event := a.bots.thinking[room.ThreadID]
	if !event {
		ids = room.Runtime.ThinkingBotIDs
		if ids == nil {
			if author := a.bots.speaking[room.ThreadID]; author != nil && author.BotID != "" {
				ids = []string{author.BotID}
			} else if room.Runtime.SpeakingBotID != nil && *room.Runtime.SpeakingBotID != "" {
				ids = []string{*room.Runtime.SpeakingBotID}
			} else {
				return roomSidebarStatus{}
			}
		}
	}
	return roomSidebarProjection(room, ids)
}

// roomSidebarProjection counts only enabled known members, at most once,
// and never counts an active member again as queued. Waiting is a snapshot
// of permit contention, not the full scheduler or a FIFO position. Paused
// rooms may still have a final thinker; their queue indicator is suppressed
// just as in the open-room typing row.
func roomSidebarProjection(room *api.BotRoom, ids []string) roomSidebarStatus {
	status := roomSidebarStatus{Known: true, Paused: room.Paused}
	status.Working = roomSidebarCount(room.Members, ids, nil)
	if !room.Paused {
		status.Queued = roomSidebarCount(room.Members, room.Runtime.QueuedBotIDs, ids)
	}
	return status
}

func roomSidebarCount(members []api.BotRoomMember, ids, exclude []string) int {
	if len(ids) == 0 || len(members) == 0 {
		return 0
	}
	// Normal room rosters are small. Avoid a map/allocation for idle and
	// ordinary active rows; use a linear-size set for unusual large payloads.
	if len(ids) > 32 || len(exclude) > 32 || len(members) > 32 {
		known := make(map[string]bool, len(members))
		for _, member := range members {
			if member.Enabled && member.BotID != "" {
				known[member.BotID] = true
			}
		}
		for _, id := range exclude {
			delete(known, id)
		}
		n := 0
		for _, id := range ids {
			if known[id] {
				n++
				delete(known, id)
			}
		}
		return n
	}
	n := 0
	for i, id := range ids {
		if id == "" || slices.Contains(ids[:i], id) || slices.Contains(exclude, id) {
			continue
		}
		for _, member := range members {
			if member.BotID == id && member.Enabled {
				n++
				break
			}
		}
	}
	return n
}
