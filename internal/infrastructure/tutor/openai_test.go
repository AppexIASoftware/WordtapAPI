package tutor

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	commands "github.com/AppexIASoftware/WordtapAPI/internal/application/features/tutor/commands"
)

func TestOpenAISendsBoundedStructuredRequestAndParsesReply(t *testing.T) {
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer fixture-key" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		var body struct {
			Model               string                           `json:"model"`
			Store               *bool                            `json:"store"`
			MaxCompletionTokens int                              `json:"max_completion_tokens"`
			Messages            []struct{ Role, Content string } `json:"messages"`
			ResponseFormat      struct{ Type string }            `json:"response_format"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode upstream request: %v", err)
		}
		if body.Model != "gpt-4.1-mini" || body.MaxCompletionTokens != 360 || body.Store == nil || *body.Store || body.ResponseFormat.Type != "json_schema" {
			t.Errorf("unexpected upstream limits: %+v", body)
		}
		if len(body.Messages) != 2 || body.Messages[0].Role != "system" || body.Messages[1].Role != "user" || !strings.Contains(body.Messages[1].Content, "a job interview") {
			t.Errorf("unexpected provider messages: %+v", body.Messages)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{
				"finish_reason": "stop", "message": map[string]string{"content": `{"message":"Tell me about your experience.","correction":"","response_lang":"en","session_memory":"Goal: interview prep"}`},
			}},
			"usage": map[string]any{"prompt_tokens": 110, "completion_tokens": 35, "total_tokens": 145},
		})
	}))
	defer remote.Close()

	client := NewOpenAI("fixture-key", "gpt-4.1-mini")
	client.endpoint = remote.URL + "/v1/chat/completions"
	reply, err := client.Reply(context.Background(), commands.Turn{Topic: "a job interview", Level: "beginner", Message: "Hello"})
	if err != nil || reply.Message != "Tell me about your experience." || reply.Correction != "" || reply.ResponseLang != commands.LangEnglish || reply.SessionMemory != "Goal: interview prep" {
		t.Fatalf("reply=%+v, err=%v", reply, err)
	}
}
