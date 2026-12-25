package session

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"
)

func TestUpgradeGateBlocksAndOpens(t *testing.T) {
	gate := newUpgradeGate()
	if gate.IsClosed() {
		t.Fatal("new upgrade gate must be open")
	}

	if !gate.Wait(0) {
		t.Fatal("open gate must not block")
	}

	gate.Close()
	if !gate.IsClosed() {
		t.Fatal("gate must report closed after Close")
	}

	waited := make(chan bool, 1)
	go func() {
		waited <- gate.Wait(0)
	}()
	select {
	case <-waited:
		t.Fatal("closed gate returned before Open")
	case <-time.After(50 * time.Millisecond):
	}

	if gate.Wait(20 * time.Millisecond) {
		t.Fatal("closed gate must time out when the timeout is short")
	}

	gate.Open()
	select {
	case ok := <-waited:
		if !ok {
			t.Fatal("gate Wait(0) returned false after Open")
		}
	case <-time.After(time.Second):
		t.Fatal("gate Wait(0) did not return after Open")
	}

	if gate.IsClosed() {
		t.Fatal("gate must be open after Open")
	}
	if !gate.Wait(10 * time.Millisecond) {
		t.Fatal("gate must pass immediately after Open")
	}

	// Close and Open are idempotent.
	gate.Close()
	gate.Close()
	gate.Open()
	gate.Open()
	if gate.IsClosed() {
		t.Fatal("gate must be open after repeated Close/Open calls")
	}
}

func TestWebRTCHubDrainFreezesNewOffers(t *testing.T) {
	WebRTCHub.CloseAll()
	defer WebRTCHub.CloseAll()

	// Simulate an active call.
	WebRTCHub.mu.Lock()
	WebRTCHub.clients[1] = &WebRTCClient{UserId: 1}
	WebRTCHub.mu.Unlock()

	if got := WebRTCHub.ActiveCount(); got != 1 {
		t.Fatalf("ActiveCount = %d, want 1", got)
	}
	if WebRTCHub.TryBeginDrain() {
		t.Fatal("TryBeginDrain succeeded while a call is active")
	}
	WebRTCHub.mu.RLock()
	draining := WebRTCHub.draining
	WebRTCHub.mu.RUnlock()
	if draining {
		t.Fatal("TryBeginDrain must not freeze offers while a call is active")
	}

	// End the call; the next attempt must freeze new offers.
	WebRTCHub.CloseAll()
	if WebRTCHub.ActiveCount() != 0 {
		t.Fatal("ActiveCount must be 0 after CloseAll")
	}
	if !WebRTCHub.TryBeginDrain() {
		t.Fatal("TryBeginDrain failed with no active calls")
	}

	_, err := WebRTCHub.HandleOffer(1, 1, 1, "1", nil, webrtc.SessionDescription{})
	if !errors.Is(err, ErrUpgradeInProgress) {
		t.Fatalf("HandleOffer while draining error = %v, want ErrUpgradeInProgress", err)
	}

	WebRTCHub.CancelDrain()
	_, err = WebRTCHub.HandleOffer(1, 1, 1, "1", nil, webrtc.SessionDescription{})
	if errors.Is(err, ErrUpgradeInProgress) {
		t.Fatal("HandleOffer still rejected after CancelDrain")
	}
}

