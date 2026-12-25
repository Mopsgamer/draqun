package internal

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Mopsgamer/draqun/server/model"
	"github.com/Mopsgamer/draqun/server/session"
	"github.com/gofiber/fiber/v3/client"
	"github.com/pion/webrtc/v4"
)

func createCollabChannelForUpgradeTest(t *testing.T, ts *TestServer, cookieOwner string, groupId uint64) model.Channel {
	t.Helper()
	resp, err := ts.Client.R().
		SetHeader("Cookie", cookieOwner).
		SetFormDataWithMap(map[string]string{
			"name":        "upgrade_voice",
			"moniker":     "Upgrade Voice",
			"description": "Upgrade test voice channel",
			"type":        "collab",
		}).
		Post(fmt.Sprintf("/groups/%d/channels/create", groupId))
	if err != nil {
		t.Fatalf("create collab channel: %v", err)
	}
	resp.Close()

	channels, err := model.GetGroupChannels(groupId)
	if err != nil {
		t.Fatalf("list group channels: %v", err)
	}
	for _, ch := range channels {
		if ch.IsCollab() {
			return ch
		}
	}
	t.Fatal("collab channel was not created")
	return model.Channel{}
}

func joinCollabForUpgradeTest(t *testing.T, ts *TestServer, cookie string, groupId, channelId uint64) {
	t.Helper()
	resp, err := ts.Client.R().
		SetHeader("Cookie", cookie).
		SetHeader("HX-Request", "true").
		Post(fmt.Sprintf("/groups/%d/collab/channels/%d/join?subchannel=new", groupId, channelId))
	if err != nil {
		t.Fatalf("join collab channel: %v", err)
	}
	defer resp.Close()
	if resp.StatusCode() != http.StatusOK {
		t.Fatalf("join collab status = %d, want 200", resp.StatusCode())
	}
}

type testWebRTCOffer struct {
	pc        *webrtc.PeerConnection
	sdp       string
	videoMids map[string]string
}

func makeTestWebRTCOffer(t *testing.T) *testWebRTCOffer {
	t.Helper()
	pc, err := webrtc.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatalf("new peer connection: %v", err)
	}
	t.Cleanup(func() { _ = pc.Close() })

	sources := []string{"camera", "screen", "file"}
	transceivers := make(map[string]*webrtc.RTPTransceiver, len(sources))
	for _, source := range sources {
		transceiver, err := pc.AddTransceiverFromKind(webrtc.RTPCodecTypeVideo, webrtc.RTPTransceiverInit{
			Direction: webrtc.RTPTransceiverDirectionSendrecv,
		})
		if err != nil {
			t.Fatalf("add %s transceiver: %v", source, err)
		}
		transceivers[source] = transceiver
	}
	offer, err := pc.CreateOffer(nil)
	if err != nil {
		t.Fatalf("create offer: %v", err)
	}
	if err := pc.SetLocalDescription(offer); err != nil {
		t.Fatalf("set local description: %v", err)
	}
	select {
	case <-webrtc.GatheringCompletePromise(pc):
	case <-time.After(10 * time.Second):
		t.Fatal("timed out gathering ICE candidates")
	}
	videoMids := make(map[string]string, len(sources))
	for _, source := range sources {
		mid := transceivers[source].Mid()
		if mid == "" {
			t.Fatalf("missing %s transceiver MID", source)
		}
		videoMids[source] = mid
	}
	local := pc.LocalDescription()
	if local == nil || local.SDP == "" {
		t.Fatal("offer has no SDP")
	}
	return &testWebRTCOffer{pc: pc, sdp: local.SDP, videoMids: videoMids}
}

func postCollabSignalForChannel(t *testing.T, ts *TestServer, cookie string, groupId, channelId uint64, offer *testWebRTCOffer) *client.Response {
	t.Helper()
	resp, err := ts.Client.R().
		SetHeader("Cookie", cookie).
		SetJSON(map[string]any{
			"channel_id":      channelId,
			"subchannel_name": "1",
			"sdp":             offer.sdp,
			"type":            "offer",
			"video_mids":      offer.videoMids,
		}).
		Post(fmt.Sprintf("/groups/%d/collab/signal", groupId))
	if err != nil {
		t.Fatalf("post collab signal: %v", err)
	}
	return resp
}

func TestCollabSignalReturns503WhileDraining(t *testing.T) {
	app := testSetupApp(t)
	ts := startTestServer(t, app)

	session.WebRTCHub.CloseAll()
	session.CollabHub.CloseAll()
	t.Cleanup(func() {
		session.WebRTCHub.CloseAll()
		session.CollabHub.CloseAll()
	})

	cookieOwner, owner := createTestUserCookie(t, "Drain Owner", "drain_owner", "drain_owner@example.com")
	group := createTestGroupDirectly(t, int64(owner.Id), "Drain Group", "drain_group")
	channel := createCollabChannelForUpgradeTest(t, ts, cookieOwner, group.Id)
	joinCollabForUpgradeTest(t, ts, cookieOwner, group.Id, channel.Id)

	offer := makeTestWebRTCOffer(t)
	payload := map[string]any{
		"channel_id":      channel.Id,
		"subchannel_name": "1",
		"sdp":             "v=0",
		"type":            "offer",
		"video_mids":      map[string]string{},
	}
	postSignal := func() (int, string) {
		resp, err := ts.Client.R().
			SetHeader("Cookie", cookieOwner).
			SetJSON(payload).
			Post(fmt.Sprintf("/groups/%d/collab/signal", group.Id))
		if err != nil {
			t.Fatalf("post signal: %v", err)
		}
		defer resp.Close()
		return resp.StatusCode(), resp.String()
	}

	if !session.WebRTCHub.TryBeginDrain() {
		t.Fatal("TryBeginDrain failed with no active calls")
	}
	status, text := postSignal()
	if status != http.StatusServiceUnavailable {
		t.Fatalf("signal while draining status = %d, want 503 (body: %s)", status, text)
	}
	if !strings.Contains(strings.ToLower(text), "upgrad") {
		t.Fatalf("503 body should explain the upgrade, got: %s", text)
	}

	session.WebRTCHub.CancelDrain()
	status, text = postSignal()
	if status == http.StatusServiceUnavailable {
		t.Fatalf("signal after CancelDrain still returned 503: %s", text)
	}
	if status != http.StatusInternalServerError {
		t.Fatalf("invalid offer after CancelDrain status = %d, want 500 (body: %s)", status, text)
	}

	// A valid offer must be answered after the drain is cancelled.
	resp := postCollabSignalForChannel(t, ts, cookieOwner, group.Id, channel.Id, offer)
	defer resp.Close()
	if resp.StatusCode() != http.StatusOK {
		t.Fatalf("valid offer after CancelDrain status = %d, want 200 (body: %s)", resp.StatusCode(), resp.String())
	}
}

