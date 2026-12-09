package commands

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type stubImprovementStore struct {
	lastCmd   SaveImprovementCommand
	lastLevel string
	res       *ImprovementResult
	err       error
}

func (s *stubImprovementStore) SaveTutorImprovement(_ context.Context, cmd SaveImprovementCommand, cefrLevel string) (*ImprovementResult, error) {
	s.lastCmd = cmd
	s.lastLevel = cefrLevel
	if s.err != nil {
		return nil, s.err
	}
	return s.res, nil
}

func TestSaveImprovementValidatesAndMapsCEFRLevel(t *testing.T) {
	profiles := stubProfileReader{levels: map[string]string{"u1": "intermediate"}}
	store := &stubImprovementStore{
		res: &ImprovementResult{VocabularyID: "uv-1", ItemID: "cbi-1"},
	}
	handler := NewSaveImprovementHandler(profiles, store)

	if _, err := handler.Handle(context.Background(), SaveImprovementCommand{
		UserID:     "u1",
		TargetText: "",
		Correction: "Tip",
	}); !errors.Is(err, ErrInvalidTurn) {
		t.Fatalf("expected ErrInvalidTurn on blank target, got %v", err)
	}
	if _, err := handler.Handle(context.Background(), SaveImprovementCommand{
		UserID:     "u1",
		TargetText: "Phrase",
		Correction: strings.Repeat("c", MaxImprovementNoteRunes+1),
	}); !errors.Is(err, ErrInvalidTurn) {
		t.Fatalf("expected ErrInvalidTurn on oversized correction, got %v", err)
	}

	out, err := handler.Handle(context.Background(), SaveImprovementCommand{
		UserID:     "u1",
		TargetText: "Where are you\ntravelling?",
		Correction: "Usa 'to' antes de un destino.",
		Topic:      "Viajes",
	})
	if err != nil || out.VocabularyID != "uv-1" || store.lastLevel != "B1" || store.lastCmd.TargetText != "Where are you travelling?" {
		t.Fatalf("unexpected outcome: out=%+v level=%s cmd=%+v err=%v", out, store.lastLevel, store.lastCmd, err)
	}
}
