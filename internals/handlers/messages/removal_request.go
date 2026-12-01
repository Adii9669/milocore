package messages

import (
	"chat-server/internals/config"
	"chat-server/internals/db/models"
	"chat-server/internals/middleware"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func removalRequestTarget(db *gorm.DB, id, owner uuid.UUID) *gorm.DB {
	return visibleMessage(db, id, owner).Where(`sender_id <> ? AND receiver_id IS NULL AND deleted_at IS NULL AND
		EXISTS (SELECT 1 FROM channels WHERE channels.id = messages.channel_id AND owner_id = ?) AND
		EXISTS (SELECT 1 FROM channel_members WHERE channel_id = messages.channel_id AND user_id = messages.sender_id)`, owner, owner)
}

func RequestRemoval(db *gorm.DB, publish func(uuid.UUID, uuid.UUID, uuid.UUID)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !config.MessageActionsEnabled() {
			http.NotFound(w, r)
			return
		}
		owner, err := middleware.GetUserIDFromContext(r.Context())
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
		var changed bool
		err = db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			if err := removalRequestTarget(tx, id, owner).Clauses(clause.Locking{Strength: "UPDATE"}).First(&message).Error; err != nil {
				return err
			}
			if message.RemovalRequestedAt != nil {
				return nil
			}
			if err := tx.Model(&message).UpdateColumn("removal_requested_at", gorm.Expr("clock_timestamp()")).Error; err != nil {
				return err
			}
			changed = true
			return nil
		})
		if errors.Is(err, gorm.ErrRecordNotFound) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, "could not request removal", http.StatusInternalServerError)
			return
		}
		if changed && publish != nil {
			publish(message.ID, *message.ChannelID, message.SenderID)
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