func TestCollabHubStateHandoffRoundTrip(t *testing.T) {
	CollabHub.CloseAll()
	defer CollabHub.CloseAll()

	CollabHub.JoinSubchannel(7, "Alice", "/a.png", 3, 5, "Voice", "2")
	CollabHub.JoinSubchannel(8, "Bob", "/b.png", 3, 5, "Voice", "2")
	CollabHub.ToggleGlobalInput(7)
	CollabHub.SetCameraEnabled(7, true)
	CollabHub.SetScreenShared(7, true)
	CollabHub.SetFileShared(7, true, "slides.pdf")
	CollabHub.SetBitrate(7, 128)
	CollabHub.SetSignalStrength(7, "fair")
	CollabHub.ToggleUserMute(7, 8)

	CollabHub.SetCameraEnabled(8, true)

	snapshot, err := CollabHub.MarshalState()
	if err != nil {
		t.Fatalf("MarshalState: %v", err)
	}
	if len(snapshot) == 0 {
		t.Fatal("MarshalState returned no data")
	}

	CollabHub.CloseAll()
	if CollabHub.GetUserSession(7) != nil {
		t.Fatal("CloseAll did not clear sessions")
	}

	if err := CollabHub.RestoreState(snapshot); err != nil {
		t.Fatalf("RestoreState: %v", err)
	}

	alice := CollabHub.GetUserSession(7)
	if alice == nil {
		t.Fatal("user 7 session was not restored")
	}
	if !alice.GlobalInputMuted || !alice.IsCameraEnabled || !alice.IsScreenShared || !alice.IsFileShared {
		t.Fatalf("restored user 7 flags are wrong: %+v", alice)
	}
	if alice.SharedFileName != "slides.pdf" || alice.BitrateKbps != 128 || alice.SignalStrength != "fair" {
		t.Fatalf("restored user 7 fields are wrong: %+v", alice)
	}
	if !alice.UserMutes[8] {
		t.Fatal("restored user mute for user 8 is missing")
	}
	ch := alice.Channels[5]
	if ch == nil {
		t.Fatal("restored channel 5 is missing")
	}
	if ch.SubchannelName != "2" || ch.ChannelName != "Voice" {
		t.Fatalf("restored channel fields are wrong: %+v", ch)
	}
	if len(ch.Participants) != 2 || ch.Participants[7] == nil || ch.Participants[8] == nil {
		t.Fatalf("restored participants are wrong: %+v", ch.Participants)
	}
	if got := CollabHub.GetActiveSubchannels(5); len(got) != 1 || got[0] != "2" {
		t.Fatalf("GetActiveSubchannels = %v, want [2]", got)
	}
	if sub, ok := CollabHub.GetUserSubchannel(7, 5); !ok || sub != "2" {
		t.Fatalf("GetUserSubchannel = %q, %v; want 2, true", sub, ok)
	}
	if parts := CollabHub.GetRoomParticipants(5, "2"); len(parts) != 2 {
		t.Fatalf("GetRoomParticipants = %d, want 2", len(parts))
	}
	// RemoteStreams walks restored sessions and requires non-nil maps.
	if tiles := alice.RemoteStreams(); len(tiles) == 0 {
		t.Fatal("RemoteStreams returned no tiles for restored Bob session")
	}

	// Empty input clears state.
	if err := CollabHub.RestoreState(nil); err != nil {
		t.Fatalf("RestoreState(nil): %v", err)
	}
	if CollabHub.GetUserSession(7) != nil {
		t.Fatal("RestoreState(nil) kept old sessions")
	}

	// Defensive cleanup of nil maps and nil entries.
	raw := []byte(`{"1":null,"2":{"user_id":2,"channels":{"9":null,"10":{"channel_id":10,"participants":{"3":null}}}}}`)
	if err := CollabHub.RestoreState(raw); err != nil {
		t.Fatalf("RestoreState(raw): %v", err)
	}
	if CollabHub.GetUserSession(1) != nil {
		t.Fatal("nil session entry was not removed")
	}
	restored := CollabHub.GetUserSession(2)
	if restored == nil || restored.Channels == nil || restored.UserMutes == nil {
		t.Fatalf("restored session maps were not initialized: %+v", restored)
	}
	if _, exists := restored.Channels[9]; exists {
		t.Fatal("nil channel entry was not removed")
	}
	if restored.Channels[10] == nil || restored.Channels[10].Participants == nil {
		t.Fatalf("restored channel map was not initialized: %+v", restored.Channels)
	}
	if _, err := CollabHub.MarshalState(); err != nil {
		t.Fatalf("MarshalState after defensive restore: %v", err)
	}
}

