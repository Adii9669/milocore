package websockets

import (
	"chat-server/internals/events"
	"chat-server/internals/services"
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
)

type receiptMessageService struct {
	services.MessageService
	sender uuid.UUID
	err    error
}

func (s receiptMessageService) RecordDMReceipt(context.Context, uuid.UUID, uuid.UUID, bool) (uuid.UUID, error) {
	return s.sender, s.err
}

func TestReadReceiptAcknowledgesReaderAfterPersistence(t *testing.T) {
	senderID, receiverID, messageID := uuid.New(), uuid.New(), uuid.New()
	sender := &Client{send: make(chan []byte, 2)}
	receiver := &Client{userID: receiverID, send: make(chan []byte, 2), ctx: context.Background()}
	hub := &Hub{
		users: map[uuid.UUID]map[*Client]bool{
			senderID:   {sender: true},
			receiverID: {receiver: true},
		},
		roomAction: make(chan func(), 2),
	}
	receiver.hub = hub
	for _, tc := range []struct {
		name   string
		svc    receiptMessageService
		sends  int
		reader bool
	}{
		{"new receipt", receiptMessageService{sender: senderID}, 2, true},
		{"already read", receiptMessageService{}, 1, true},
		{"rejected", receiptMessageService{err: errors.New("denied")}, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			receiver.messageService = tc.svc
			receiver.handleReceipt(messageID, "read")
			if len(hub.roomAction) != tc.sends {
				t.Fatalf("queued %d events, want %d", len(hub.roomAction), tc.sends)
			}
			for len(hub.roomAction) > 0 {
				(<-hub.roomAction)()
			}
			if tc.reader {
				select {
				case payload := <-receiver.send:
					var event MessageStatusEvent
					if err := json.Unmarshal(payload, &event); err != nil || event.MessageID != messageID.String() || event.Status != "read" {
						t.Fatalf("unexpected reader acknowledgment: %s", payload)
					}
				default:
					t.Fatal("reader did not receive acknowledgment")
				}
			}
		})
	}
}

func TestDirectMessageRoutingEchoesPersistedMessageToSenderAndReceiver(t *testing.T) {
	senderID, receiverID := uuid.New(), uuid.New()
	sender := &Client{userID: senderID, send: make(chan []byte, 1)}
	receiver := &Client{userID: receiverID, send: make(chan []byte, 1)}
	hub := &Hub{users: map[uuid.UUID]map[*Client]bool{
		senderID:   {sender: true},
		receiverID: {receiver: true},
	}, unregister: make(chan *Client)}
	payload := []byte(`{"event":"message","data":{"id":"persisted-id"}}`)
	hub.routeDMMessage(payload, events.MessageEvent{SenderID: senderID, ReceiverID: &receiverID})

	for name, client := range map[string]*Client{"sender": sender, "receiver": receiver} {
		select {
		case delivered := <-client.send:
			if string(delivered) != string(payload) {
				t.Errorf("%s received unexpected payload: %s", name, delivered)
			}
		default:
			t.Errorf("%s did not receive persisted message event", name)
		}
	}
}
