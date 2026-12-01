package messages

import (
	"chat-server/internals/config"
	"chat-server/internals/db/models"
	"chat-server/internals/middleware"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type messageActions struct {
	Reply             bool `json:"reply"`
	Edit              bool `json:"edit"`
	Copy              bool `json:"copy"`
	DeleteForMe       bool `json:"deleteForMe"`
	DeleteForEveryone bool `json:"deleteForEveryone"`
	RequestRemoval    bool `json:"requestRemoval"`
}

func availableMessageActions(message models.Message, user uuid.UUID) messageActions {
	if message.DeletedAt != nil {
		return messageActions{DeleteForMe: true}
	}
	hasText := message.Content != nil && strings.TrimSpace(*message.Content) != ""
	mine := message.SenderID == user
	return messageActions{
		Reply:             true,
		Edit:              canReviseMessage(message, user),
		Copy:              hasText,
		DeleteForMe:       true,
		DeleteForEveryone: mine,
	}
}

func visibleMessage(db *gorm.DB, id, user uuid.UUID) *gorm.DB {
	return db.Where(`messages.id = ? AND
		((receiver_id IS NOT NULL AND (sender_id = ? OR receiver_id = ?)) OR
		  (receiver_id IS NULL AND EXISTS (
		    SELECT 1 FROM channel_members WHERE channel_id = messages.channel_id AND user_id = ?
		  ))) AND
		NOT EXISTS (SELECT 1 FROM message_user_deletions WHERE message_id = messages.id AND user_id = ?)`,
		id, user, user, user, user)
}

func Actions(db *gorm.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !config.MessageActionsEnabled() {
			http.NotFound(w, r)
			return
		}
		user, err := middleware.GetUserIDFromContext(r.Context())
		if err != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		id, err := uuid.Parse(chi.URLParam(r, "messageID"))
		if err != nil {
			http.Error(w, "invalid message", http.StatusBadRequest)
			return
		}
		var message models.Message
		err = visibleMessage(db.WithContext(r.Context()), id, user).
			Select("sender_id", "channel_id", "content", "object_key", "mime_type", "file_name", "deleted_at").First(&message).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, "could not load message actions", http.StatusInternalServerError)
			return
		}
		actions := availableMessageActions(message, user)
		if message.ChannelID != nil && message.SenderID != user && message.DeletedAt == nil {
			var count int64
			if err := removalRequestTarget(db.WithContext(r.Context()).Model(&models.Message{}), id, user).Count(&count).Error; err != nil {
				http.Error(w, "could not load message actions", http.StatusInternalServerError)
				return
			}
			actions.RequestRemoval = count > 0
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "private, no-store")
		_ = json.NewEncoder(w).Encode(actions)
	}
}
