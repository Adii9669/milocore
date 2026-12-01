package messages

import (
	"chat-server/internals/db/models"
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

const chatPollPrefix = "onechat-poll-v1\n"

type chatPoll struct {
	Question string   `json:"question"`
	Options  []string `json:"options"`
	Hours    int      `json:"hours"`
	Multiple bool     `json:"multiple"`
}

func parseChatPoll(content string) (chatPoll, bool) {
	var poll chatPoll
	data, ok := strings.CutPrefix(content, chatPollPrefix)
	if !ok || json.Unmarshal([]byte(data), &poll) != nil || strings.TrimSpace(poll.Question) == "" ||
		len(poll.Options) < 2 || len(poll.Options) > 10 {
		return poll, false
	}
	switch poll.Hours {
	case 1, 4, 24, 72, 168:
	default:
		return poll, false
	}
	for i, option := range poll.Options {
		if strings.TrimSpace(option) == "" {
			return poll, false
		}
		for _, previous := range poll.Options[:i] {
			if strings.EqualFold(strings.TrimSpace(option), strings.TrimSpace(previous)) {
				return poll, false
			}
		}
	}
	return poll, true
}

func (p chatPoll) validVote(choices []int) bool {
	if len(choices) > len(p.Options) || (!p.Multiple && len(choices) > 1) {
		return false
	}
	seen := make(map[int]bool)
	for _, choice := range choices {
		if choice < 0 || choice >= len(p.Options) || seen[choice] {
			return false
		}
		seen[choice] = true
	}
	return true
}

func ChatPoll(db *gorm.DB) http.HandlerFunc {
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
		voting := r.Method == http.MethodPut
		var input struct{ Choices []int }
		if voting {
			decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
			if decoder.Decode(&input) != nil || input.Choices == nil || !errors.Is(decoder.Decode(new(json.RawMessage)), io.EOF) {
				http.Error(w, "invalid vote", http.StatusBadRequest)
				return
			}
		}
		var result struct {
			Counts   []int `json:"counts"`
			Selected []int `json:"selected"`
			Closed   bool  `json:"closed"`
		}
		status := http.StatusInternalServerError
		err = db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			query := tx.Where(`id = ? AND
				((receiver_id IS NOT NULL AND (sender_id = ? OR receiver_id = ?)) OR
				EXISTS (SELECT 1 FROM channel_members WHERE channel_id = messages.channel_id AND user_id = ?)) AND
				NOT EXISTS (SELECT 1 FROM message_user_deletions WHERE message_id = messages.id AND user_id = ?)`, id, user, user, user, user)
			if voting {
				query = query.Clauses(clause.Locking{Strength: "UPDATE"})
			}
			var message models.Message
			if err := query.First(&message).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					status = http.StatusNotFound
				}
				return err
			}
			if message.Content == nil {
				status = http.StatusNotFound
				return errors.New("poll not found")
			}
			poll, valid := parseChatPoll(*message.Content)
			if !valid {
				status = http.StatusNotFound
				return errors.New("poll not found")
			}
			result.Closed = !time.Now().Before(message.CreatedAt.Add(time.Duration(poll.Hours) * time.Hour))
			if voting {
				if result.Closed {
					status = http.StatusConflict
					return errors.New("poll closed")
				}
				if !poll.validVote(input.Choices) {
					status = http.StatusBadRequest
					return errors.New("invalid choices")
				}
				vote := models.ChatPollVote{MessageID: id, UserID: user, Choices: input.Choices}
				if err := tx.Clauses(clause.OnConflict{
					Columns:   []clause.Column{{Name: "message_id"}, {Name: "user_id"}},
					DoUpdates: clause.AssignmentColumns([]string{"choices"}),
				}).Create(&vote).Error; err != nil {
					return err
				}
			}
			var votes []models.ChatPollVote
			if err := tx.Where("message_id = ?", id).Find(&votes).Error; err != nil {
				return err
			}
			result.Counts = make([]int, len(poll.Options))
			result.Selected = []int{}
			for _, vote := range votes {
				if poll.validVote(vote.Choices) {
					for _, option := range vote.Choices {
						result.Counts[option]++
					}
					if vote.UserID == user {
						result.Selected = vote.Choices
					}
				}
			}
			return nil
		})
		if err != nil {
			http.Error(w, http.StatusText(status), status)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
	}
}
