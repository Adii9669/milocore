package events

import (
	"time"

	"github.com/google/uuid"
)

type EventType string

const (
	MessageSend      EventType = "message.send"
	MessageEdited    EventType = "message.edited"
	MessageDelivered EventType = "message.delivered"
	MessageRead      EventType = "message.read"
)

type MessageEvent struct {
	ID            uuid.UUID
	Type          string
	EventType     EventType
	Content       string
	CreatedAt     time.Time
	ReplyAuthorID uuid.UUID
	ReplyToID     *uuid.UUID
	EditedAt      *time.Time

	SenderID   uuid.UUID
	SenderName string

	ReceiverID     *uuid.UUID
	ChannelID      *uuid.UUID
	FileURL        *string
	FilePreviewURL *string
	FileName       *string
	FileSize       *int64
	MimeType       *string
}

type MessageDeletionEvent struct {
	DeletedAt  *time.Time
	HiddenFor  *uuid.UUID
	Repeated   bool
	MessageID  uuid.UUID
	SenderID   uuid.UUID
	ReceiverID *uuid.UUID
	ChannelID  *uuid.UUID
}
