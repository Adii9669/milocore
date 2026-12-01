package messages

import (
	"chat-server/internals/db/models"
	"chat-server/internals/events"
	"chat-server/internals/middleware"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func Edit(db *gorm.DB, publisher interface{ PublishMessage(events.MessageEvent) }) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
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
		var input struct{ Content string }
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10))
		if decoder.Decode(&input) != nil || !errors.Is(decoder.Decode(new(json.RawMessage)), io.EOF) {
			http.Error(w, "invalid message", http.StatusBadRequest)
			return
		}
		content := strings.TrimSpace(input.Content)
		if content == "" || len(content) > 4096 || strings.HasPrefix(content, chatPollPrefix) {
			http.Error(w, "invalid message content", http.StatusBadRequest)
			return
		}
		var message models.Message
		result := visibleMessage(db.WithContext(r.Context()).Model(&message), id, user).Clauses(clause.Returning{}).
			Where("sender_id = ? AND deleted_at IS NULL AND object_key IS NULL AND content IS NOT NULL AND LEFT(content, ?) <> ?",
				user, len(chatPollPrefix), chatPollPrefix).
			Updates(map[string]any{"content": content, "edited_at": gorm.Expr("clock_timestamp()")})
		if result.Error != nil {
			http.Error(w, "could not edit message", http.StatusInternalServerError)
			return
		}
		if result.RowsAffected == 0 {
			http.Error(w, "editable message not found", http.StatusNotFound)
			return
		}
		if publisher != nil {
			publisher.PublishMessage(events.MessageEvent{
				ID: id, EventType: events.MessageEdited, Content: content, CreatedAt: message.CreatedAt,
				SenderID: user, ReceiverID: message.ReceiverID, ChannelID: message.ChannelID,
				EditedAt: message.EditedAt, ReplyToID: message.ReplyToID,
			})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(struct {
			ID       uuid.UUID  `json:"id"`
			Content  string     `json:"content"`
			EditedAt *time.Time `json:"editedAt"`
		}{id, content, message.EditedAt})
	}
}
