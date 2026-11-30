package chathistory

import (
	"context"
	"encoding/json"
	"log"
	"net/http"

	"chat-server/internals/middleware"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type DMReadStore interface {
	AdvanceDMRead(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) ([]uuid.UUID, error)
}

func (r SummaryRepository) AdvanceDMRead(ctx context.Context, reader, peer, through uuid.UUID) ([]uuid.UUID, error) {
	// shortcut: only the newest 50 changes get live receipts, use a batched event if older receipts also need live updates.
	var changed []struct{ ID uuid.UUID }
	err := r.DB.WithContext(ctx).Raw(`
WITH updated AS (
	UPDATE messages AS m
	SET read = true, delivered = true
	FROM messages AS marker
	WHERE marker.id = ? AND marker.sender_id = ? AND marker.receiver_id = ? AND marker.channel_id IS NULL
	  AND m.sender_id = marker.sender_id AND m.receiver_id = marker.receiver_id AND m.channel_id IS NULL
	  AND m.read = false AND (m.created_at, m.id) <= (marker.created_at, marker.id)
	  AND NOT EXISTS (
		SELECT 1 FROM message_user_deletions d WHERE d.message_id = m.id AND d.user_id = marker.receiver_id
	  )
	RETURNING m.id, m.created_at
)
SELECT id FROM updated ORDER BY created_at DESC, id DESC LIMIT 50
`, through, peer, reader).Scan(&changed).Error
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(changed))
	for _, row := range changed {
		ids = append(ids, row.ID)
	}
	return ids, nil
}

func UpdateDMReadMarker(store DMReadStore, publish func(uuid.UUID, []uuid.UUID)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		reader, err := middleware.GetUserIDFromContext(r.Context())
		if err != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		peer, err := uuid.Parse(chi.URLParam(r, "userId"))
		var input struct {
			MessageID uuid.UUID `json:"messageId"`
		}
		if err != nil || peer == uuid.Nil ||
			json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&input) != nil || input.MessageID == uuid.Nil {
			http.Error(w, "invalid user or message ID", http.StatusBadRequest)
			return
		}
		changed, err := store.AdvanceDMRead(r.Context(), reader, peer, input.MessageID)
		if err != nil {
			log.Printf("Update DM reads: %v", err)
			http.Error(w, "could not update direct message reads", http.StatusServiceUnavailable)
			return
		}
		if len(changed) != 0 && publish != nil {
			publish(peer, changed)
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
