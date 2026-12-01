package services

import (
	"chat-server/internals/db/models"
	"testing"

	"github.com/google/uuid"
)

func TestReplyTargetMustBeInTheSameConversation(t *testing.T) {
	sender, peer, outsider, channel := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	dm := IncomingMessage{ReceiverID: &peer}
	group := IncomingMessage{ChannelID: &channel}

	for _, test := range []struct {
		target *models.Message
		reply  IncomingMessage
		valid  bool
	}{
		{&models.Message{SenderID: sender, ReceiverID: &peer}, dm, true},
		{&models.Message{SenderID: peer, ReceiverID: &sender}, dm, true},
		{&models.Message{SenderID: outsider, ReceiverID: &sender}, dm, false},
		{&models.Message{SenderID: peer, ReceiverID: &outsider}, dm, false},
		{&models.Message{ChannelID: &channel}, dm, false},
		{&models.Message{ChannelID: &channel}, group, true},
		{&models.Message{ChannelID: &outsider}, group, false},
		{nil, group, false},
	} {
		if got := sameReplyConversation(test.target, sender, test.reply); got != test.valid {
			t.Errorf("reply target %+v matched = %v, want %v", test.target, got, test.valid)
		}
	}
}
