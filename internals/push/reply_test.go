package push

import (
	"chat-server/internals/events"
	"testing"

	"github.com/google/uuid"
)

func TestReplyNotificationOnlyTargetsOriginalAuthor(t *testing.T) {
	sender, peer := uuid.New(), uuid.New()
	notifier := &Sender{queue: make(chan notification, 1)}
	message := events.MessageEvent{SenderID: sender, SenderName: "Alice", ReceiverID: &peer, ReplyAuthorID: peer}

	t.Setenv("FEATURE_MESSAGE_ACTIONS", "false")
	notifier.Message(message)
	if notification := <-notifier.queue; notification.replyAuthor != uuid.Nil {
		t.Fatal("flag off sends a reply-specific notification")
	}

	t.Setenv("FEATURE_MESSAGE_ACTIONS", "true")
	notifier.Message(message)
	if n := <-notifier.queue; n.replyAuthor != peer || n.replySender != "Alice" || len(n.users) != 1 || n.users[0] != peer {
		t.Fatalf("unexpected notification: %+v", n)
	}

	message.ReplyAuthorID = sender
	notifier.Message(message)
	if n := <-notifier.queue; n.replyAuthor != uuid.Nil || n.replySender != "" {
		t.Fatalf("self-reply produced a reply-specific notification: %+v", n)
	}
}
