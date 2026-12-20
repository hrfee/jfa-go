package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hrfee/mediabrowser"
)

// countingClient is an EmailClient that counts the emails it's given, and fails to send them if err is set.
type countingClient struct {
	count int
	err   error
}

func (c *countingClient) Send(fromName, fromAddr string, message *Message, address ...string) error {
	c.count++
	return c.err
}

// Tests that a reset is only sent once, however many write events there are for its file.
func TestValidatePWR(t *testing.T) {
	e := testDummyEmailerInit(t)
	defer dbClose(e)
	client := &countingClient{}
	e.sender = client

	oldEmailEnabled := emailEnabled
	emailEnabled = true
	defer func() { emailEnabled = oldEmailEnabled }()

	userID := "0123456789abcdef0123456789abcdef"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/users" {
			w.Write([]byte(`[{"Name": "user", "Id": "` + userID + `"}]`))
			return
		}
		w.Write([]byte(`{}`))
	}))
	defer server.Close()

	app := &appContext{LoggerSet: e.LoggerSet, config: e.config, storage: e.storage, email: e}
	var err error
	app.jf.MediaBrowser, err = mediabrowser.NewServer(mediabrowser.JellyfinServer, server.URL, "", "", "", "", func() {}, 30)
	if err != nil {
		t.Fatalf("failed to create client: %v", err)
	}
	app.storage.SetEmailsKey(userID, EmailAddress{Addr: "user@addr", Contact: true})
	defer app.storage.DeleteEmailsKey(userID)

	fname := filepath.Join(t.TempDir(), "passwordreset-test.json")
	writeReset := func(pin string) {
		data, err := json.Marshal(PasswordReset{Pin: pin, Username: "user", Expiry: time.Now().Add(30 * time.Minute)})
		if err == nil {
			err = os.WriteFile(fname, data, 0600)
		}
		if err != nil {
			t.Fatalf("failed to write reset: %v", err)
		}
	}
	sent := map[string]string{}
	expect := func(count int, when string) {
		t.Helper()
		validatePWR(app, fname, sent)
		if client.count != count {
			t.Fatalf("%s: %d emails sent, expected %d", when, client.count, count)
		}
	}

	if err := os.WriteFile(fname, []byte{}, 0600); err != nil {
		t.Fatalf("failed to write reset: %v", err)
	}
	expect(0, "file truncated but not yet written")
	writeReset("PIN-1")
	expect(1, "first event")
	expect(1, "second event for the same reset")
	writeReset("PIN-2")
	expect(2, "new reset in the same file")

	client.err = errors.New("failed")
	writeReset("PIN-3")
	expect(3, "failed send")
	client.err = nil
	expect(4, "second event after a failed send")
	expect(4, "third event after a successful send")
}