func TestWSConnParkWhileReadBlocked(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	ws := NewWSConn(server, nil)

	readErr := make(chan error, 1)
	go func() {
		_, _, err := ws.ReadMessage()
		readErr <- err
	}()
	// Let ReadMessage block on the socket.
	time.Sleep(20 * time.Millisecond)

	start := time.Now()
	prefix, raw, err := ws.Park(time.Second)
	if err != nil {
		t.Fatalf("Park: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("Park took %v, want a quick interrupt", elapsed)
	}
	if len(prefix) != 0 {
		t.Fatalf("prefix = %d bytes, want 0", len(prefix))
	}
	if raw != server {
		t.Fatal("Park returned a different connection")
	}
	select {
	case err := <-readErr:
		if err == nil {
			t.Fatal("blocked ReadMessage returned without an error")
		}
	case <-time.After(time.Second):
		t.Fatal("blocked ReadMessage did not stop after Park")
	}
	ws.Release()
}

func TestWSConnParkRefusesPartialFrame(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	ws := NewWSConn(server, nil)

	readErr := make(chan error, 1)
	go func() {
		_, _, err := ws.ReadMessage()
		readErr <- err
	}()
	// Send only the first two bytes of a masked client frame.
	if _, err := client.Write([]byte{0x81, 0x83}); err != nil {
		t.Fatalf("write partial frame: %v", err)
	}
	// Wait until the reader has consumed the partial header.
	deadline := time.Now().Add(time.Second)
	for {
		ws.readMu.Lock()
		consumed := ws.consumed
		inRead := ws.inRead
		ws.readMu.Unlock()
		if inRead && consumed > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("reader did not consume partial frame: consumed=%d inRead=%v", consumed, inRead)
		}
		time.Sleep(2 * time.Millisecond)
	}

	start := time.Now()
	_, _, err := ws.Park(2 * time.Second)
	if err == nil {
		t.Fatal("Park succeeded for a connection in the middle of a frame")
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Fatalf("Park took %v on a partial frame, want a quick refusal", elapsed)
	}
	select {
	case <-readErr:
	case <-time.After(time.Second):
		t.Fatal("partial-frame reader did not stop after Park")
	}
	ws.ForceClose()
}

func clientMaskedFrame(opcode byte, payload []byte) []byte {
	frame := []byte{0x80 | opcode}
	switch n := len(payload); {
	case n <= 125:
		frame = append(frame, 0x80|byte(n))
	case n <= 65535:
		frame = append(frame, 0x80|126, byte(n>>8), byte(n))
	default:
		var b [8]byte
		binary.BigEndian.PutUint64(b[:], uint64(n))
		frame = append(frame, 0x80|127)
		frame = append(frame, b[:]...)
	}
	var mask [4]byte
	_, _ = rand.Read(mask[:])
	frame = append(frame, mask[:]...)
	for i, b := range payload {
		frame = append(frame, b^mask[i%4])
	}
	return frame
}

