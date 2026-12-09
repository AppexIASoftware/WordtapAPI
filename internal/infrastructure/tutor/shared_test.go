package tutor

import "testing"

func TestParseReplyJSONRejectsMetaTruncationMessage(t *testing.T) {
	meta := `{"message":"Asegurate de responder con un mensaje para continuar con la conversación. (This may happen as the result of a truncated or unfinished response.)","correction":"","response_lang":"es","session_memory":""}`
	if _, err := parseReplyJSON(meta); err == nil {
		t.Fatal("expected meta truncation reply to be rejected")
	}
}

func TestParseReplyJSONRejectsEnglishMetaReply(t *testing.T) {
	meta := `{"message":"Please reply with a message to continue the conversation.","correction":"","response_lang":"en","session_memory":""}`
	if _, err := parseReplyJSON(meta); err == nil {
		t.Fatal("expected English meta reply to be rejected")
	}
}

func TestParseReplyJSONAcceptsDirectTutorAnswer(t *testing.T) {
	reply, err := parseReplyJSON(`{"message":"¡Hola! ¿De qué tema querés practicar hoy?","correction":"","response_lang":"es","session_memory":""}`)
	if err != nil {
		t.Fatalf("expected direct answer to be accepted, got %v", err)
	}
	if reply.Message == "" {
		t.Fatal("expected non-empty message")
	}
}
