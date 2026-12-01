package messages

import (
	"chat-server/internals/db/models"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestActionMenuRequiresFlagAndSession(t *testing.T) {
	handler := Actions(nil)
	request := httptest.NewRequest(http.MethodGet, "/messages/example/actions", nil)
	for _, tt := range []struct {
		flag string
		want int
	}{
		{"false", http.StatusNotFound},
		{"true", http.StatusUnauthorized},
	} {
		t.Setenv("FEATURE_MESSAGE_ACTIONS", tt.flag)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != tt.want {
			t.Errorf("flag %s returned %d, want %d", tt.flag, response.Code, tt.want)
		}
	}
}

func TestMessageActionMenuUsesSenderAndMessageType(t *testing.T) {
	sender, other := uuid.New(), uuid.New()
	text, poll, object, audio := "Hello", chatPollPrefix+"{}", "object-key", "audio/aac"
	for _, tt := range []struct {
		name    string
		viewer  uuid.UUID
		content *string
		object  *string
		mime    *string
		edit    bool
		copy    bool
	}{
		{"old outgoing text", sender, &text, nil, nil, true, true},
		{"incoming text", other, &text, nil, nil, false, true},
		{"attachment caption", sender, &text, &object, nil, true, true},
		{"attachment without caption", sender, nil, &object, nil, true, false},
		{"poll", sender, &poll, nil, nil, false, true},
		{"voice caption", sender, &text, &object, &audio, false, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			message := models.Message{SenderID: sender, Content: tt.content, ObjectKey: tt.object, MimeType: tt.mime, CreatedAt: time.Now().AddDate(-1, 0, 0)}
			want := messageActions{Reply: true, Edit: tt.edit, Copy: tt.copy, DeleteForMe: true, DeleteForEveryone: tt.viewer == sender}
			if got := availableMessageActions(message, tt.viewer); got != want {
				t.Fatalf("got %+v, want %+v", got, want)
			}
		})
	}
}
