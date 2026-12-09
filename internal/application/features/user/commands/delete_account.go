package commands

import (
	"context"
	"errors"
	"strings"
)

var (
	ErrAccountNotFound          = errors.New("account not found")
	ErrAccountDeleteUnavailable = errors.New("account deletion unavailable")
)

// AccountDeletionStore anonymizes a user account and removes its personal data rows.
type AccountDeletionStore interface {
	DeleteMyAccountData(ctx context.Context, userID string) error
}

// DeleteMyAccountCommand requests deletion of the caller's own account.
type DeleteMyAccountCommand struct {
	UserID string
}

// DeleteMyAccountHandler anonymizes the caller's account and deletes its personal data.
type DeleteMyAccountHandler struct {
	store AccountDeletionStore
}

func NewDeleteMyAccountHandler(store AccountDeletionStore) *DeleteMyAccountHandler {
	return &DeleteMyAccountHandler{store: store}
}

func (h *DeleteMyAccountHandler) Handle(ctx context.Context, cmd DeleteMyAccountCommand) error {
	userID := strings.TrimSpace(cmd.UserID)
	if h == nil || h.store == nil || ctx.Err() != nil {
		return ErrAccountDeleteUnavailable
	}
	if userID == "" {
		return ErrAccountNotFound
	}
	return h.store.DeleteMyAccountData(ctx, userID)
}
