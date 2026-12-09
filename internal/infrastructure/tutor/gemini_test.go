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

func TestGeminiSendsBoundedStructuredRequestAndParsesReply(t *testing.T) {
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1beta/models/gemini-3.5-flash-lite:generateContent" ||
			r.URL.RawQuery != "" || r.Header.Get("x-goog-api-key") != "fixture-gemini-key" {
			t.Errorf("unexpected request: %s %s?%s", r.Method, r.URL.Path, r.URL.RawQuery)
		}
		var body struct {
			SystemInstruction struct {
				Parts []struct{ Text string } `json:"parts"`
			} `json:"systemInstruction"`
			Contents []struct {
				Role  string                  `json:"role"`
				Parts []struct{ Text string } `json:"parts"`
			} `json:"contents"`
			GenerationConfig struct {
				MaxOutputTokens  int    `json:"maxOutputTokens"`
				ResponseMimeType string `json:"responseMimeType"`
				ThinkingConfig   *struct {
					ThinkingBudget int `json:"thinkingBudget"`
				} `json:"thinkingConfig"`
				ResponseSchema struct {
					Type     string   `json:"type"`
					Required []string `json:"required"`
				} `json:"responseSchema"`
			} `json:"generationConfig"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode upstream request: %v", err)
		}
		cfg := body.GenerationConfig
		if cfg.MaxOutputTokens != 360 || cfg.ResponseMimeType != "application/json" ||
			cfg.ResponseSchema.Type != "OBJECT" || cfg.ThinkingConfig != nil {
			t.Errorf("unexpected generationConfig: %+v", cfg)
		}
		if len(body.SystemInstruction.Parts) != 1 || len(body.Contents) != 1 ||
			body.Contents[0].Role != "user" || !strings.Contains(body.Contents[0].Parts[0].Text, "a job interview") ||
			!strings.Contains(body.Contents[0].Parts[0].Text, `"first_name":"Ana"`) {
			t.Errorf("unexpected prompt payload: %+v", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"candidates": []any{map[string]any{
				"finishReason": "STOP",
				"content": map[string]any{
					"parts": []any{map[string]any{
						"text": `{"message":"Tell me about your last job.","correction":"Usa past simple para trabajos previos.","response_lang":"es","session_memory":"Goal: interview practice."}`,
					}},
				},
			}},
			"usageMetadata": map[string]any{
				"promptTokenCount":     120,
				"candidatesTokenCount": 45,
				"totalTokenCount":      165,
			},
		})
	}))
	defer remote.Close()

	client := NewGemini("fixture-gemini-key", "")
	client.endpointBase = remote.URL + "/v1beta/models/"
	reply, err := client.Reply(context.Background(), commands.Turn{
		Topic:   "a job interview",
		Level:   "beginner",
		Message: "Hello",
		Learner: &commands.LearnerContext{FirstName: "Ana", LessonsDone: 3},
	})
	if err != nil || reply.Message != "Tell me about your last job." || reply.Correction != "Usa past simple para trabajos previos." || reply.ResponseLang != commands.LangSpanish || reply.SessionMemory != "Goal: interview practice." {
		t.Fatalf("reply=%+v, err=%v", reply, err)
	}
}

func TestGeminiRejectsTruncatedOrErrorResponse(t *testing.T) {
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"candidates": []any{map[string]any{
				"finishReason": "MAX_TOKENS",
				"content":      map[string]any{"parts": []any{}},
			}},
		})
	}))
	defer remote.Close()

	client := NewGemini("fixture-gemini-key", "gemini-2.5-flash")
	client.endpointBase = remote.URL + "/v1beta/models/"
	if _, err := client.Reply(context.Background(), commands.Turn{Level: "beginner", Message: "Hi"}); err == nil {
		t.Fatal("expected error for MAX_TOKENS response")
	}
}

func TestGeminiSanitizesInvalidModelName(t *testing.T) {
	client := NewGemini("key", "gemini-2.5-flash/../../evil")
	if client.Model() != DefaultGeminiModel {
		t.Fatalf("expected sanitized model %q, got %q", DefaultGeminiModel, client.Model())
	}
}

func TestTeacherPromptEnforcesSpanishInitAndStrictScopeGuard(t *testing.T) {
	checks := []string{
		"clear neutral Spanish",
		`response_lang to "es"`,
		"ONLY assist with English language learning",
		"politely refuse in neutral Spanish",
		"Never emit meta commentary about truncated",
	}
	for _, needle := range checks {
		if !strings.Contains(teacherPrompt, needle) {
			t.Fatalf("teacherPrompt missing required rule %q", needle)
		}
	}
}
