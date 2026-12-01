package websockets

import (
	"chat-server/internals/db/models"
	"chat-server/internals/services"
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/google/uuid"
)

type presenceData struct {
	UserID       uuid.UUID  `json:"userId"`
	Online       bool       `json:"online"`
	LastActiveAt *time.Time `json:"lastActiveAt,omitempty"`
}

func (c *Client) sendPresence(peer uuid.UUID) {
	if c.database == nil || peer == uuid.Nil || peer == c.userID {
		return
	}
	low, high := c.userID, peer
	if low.String() > high.String() {
		low, high = high, low
	}
	ctx, cancel := context.WithTimeout(c.ctx, 2*time.Second)
	defer cancel()

	var user models.User
	result := c.database.WithContext(ctx).Select("last_active_at").
		Where("id = ? AND EXISTS (SELECT 1 FROM friends WHERE user_low_id = ? AND user_high_id = ? AND status = ?)", peer, low, high, services.StatusAccepted).
		Find(&user)
	c.hub.roomAction <- func() {
		if !c.hub.clients[c] {
			return
		}
		if result.Error != nil || result.RowsAffected == 0 {
			payload, _ := json.Marshal(WSEvent{Event: "presence.unavailable", Data: map[string]uuid.UUID{"userId": peer}})
			c.hub.sendToClient(c, payload)
			return
		}
		c.hub.publishPresence(c, peer, user.LastActiveAt)
	}
}

func (h *Hub) publishPresence(client *Client, peer uuid.UUID, lastActiveAt *time.Time) {
	data := presenceData{UserID: peer, Online: len(h.users[peer]) > 0}
	if !data.Online {
		data.LastActiveAt = lastActiveAt
	}
	payload, _ := json.Marshal(WSEvent{Event: "presence.updated", Data: data})
	h.sendToClient(client, payload)
}

func (c *Client) recordLastActive() {
	if c.database == nil {
		return
	}
	now := time.Now().UTC()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err := c.database.WithContext(ctx).Model(&models.User{}).
		Where("id = ? AND (last_active_at IS NULL OR last_active_at < ?)", c.userID, now).
		UpdateColumn("last_active_at", now).Error
	if err != nil {
		log.Printf("recording last active: %v", err)
	}
}