func TestWSConnHandoffPrefixPreservesMessages(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	oldConn := NewWSConn(server, nil)

	var wg sync.WaitGroup
	wg.Add(1)
	firstMsg := make(chan string, 1)
	go func() {
		defer wg.Done()
		mt, msg, err := oldConn.ReadMessage()
		if err != nil {
			t.Errorf("ReadMessage(first): %v", err)
			return
		}
		if mt != WSMessageText {
			t.Errorf("first message type = %d, want text", mt)
		}
		firstMsg <- string(msg)
	}()

	// Send two complete frames in one write so the second frame is buffered.
	batch := append(clientMaskedFrame(wsOpText, []byte("first")), clientMaskedFrame(wsOpText, []byte("second"))...)
	if _, err := client.Write(batch); err != nil {
		t.Fatalf("write frames: %v", err)
	}
	select {
	case msg := <-firstMsg:
		if msg != "first" {
			t.Fatalf("first message = %q, want first", msg)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for first message")
	}
	wg.Wait()

	// Park while the handler is between messages; the buffered second frame
	// must become the prefix for the new process.
	prefix, raw, err := oldConn.Park(time.Second)
	if err != nil {
		t.Fatalf("Park: %v", err)
	}
	if len(prefix) == 0 {
		t.Fatal("Park returned an empty prefix, expected buffered frame bytes")
	}
	if raw != server {
		t.Fatal("Park returned a different connection")
	}

	newConn := NewWSConn(raw, prefix)
	defer newConn.Close()

	go func() {
		_, _ = client.Write(clientMaskedFrame(wsOpText, []byte("third")))
	}()

	for _, want := range []string{"second", "third"} {
		_ = newConn.conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		mt, msg, err := newConn.ReadMessage()
		if err != nil {
			t.Fatalf("ReadMessage(%q): %v", want, err)
		}
		if mt != WSMessageText || string(msg) != want {
			t.Fatalf("ReadMessage = type %d, %q; want text, %q", mt, msg, want)
		}
	}

	// The old process's copy must not close the socket when the handler ends.
	oldConn.Close()
}

func TestTakeConnectionsForHandoffSnapshotsState(t *testing.T) {
	CloseAllConnections()
	defer CloseAllConnections()

	const (
		onlineUser  = uint64(101)
		offlineUser = uint64(102)
		groupId     = uint64(201)
	)

	client, server := net.Pipe()
	defer client.Close()
	ws := &ControllerWs{
		Conn:    NewWSConn(server, nil),
		GroupId: groupId,
		Kind:    WSKindGroup,
		IP:      "127.0.0.1",
		Subs:    []EventPick{"keep"},
	}
	UserSessionMap.Connect(onlineUser, ws)

	disconnectRan := make(chan struct{}, 1)
	UserSessionMap.ScheduleDisconnectInGroup(offlineUser, groupId, 500*time.Millisecond, func() {
		disconnectRan <- struct{}{}
	})

	conns, pending := TakeConnectionsForHandoff(time.Second)
	if len(conns) != 1 {
		t.Fatalf("handoff connections = %d, want 1", len(conns))
	}
	hc := conns[0]
	if hc.UserId != onlineUser || hc.GroupId != groupId || hc.Kind != WSKindGroup || hc.IP != "127.0.0.1" {
		t.Fatalf("handoff metadata is wrong: %+v", hc)
	}
	if len(hc.Subs) != 1 || hc.Subs[0] != "keep" {
		t.Fatalf("handoff subs = %v, want [keep]", hc.Subs)
	}
	if hc.Raw != server {
		t.Fatal("handoff raw connection is wrong")
	}
	if !ws.IsHandoff() {
		t.Fatal("connection was not marked as handoff")
	}
	if UserSessionMap.IsOnline(onlineUser) {
		t.Fatal("online user remained in the session map after Take")
	}

	if len(pending) != 1 {
		t.Fatalf("pending disconnects = %d, want 1", len(pending))
	}
	if pending[0].UserId != offlineUser || pending[0].GroupId != groupId {
		t.Fatalf("pending disconnect metadata is wrong: %+v", pending[0])
	}
	if pending[0].DelayMs <= 0 || pending[0].DelayMs > 500 {
		t.Fatalf("pending delay = %dms, want (0,500]", pending[0].DelayMs)
	}

	// The pending timer was cancelled by the snapshot.
	select {
	case <-disconnectRan:
		t.Fatal("pending disconnect callback ran after handoff snapshot")
	case <-time.After(650 * time.Millisecond):
	}

	// The handed-off socket stays open until Release.
	hc.Release()
	if _, err := server.Write([]byte("x")); err == nil {
		t.Fatal("released socket is still writable")
	}
}
