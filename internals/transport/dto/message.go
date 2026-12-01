package dto

import (
	"github.com/google/uuid"
	"time"
)

type MessageResponse struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Content string `json:"content"`

	CreatedAt        time.Time  `json:"createdAt"`
	ReplyToID        *uuid.UUID `json:"replyToId,omitempty"`
	EditedAt         *time.Time `json:"editedAt,omitempty"`
	DeletedAt        *time.Time `json:"deletedAt,omitempty"`
	RemovalRequested bool       `json:"removalRequested,omitempty"`

	//for dm
	IsMine *bool  `json:"isMine,omitempty"`
	Status string `json:"status,omitempty"`

	//for channels
	Sender         *SenderDTO `json:"sender,omitempty"`
	ChannelID      *string    `json:"channelId,omitempty"`
	FileURL        *string    `json:"fileUrl,omitempty"`
	FilePreviewURL *string    `json:"filePreviewUrl,omitempty"`
	FileName       *string    `json:"fileName,omitempty"`
	FileSize       *int64     `json:"fileSize,omitempty"`
	MimeType       *string    `json:"mimeType,omitempty"`
}

type SenderDTO struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
