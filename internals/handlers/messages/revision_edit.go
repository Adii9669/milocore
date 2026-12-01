package messages

import (
	"chat-server/internals/config"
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

type editVersion struct {
	Content  string     `json:"content"`
	EditedAt *time.Time `json:"editedAt"`
}

func canReviseMessage(message models.Message, user uuid.UUID) bool {
	if message.DeletedAt != nil || message.SenderID != user || (message.Content != nil && strings.HasPrefix(*message.Content, chatPollPrefix)) {
		return false
	}
	if message.ObjectKey != nil {
		audio := message.MimeType != nil && strings.HasPrefix(strings.ToLower(*message.MimeType), "audio/")
		m4a := message.FileName != nil && strings.HasSuffix(strings.ToLower(*message.FileName), ".m4a")
		return !audio && !m4a
	}
	return message.Content != nil && strings.TrimSpace(*message.Content) != ""
}

func sameEditVersion(expected, actual *time.Time) bool {
	return expected == nil && actual == nil || expected != nil && actual != nil && expected.Equal(*actual)
}

func VersionedEdit(db *gorm.DB, publisher interface{ PublishMessage(events.MessageEvent) }) http.HandlerFunc {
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
		var input struct {
			Content          *string         `json:"content"`
			ExpectedEditedAt json.RawMessage `json:"expectedEditedAt"`
		}
		var expected *time.Time
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10))
		if decoder.Decode(&input) != nil || input.Content == nil || len(input.ExpectedEditedAt) == 0 ||
			json.Unmarshal(input.ExpectedEditedAt, &expected) != nil ||
			!errors.Is(decoder.Decode(new(json.RawMessage)), io.EOF) {
			http.Error(w, "invalid edit request", http.StatusBadRequest)
			return
		}
		content := strings.TrimSpace(*input.Content)
		if len(content) > 4096 || strings.HasPrefix(content, chatPollPrefix) {
			http.Error(w, "invalid message content", http.StatusBadRequest)
			return
		}

		var message models.Message
		var previous string
		status, changed := http.StatusOK, false
		err = db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			if err := visibleMessage(tx, id, user).Clauses(clause.Locking{Strength: "UPDATE"}).First(&message).Error; err != nil {
				return err
			}
			if !canReviseMessage(message, user) {
				return gorm.ErrRecordNotFound
			}
			if message.Content != nil {
				previous = *message.Content
			}
			if !sameEditVersion(expected, message.EditedAt) {
				status = http.StatusConflict
				return nil
			}
			if content == strings.TrimSpace(previous) {
				return nil
			}
			if content == "" && message.ObjectKey == nil {
				status = http.StatusBadRequest
				return nil
			}
			if err := tx.Model(&message).Clauses(clause.Returning{}).Updates(map[string]any{
				"content":   content,
				"edited_at": gorm.Expr("GREATEST(clock_timestamp(), edited_at + INTERVAL '1 microsecond')"),
			}).Error; err != nil {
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
			http.Error(w, "could not edit message", http.StatusInternalServerError)
			return
		}
		if status == http.StatusBadRequest {
			http.Error(w, "message cannot be empty", status)
			return
		}
		if status == http.StatusConflict {
			writeEditVersion(w, status, editVersion{Content: previous, EditedAt: message.EditedAt})
			return
		}
		if changed && publisher != nil {
			publisher.PublishMessage(events.MessageEvent{
				ID: message.ID, EventType: events.MessageEdited, Content: content, CreatedAt: message.CreatedAt,
				SenderID: user, ReceiverID: message.ReceiverID, ChannelID: message.ChannelID,
				EditedAt: message.EditedAt, ReplyToID: message.ReplyToID,
			})
		}
		if !changed {
			content = previous
		}
		writeEditVersion(w, status, editVersion{Content: content, EditedAt: message.EditedAt})
	}
}

func writeEditVersion(w http.ResponseWriter, status int, version editVersion) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(version)
}
