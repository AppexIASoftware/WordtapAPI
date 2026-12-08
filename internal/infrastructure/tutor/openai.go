package tutor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	commands "github.com/AppexIASoftware/WordtapAPI/internal/application/features/tutor/commands"
)

const (
	DefaultModel = "gpt-4.1-mini"
	chatEndpoint = "https://api.openai.com/v1/chat/completions"
)

type OpenAI struct {
	client   *http.Client
	endpoint string
	apiKey   string
	model    string
}

func NewOpenAI(apiKey, model string) *OpenAI {
	if model == "" {
		model = DefaultModel
	}
	return &OpenAI{
		client:   newHTTPClient(),
		endpoint: chatEndpoint,
		apiKey:   apiKey,
		model:    model,
	}
}

func (c *OpenAI) Reply(ctx context.Context, turn commands.Turn) (commands.Reply, error) {
	input, err := json.Marshal(turn)
	if err != nil {
		return commands.Reply{}, err
	}
	outTokens := turn.MaxOutputTokens
	if outTokens <= 0 {
		outTokens = maxOutputTokens
	}
	requestBody, err := json.Marshal(map[string]any{
		"model": c.model, "store": false, "max_completion_tokens": outTokens,
		"messages": []map[string]string{
			{"role": "system", "content": teacherPrompt},
			{"role": "user", "content": string(input)},
		},
		"response_format": map[string]any{
			"type": "json_schema",
			"json_schema": map[string]any{
				"name": "tutor_reply", "strict": true,
				"schema": map[string]any{
					"type": "object", "additionalProperties": false,
					"required": []string{"message", "correction", "response_lang", "session_memory"},
					"properties": map[string]any{
						"message":        map[string]string{"type": "string"},
						"correction":     map[string]string{"type": "string"},
						"response_lang":  map[string]any{"type": "string", "enum": []string{commands.LangEnglish, commands.LangSpanish}},
						"session_memory": map[string]string{"type": "string"},
					},
				},
			},
		},
	})
	if err != nil {
		return commands.Reply{}, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(requestBody))
	if err != nil {
		return commands.Reply{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+c.apiKey)
	response, err := c.client.Do(request)
	if err != nil {
		return commands.Reply{}, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return commands.Reply{}, errors.New("OpenAI rejected tutor request")
	}
	return readReply(response.Body)
}

func readReply(body io.Reader) (commands.Reply, error) {
	var envelope struct {
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
			TotalTokens      int `json:"total_tokens"`
		} `json:"usage"`
	}
	data, err := io.ReadAll(io.LimitReader(body, maxReplyBytes+1))
	if err != nil || len(data) > maxReplyBytes || json.Unmarshal(data, &envelope) != nil ||
		len(envelope.Choices) != 1 || envelope.Choices[0].FinishReason != "stop" {
		return commands.Reply{}, errors.New("invalid OpenAI response")
	}
	reply, parseErr := parseReplyJSON(envelope.Choices[0].Message.Content)
	if parseErr != nil {
		return commands.Reply{}, parseErr
	}
	reply.Usage = commands.TokenUsage{
		PromptTokens:     envelope.Usage.PromptTokens,
		CompletionTokens: envelope.Usage.CompletionTokens,
		TotalTokens:      envelope.Usage.TotalTokens,
	}
	return reply, nil
}