func TestCollabSignalRealOfferAndUpgradeDeferral(t *testing.T) {
	app := testSetupApp(t)
	ts := startTestServer(t, app)

	session.WebRTCHub.CloseAll()
	session.CollabHub.CloseAll()
	t.Cleanup(func() {
		session.WebRTCHub.CancelDrain()
		session.WebRTCHub.CloseAll()
		session.CollabHub.CloseAll()
	})

	cookieOwner, owner := createTestUserCookie(t, "Defer Owner", "defer_owner", "defer_owner@example.com")
	group := createTestGroupDirectly(t, int64(owner.Id), "Defer Group", "defer_group")
	channel := createCollabChannelForUpgradeTest(t, ts, cookieOwner, group.Id)
	joinCollabForUpgradeTest(t, ts, cookieOwner, group.Id, channel.Id)

	first := makeTestWebRTCOffer(t)
	resp := postCollabSignalForChannel(t, ts, cookieOwner, group.Id, channel.Id, first)
	if resp.StatusCode() != http.StatusOK {
		t.Fatalf("first offer status = %d, want 200 (body: %s)", resp.StatusCode(), resp.String())
	}
	answerBody := resp.String()
	resp.Close()
	var answer struct {
		SDP  string `json:"sdp"`
		Type string `json:"type"`
	}
	if err := json.Unmarshal([]byte(answerBody), &answer); err != nil {
		t.Fatalf("decode answer: %v (body: %s)", err, answerBody)
	}
	if answer.SDP == "" || answer.Type != "answer" {
		t.Fatalf("unexpected answer: %+v", answer)
	}
	if err := first.pc.SetRemoteDescription(webrtc.SessionDescription{
		SDP:  answer.SDP,
		Type: webrtc.SDPTypeAnswer,
	}); err != nil {
		t.Fatalf("client set remote answer: %v", err)
	}
	if got := session.WebRTCHub.ActiveCount(); got != 1 {
		t.Fatalf("ActiveCount = %d, want 1", got)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	waitDone := make(chan bool, 1)
	go func() {
		waitDone <- waitForCollabIdle(ctx)
	}()

	// The upgrade must wait while the call is active.
	select {
	case <-waitDone:
		t.Fatal("waitForCollabIdle returned while a WebRTC call is active")
	case <-time.After(350 * time.Millisecond):
	}
	if session.WebRTCHub.TryBeginDrain() {
		t.Fatal("TryBeginDrain succeeded while a WebRTC call is active")
	}

	// End the call; the upgrade wait must finish and freeze new offers.
	session.WebRTCHub.Close(owner.Id)
	if got := session.WebRTCHub.ActiveCount(); got != 0 {
		t.Fatalf("ActiveCount after Close = %d, want 0", got)
	}
	select {
	case ok := <-waitDone:
		if !ok {
			t.Fatal("waitForCollabIdle returned false without cancellation")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("waitForCollabIdle did not finish after the last call ended")
	}

	second := makeTestWebRTCOffer(t)
	resp = postCollabSignalForChannel(t, ts, cookieOwner, group.Id, channel.Id, second)
	body := resp.String()
	status := resp.StatusCode()
	resp.Close()
	if status != http.StatusServiceUnavailable {
		t.Fatalf("offer during drain status = %d, want 503 (body: %s)", status, body)
	}

	session.WebRTCHub.CancelDrain()
	third := makeTestWebRTCOffer(t)
	resp = postCollabSignalForChannel(t, ts, cookieOwner, group.Id, channel.Id, third)
	body = resp.String()
	status = resp.StatusCode()
	resp.Close()
	if status != http.StatusOK {
		t.Fatalf("offer after CancelDrain status = %d, want 200 (body: %s)", status, body)
	}
	if got := session.WebRTCHub.ActiveCount(); got != 1 {
		t.Fatalf("ActiveCount after new offer = %d, want 1", got)
	}
}

func TestWaitForCollabIdleCancelledContext(t *testing.T) {
	session.WebRTCHub.CloseAll()
	session.WebRTCHub.CancelDrain()
	t.Cleanup(func() {
		session.WebRTCHub.CloseAll()
	})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if waitForCollabIdle(ctx) {
		t.Fatal("waitForCollabIdle returned true for a cancelled context")
	}
	// It must not have frozen offers.
	_, err := session.WebRTCHub.HandleOffer(1, 1, 1, "1", nil, webrtc.SessionDescription{})
	if err == session.ErrUpgradeInProgress {
		t.Fatal("waitForCollabIdle left offers frozen after cancellation")
	}
}
