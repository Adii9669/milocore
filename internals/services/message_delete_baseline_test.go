package services

import (
	"chat-server/internals/db/models"
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

type deleteBaselineRepo struct {
	MockDeletionMessageRepo
	hiddenBy uuid.UUID
	removed  bool
}

func (r *deleteBaselineRepo) HideMessageForUser(_ context.Context, _, user uuid.UUID) error {
	r.hiddenBy = user
	return nil
}

func (r *deleteBaselineRepo) DeleteMessage(context.Context, uuid.UUID) error {
	r.removed = true
	return nil
}

func TestExistingMessageDeletionScopes(t *testing.T) {
	sender, peer, outsider, channel := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	for _, tc := range []struct {
		name      string
		channel   bool
		member    bool
		requester uuid.UUID
		scope     string
		hide      bool
		remove    bool
	}{
		{"DM recipient can hide", false, false, peer, "me", true, false},
		{"DM recipient cannot remove", false, false, peer, "everyone", false, false},
		{"DM outsider cannot hide", false, false, outsider, "me", false, false},
		{"sender can remove an old DM", false, false, sender, "everyone", false, true},
		{"group member can hide", true, true, peer, "me", true, false},
		{"group member cannot remove another sender's message", true, true, peer, "everyone", false, false},
		{"group sender can remove an old message", true, true, sender, "everyone", false, true},
		{"former member cannot remove", true, false, sender, "everyone", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id := uuid.New()
			message := &models.Message{
				ID: id, SenderID: sender, CreatedAt: time.Now().Add(-30 * 24 * time.Hour),
			}
			if tc.channel {
				message.ChannelID = &channel
			} else {
				message.ReceiverID = &peer
			}
			repo := &deleteBaselineRepo{}
			repo.FindMessageByIDFn = func(context.Context, uuid.UUID) (*models.Message, error) { return message, nil }
			service := NewMessageService(repo, nil, attachmentChannelRepoStub{member: tc.member})
			event, _, err := service.DeleteMessage(context.Background(), tc.requester, id, tc.scope)
			if (err == nil) != (tc.hide || tc.remove) ||
				(repo.hiddenBy == tc.requester) != tc.hide || repo.removed != tc.remove ||
				(event.MessageID == id) != tc.remove {
				t.Fatalf("unexpected result: err=%v hiddenBy=%s removed=%t event=%+v", err, repo.hiddenBy, repo.removed, event)
			}
		})
	}
}

type tombstoneRepo struct {
	deleteBaselineRepo
	message *models.Message
}

func (r *tombstoneRepo) HideMessageOnce(_ context.Context, _, user uuid.UUID) (bool, error) {
	first := r.hiddenBy != user
	r.hiddenBy = user
	return first, nil
}

func (r *tombstoneRepo) RemoveMessageContent(_ context.Context, _ uuid.UUID) (*models.Message, *string, bool, error) {
	now := time.Now()
	r.message.DeletedAt = &now
	return r.message, nil, true, nil
}

func TestFlaggedMessageDeletionIsIdempotentAndSenderOnly(t *testing.T) {
	t.Setenv("FEATURE_MESSAGE_ACTIONS", "true")
	ctx := context.Background()
	sender, owner, channel, id := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	repo := &tombstoneRepo{message: &models.Message{ID: id, SenderID: sender, ChannelID: &channel}}
	repo.FindMessageByIDFn = func(context.Context, uuid.UUID) (*models.Message, error) { return repo.message, nil }
	service := NewMessageService(repo, nil, attachmentChannelRepoStub{member: true})

	if _, _, err := service.DeleteMessage(ctx, owner, id, "everyone"); err == nil || repo.message.DeletedAt != nil {
		t.Fatal("another group member must not be able to remove the author's message")
	}
	hidden, _, err := service.DeleteMessage(ctx, owner, id, "me")
	if err != nil || hidden.HiddenFor == nil || *hidden.HiddenFor != owner {
		t.Fatalf("expected private hide, got %+v, %v", hidden, err)
	}
	repeatHide, _, err := service.DeleteMessage(ctx, owner, id, "me")
	if err != nil || repeatHide.MessageID != uuid.Nil {
		t.Fatalf("repeated hide must succeed without any event, got %+v, %v", repeatHide, err)
	}
	deleted, _, err := service.DeleteMessage(ctx, sender, id, "everyone")
	if err != nil || deleted.HiddenFor != nil || deleted.DeletedAt == nil || deleted.Repeated || repo.removed {
		t.Fatalf("expected a tombstone, got %+v, %v", deleted, err)
	}
	repeated, _, err := service.DeleteMessage(ctx, sender, id, "everyone")
	if err != nil || !repeated.Repeated || repeated.DeletedAt != deleted.DeletedAt {
		t.Fatalf("repeated delete must return the same tombstone, got %+v, %v", repeated, err)
	}
}
