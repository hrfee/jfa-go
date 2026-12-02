package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/timshannon/badgerhold/v4"
	"gopkg.in/ini.v1"
)

func TestTelegramVerifiedInviteDuplicateUser(t *testing.T) {
	opts := badgerhold.DefaultOptions
	opts.InMemory = true
	opts.Logger = nil
	db, err := badgerhold.Open(opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})

	const inviteCode, pin = "test-invite", "test-pin"
	token := TelegramVerifiedToken{ChatID: 1, Username: "linked-user"}
	if err := db.Insert(inviteCode, Invite{Code: inviteCode}); err != nil {
		t.Fatal(err)
	}
	if err := db.Insert("jellyfin-user", TelegramUser{TelegramVerifiedToken: token}); err != nil {
		t.Fatal(err)
	}

	config := &Config{File: ini.Empty()}
	config.Section("telegram").Key("require_unique").SetValue("true")
	app := &appContext{config: config, storage: &Storage{db: db}}
	app.telegram = &TelegramDaemon{
		app:            app,
		verifiedTokens: map[string]TelegramVerifiedToken{pin: token},
	}
	router := gin.New()
	router.GET("/invite/:invCode/telegram/verified/:pin", app.TelegramVerifiedInvite)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, "/invite/"+inviteCode+"/telegram/verified/"+pin, nil))

	if resp.Code != http.StatusBadRequest {
		t.Errorf("expected HTTP %d for duplicate Telegram user, got %d", http.StatusBadRequest, resp.Code)
	}
	if _, ok := app.telegram.TokenVerified(pin); ok {
		t.Error("rejected PIN is still verified")
	}
}
