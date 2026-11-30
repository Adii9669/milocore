package channels

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"chat-server/internals/config"
	"chat-server/internals/middleware"
	"chat-server/internals/services"
	"chat-server/internals/transport/dto"
	"chat-server/internals/utils"

	"github.com/google/uuid"
)

type unavailableChannelService struct {
	services.ChannelService
}

func (unavailableChannelService) GetChannels(context.Context, uuid.UUID) ([]dto.ChannelResponse, error) {
	return nil, errors.New("database unavailable")
}

func TestGetChannelsServiceFailureIsNotAnAuthFailure(t *testing.T) {
	old := config.Cfg.Secret.TOKEN
	config.Cfg.Secret.TOKEN = "test-channel-list-token"
	t.Cleanup(func() { config.Cfg.Secret.TOKEN = old })

	token, err := utils.GenerateAccessToken(uuid.New(), "member")
	if err != nil {
		t.Fatal(err)
	}
	handler := middleware.AuthMiddleware(http.HandlerFunc(NewChannelHandler(unavailableChannelService{}, nil).GetChannels))
	req := httptest.NewRequest(http.MethodGet, "/api/channels/", nil)
	req.AddCookie(&http.Cookie{Name: "access_token", Value: token})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)

	if response.Code != http.StatusServiceUnavailable || response.Header().Get("X-Token-Expired") != "" {
		t.Fatalf("expected a service failure, got HTTP %d with headers %v", response.Code, response.Header())
	}
}
