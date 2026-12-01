package files

import (
	"chat-server/internals/config"
	"chat-server/internals/db/models"
	"chat-server/internals/middleware"
	"chat-server/internals/services"
	"chat-server/internals/utils"
	"chat-server/storage"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestIsPreviewableImage(t *testing.T) {
	for _, mimeType := range []string{"image/jpeg", "image/png", "image/gif", "image/webp", "image/avif", "image/bmp"} {
		if !isPreviewableImage(mimeType) {
			t.Errorf("expected %s to be previewable", mimeType)
		}
	}
	for _, mimeType := range []string{"image/svg+xml", "application/pdf", "text/html", "application/octet-stream"} {
		if isPreviewableImage(mimeType) {
			t.Errorf("expected %s to be download-only", mimeType)
		}
	}
}

type downloadTestMessages struct {
	services.MessageService
	account    uuid.UUID
	attachment *models.Message
}

func (m downloadTestMessages) GetAttachment(_ context.Context, account, id uuid.UUID) (*models.Message, error) {
	if account != m.account || id != m.attachment.ID {
		return nil, errors.New("attachment not found")
	}
	return m.attachment, nil
}

type downloadTestStorage struct {
	storage.FileStorage
	key string
}

func (s *downloadTestStorage) Open(_ context.Context, key string) (io.ReadCloser, int64, error) {
	s.key = key
	return io.NopCloser(strings.NewReader("audio bytes")), 11, nil
}

func TestStreamAttachmentRequiresAccessAndReturnsBytes(t *testing.T) {
	old := config.Cfg.Secret.TOKEN
	config.Cfg.Secret.TOKEN = "stream-attachment-test"
	t.Cleanup(func() { config.Cfg.Secret.TOKEN = old })
	owner := uuid.New()
	key, filename := "private/object", "Voice message.m4a"
	attachment := &models.Message{ID: uuid.New(), ObjectKey: &key, FileName: &filename}
	store := &downloadTestStorage{}
	router := chi.NewRouter()
	router.Use(middleware.AuthMiddleware)
	router.Get("/files/{messageID}/download", NewFileHandler(store, downloadTestMessages{
		account: owner, attachment: attachment,
	}, nil).Download)
	request := func(account uuid.UUID) *httptest.ResponseRecorder {
		t.Helper()
		token, err := utils.GenerateAccessToken(account, "caller")
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodGet, "/files/"+attachment.ID.String()+"/download?stream=1", nil)
		r.AddCookie(&http.Cookie{Name: "access_token", Value: token})
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w
	}
	if w := request(uuid.New()); w.Code != http.StatusNotFound || store.key != "" {
		t.Fatalf("unauthorized download reached storage, status %d", w.Code)
	}
	w := request(owner)
	if w.Code != http.StatusOK || w.Body.String() != "audio bytes" || store.key != key ||
		w.Header().Get("Content-Length") != "11" || w.Header().Get("Location") != "" {
		t.Fatalf("unexpected streamed attachment response: %d %v %q", w.Code, w.Header(), w.Body.String())
	}
}
