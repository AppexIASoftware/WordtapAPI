package tutor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	commands "github.com/AppexIASoftware/WordtapAPI/internal/application/features/tutor/commands"
)

const (
	DefaultGeminiModel = "gemini-3.5-flash-lite"
	geminiEndpointBase = "https://generativelanguage.googleapis.com/v1beta/models/"
)

type Gemini struct {
	client       *http.Client
	endpointBase string
	apiKey       string
	model        string
}

func NewGemini(apiKey, model string) *Gemini {
	model = strings.TrimSpace(model)
	if model == "" || strings.ContainsAny(model, "/?# \t\r\n") {
		model = DefaultGeminiModel
	}
	return &Gemini{
		client:       newHTTPClient(),
		endpointBase: geminiEndpointBase,
		apiKey:       apiKey,
		model:        model,
	}
}

func (c *Gemini) Model() string {
	return c.model
}

func (c *Gemini) Reply(ctx context.Context, turn commands.Turn) (commands.Reply, error) {
	input, err := json.Marshal(turn)
	if err != nil {
		return commands.Reply{}, err
	}
	outTokens := turn.MaxOutputTokens
	if outTokens <= 0 {
		outTokens = maxOutputTokens
	}
	generationConfig := map[string]any{
		"maxOutputTokens":  outTokens,
		"responseMimeType": "application/json",
		"responseSchema": map[string]any{
			"type":     "OBJECT",
			"required": []string{"message", "correction", "response_lang", "session_memory"},
			"properties": map[string]any{
				"message":        map[string]string{"type": "STRING"},
				"correction":     map[string]string{"type": "STRING"},
				"response_lang":  map[string]any{"type": "STRING", "enum": []string{commands.LangEnglish, commands.LangSpanish}},
				"session_memory": map[string]string{"type": "STRING"},
			},
		},
	}
	if strings.HasPrefix(c.model, "gemini-2.5") {
		generationConfig["thinkingConfig"] = map[string]int{"thinkingBudget": 0}
	}
	requestBody, err := json.Marshal(map[string]any{
		"systemInstruction": map[string]any{
			"parts": []map[string]string{{"text": teacherPrompt}},
		},
		"contents": []map[string]any{
			{"role": "user", "parts": []map[string]string{{"text": string(input)}}},
		},
		"generationConfig": generationConfig,
	})
	if err != nil {
		return commands.Reply{}, err
	}
	endpoint := fmt.Sprintf("%s%s:generateContent", c.endpointBase, url.PathEscape(c.model))
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(requestBody))
	if err != nil {
		return commands.Reply{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("x-goog-api-key", c.apiKey)
	response, err := c.client.Do(request)
	if err != nil {
		return commands.Reply{}, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return commands.Reply{}, errors.New("Gemini rejected tutor request")
	}
	return readGeminiReply(response.Body)
}

func readGeminiReply(body io.Reader) (commands.Reply, error) {
	var envelope struct {
		Candidates []struct {
			FinishReason string `json:"finishReason"`
			Content      struct {
				Parts []struct {
					Text    string `json:"text"`
					Thought bool   `json:"thought"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
		UsageMetadata struct {
			PromptTokenCount     int `json:"promptTokenCount"`
			CandidatesTokenCount int `json:"candidatesTokenCount"`
			TotalTokenCount      int `json:"totalTokenCount"`
		} `json:"usageMetadata"`
	}
	data, err := io.ReadAll(io.LimitReader(body, maxReplyBytes+1))
	if err != nil || len(data) > maxReplyBytes || json.Unmarshal(data, &envelope) != nil ||
		len(envelope.Candidates) != 1 || envelope.Candidates[0].FinishReason != "STOP" {
		return commands.Reply{}, errors.New("invalid Gemini response")
	}
	for _, part := range envelope.Candidates[0].Content.Parts {
		if !part.Thought && strings.TrimSpace(part.Text) != "" {
			reply, parseErr := parseReplyJSON(part.Text)
			if parseErr != nil {
				return commands.Reply{}, parseErr
			}
			reply.Usage = commands.TokenUsage{
				PromptTokens:     envelope.UsageMetadata.PromptTokenCount,
				CompletionTokens: envelope.UsageMetadata.CandidatesTokenCount,
				TotalTokens:      envelope.UsageMetadata.TotalTokenCount,
			}
			return reply, nil
		}
	}
	return commands.Reply{}, errors.New("empty Gemini response")
}
