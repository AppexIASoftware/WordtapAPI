package push

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestFCMClientSendIncludesAndroidNotificationIconAndChannel(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}

	var capturedBody map[string]any
	client := &FCMClient{
		projectID:   "wordtap-test",
		clientEmail: "bot@wordtap-test.iam.gserviceaccount.com",
		privateKey:  key,
		accessToken: "test-access-token",
		tokenExpiry: time.Now().Add(time.Hour),
		httpClient: &http.Client{
			Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				raw, _ := io.ReadAll(req.Body)
				if err := json.Unmarshal(raw, &capturedBody); err != nil {
					t.Fatalf("unmarshal payload: %v", err)
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Body:       io.NopCloser(strings.NewReader(`{"name":"projects/wordtap-test/messages/1"}`)),
					Header:     make(http.Header),
				}, nil
			}),
		},
	}

	err = client.Send(context.Background(), "fcm-token-1", "Refuerzo", "Practica ahora", map[string]string{
		"action_url": "/daily-review?archetype=speed&items=cb-1",
	})
	if err != nil {
		t.Fatalf("Send failed: %v", err)
	}

	msg, _ := capturedBody["message"].(map[string]any)
	androidCfg, _ := msg["android"].(map[string]any)
	androidNotif, _ := androidCfg["notification"].(map[string]any)
	if androidNotif["icon"] != "ic_stat_wordtap" {
		t.Fatalf("expected android icon ic_stat_wordtap, got %#v", androidNotif["icon"])
	}
	if androidNotif["channel_id"] != "wordtap_daily_word" {
		t.Fatalf("expected channel_id wordtap_daily_word, got %#v", androidNotif["channel_id"])
	}
	if androidNotif["color"] != "#00A86B" {
		t.Fatalf("expected color #00A86B, got %#v", androidNotif["color"])
	}
	dataMap, _ := msg["data"].(map[string]any)
	if dataMap["action_url"] != "/daily-review?archetype=speed&items=cb-1" {
		t.Fatalf("unexpected data payload: %#v", dataMap)
	}
}
