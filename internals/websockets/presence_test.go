package websockets

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestPresenceTracksPeerAcrossConnections(t *testing.T) {
	hub := NewHub()
	viewer := &Client{userID: uuid.New(), send: make(chan []byte, 1)}
	peer := &Client{userID: uuid.New(), send: make(chan []byte)}
	otherDevice := &Client{userID: peer.userID, send: make(chan []byte)}
	hub.handleRegister(viewer)
	hub.handleRegister(peer)
	hub.handleRegister(otherDevice)

	lastActiveAt := time.Now().UTC()
	check := func(online bool, lastActive *time.Time) {
		t.Helper()
		hub.publishPresence(viewer, peer.userID, lastActive)
		var event struct {
			Event string
			Data  presenceData
		}
		raw := <-viewer.send
		if err := json.Unmarshal(raw, &event); err != nil {
			t.Fatal(err)
		}
		if event.Event != "presence.updated" || event.Data.UserID != peer.userID || event.Data.Online != online {
			t.Fatalf("unexpected presence: %s", raw)
		}
		if online || lastActive == nil {
			if event.Data.LastActiveAt != nil {
				t.Fatalf("unexpected last active time: %s", raw)
			}
		} else if event.Data.LastActiveAt == nil || !event.Data.LastActiveAt.Equal(*lastActive) {
			t.Fatalf("missing or incorrect last active time: %s", raw)
		}
	}
	check(true, &lastActiveAt)
	hub.handleUnregister(peer)
	check(true, &lastActiveAt)
	hub.handleUnregister(otherDevice)
	check(false, &lastActiveAt)
	check(false, nil)
}
