package messages

import (
	"chat-server/internals/config"
	"chat-server/internals/middleware"
	"chat-server/internals/utils"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestEditVersionComparesExactInstants(t *testing.T) {
	first := time.Date(2020, 1, 1, 10, 0, 0, 112000, time.UTC)
	sameOffset := first.In(time.FixedZone("east", 3600))
	later := first.Add(time.Microsecond)
	if !sameEditVersion(nil, nil) || !sameEditVersion(&first, &sameOffset) ||
		sameEditVersion(&first, &later) || sameEditVersion(nil, &first) {
		t.Fatal("edit versions must match the last saved instant")
	}
}

func TestVersionedEditRejectsInvalidRequestBeforeDatabase(t *testing.T) {
	old := config.Cfg.Secret.TOKEN
	config.Cfg.Secret.TOKEN = "revision-edit-test"
	t.Cleanup(func() { config.Cfg.Secret.TOKEN = old })
	token, err := utils.GenerateAccessToken(uuid.New(), "caller")
	if err != nil {
		t.Fatal(err)
	}
	router := chi.NewRouter()
	router.Use(middleware.AuthMiddleware)
	router.Patch("/messages/{messageID}", VersionedEdit(nil, nil))
	send := func(content string) int {
		r := httptest.NewRequest(http.MethodPatch, "/messages/"+uuid.NewString(), strings.NewReader(content))
		r.AddCookie(&http.Cookie{Name: "access_token", Value: token})
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w.Code
	}
	t.Setenv("FEATURE_MESSAGE_ACTIONS", "false")
	if got := send(`{"content":"Allowed","expectedEditedAt":null}`); got != http.StatusNotFound {
		t.Fatalf("disabled endpoint returned %d", got)
	}
	t.Setenv("FEATURE_MESSAGE_ACTIONS", "true")
	for _, payload := range []string{
		`{"content":"Missing version"}`,
		`{"content":null,"expectedEditedAt":null}`,
		`{"content":"Bad version","expectedEditedAt":"tomorrow"}`,
		`{"content":"onechat-poll-v1\n{}","expectedEditedAt":null}`,
		`{"content":"Trailing JSON","expectedEditedAt":null}{}`,
	} {
		if got := send(payload); got != http.StatusBadRequest {
			t.Errorf("payload %s returned %d", payload, got)
		}
	}
}
