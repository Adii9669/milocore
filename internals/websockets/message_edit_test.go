package websockets

import (
	"chat-server/internals/events"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestEditedMessageUsesSeparateEventAndPreservesReply(t *testing.T) {
	editedAt := time.Now().UTC()
	reply := uuid.New()
	data, err := seralizeMessageEvent(events.MessageEvent{
		ID: uuid.New(), EventType: events.MessageEdited, EditedAt: &editedAt, ReplyToID: &reply,
		Content: "Revised",
	})
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Event string
		Data  WSMessagePayload
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Event != "message.edited" || decoded.Data.Content != "Revised" ||
		decoded.Data.ReplyToID == nil || *decoded.Data.ReplyToID != reply ||
		decoded.Data.EditedAt == nil || !decoded.Data.EditedAt.Equal(editedAt) {
		t.Fatalf("unexpected edit event: %s", data)
	}
}

func TestMessageHideAndRemovalRequestReachOnlyTheIntendedAccount(t *testing.T) {
	hub := NewHub()
	sender, peer, channel, message := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	author := &Client{userID: sender, send: make(chan []byte, 2)}
	otherDevice := &Client{userID: sender, send: make(chan []byte, 2)}
	otherMember := &Client{userID: peer, send: make(chan []byte, 2)}
	for _, client := range []*Client{author, otherDevice, otherMember} {
		hub.handleRegister(client)
	}
	hub.channels[channel] = map[*Client]bool{author: true, otherDevice: true, otherMember: true}
	hub.handleRouteMessageDeletion(events.MessageDeletionEvent{MessageID: message, ChannelID: &channel, SenderID: sender, HiddenFor: &sender})
	go hub.PublishRemovalRequest(message, channel, sender)
	(<-hub.roomAction)()
	for _, client := range []*Client{author, otherDevice} {
		for _, kind := range []string{"message.deleted", "message.removal_requested"} {
			select {
			case payload := <-client.send:
				var event struct {
					Event string
					Data  struct {
						MessageID uuid.UUID
					}
				}
				if err := json.Unmarshal(payload, &event); err != nil || event.Event != kind || event.Data.MessageID != message {
					t.Fatalf("unexpected event: %s", payload)
				}
			default:
				t.Fatalf("missing %s", kind)
			}
		}
	}
	if len(otherMember.send) != 0 {
		t.Fatal("private message action leaked to another member")
	}
}
