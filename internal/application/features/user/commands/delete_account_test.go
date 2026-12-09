package commands

import (
	"context"
	"errors"
	"testing"
)

type stubAccountDeletionStore struct {
	deletedID string
	err       error
}

func (s *stubAccountDeletionStore) DeleteMyAccountData(_ context.Context, userID string) error {
	s.deletedID = userID
	return s.err
}

func TestDeleteMyAccountHandler(t *testing.T) {
	store := &stubAccountDeletionStore{}
	handler := NewDeleteMyAccountHandler(store)

	if err := handler.Handle(context.Background(), DeleteMyAccountCommand{UserID: "  "}); !errors.Is(err, ErrAccountNotFound) {
		t.Fatalf("expected ErrAccountNotFound for empty user, got %v", err)
	}
	if err := handler.Handle(context.Background(), DeleteMyAccountCommand{UserID: " u1 "}); err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	if store.deletedID != "u1" {
		t.Fatalf("expected trimmed user id, got %q", store.deletedID)
	}

	store.err = ErrAccountNotFound
	if err := handler.Handle(context.Background(), DeleteMyAccountCommand{UserID: "gone"}); !errors.Is(err, ErrAccountNotFound) {
		t.Fatalf("expected store ErrAccountNotFound propagation, got %v", err)
	}
}
