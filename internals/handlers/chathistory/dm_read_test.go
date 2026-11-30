package chathistory

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"chat-server/internals/config"
	"chat-server/internals/middleware"
	"chat-server/internals/utils"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type testDMReadStore struct{ reader, peer, through uuid.UUID }

func (s *testDMReadStore) AdvanceDMRead(_ context.Context, reader, peer, through uuid.UUID) ([]uuid.UUID, error) {
	s.reader, s.peer, s.through = reader, peer, through
	return []uuid.UUID{through}, nil
}

func TestDMReadMarkerUsesAuthenticatedReaderAndRoutedPeer(t *testing.T) {
	old := config.Cfg.Secret.TOKEN
	config.Cfg.Secret.TOKEN = "dm-read-marker-test"
	t.Cleanup(func() { config.Cfg.Secret.TOKEN = old })

	reader, peer, message := uuid.New(), uuid.New(), uuid.New()
	token, err := utils.GenerateAccessToken(reader, "reader")
	if err != nil {
		t.Fatal(err)
	}
	store := &testDMReadStore{}
	router := chi.NewRouter()
	router.Use(middleware.AuthMiddleware)
	var recipient uuid.UUID
	var readIDs []uuid.UUID
	router.Put("/api/chats/dm/{userId}/read", UpdateDMReadMarker(store, func(sender uuid.UUID, ids []uuid.UUID) {
		recipient, readIDs = sender, ids
	}))
	route := "/api/chats/dm/" + peer.String() + "/read"
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPut, route, strings.NewReader("{}")))
	if w.Code != http.StatusUnauthorized || store.reader != uuid.Nil {
		t.Fatalf("unauthorized request reached the repository: %d", w.Code)
	}

	req := httptest.NewRequest(http.MethodPut, route, strings.NewReader(`{"messageId":"`+message.String()+`","readerId":"`+uuid.NewString()+`"}`))
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusNoContent || store.reader != reader || store.peer != peer || store.through != message {
		t.Fatalf("incorrect DM read request: HTTP %d", w.Code)
	}
	if recipient != peer || len(readIDs) != 1 || readIDs[0] != message {
		t.Fatal("persisted read was not published to the peer")
	}
}
