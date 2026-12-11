package queries

import (
	"context"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
)

// ListGlobalGamesQuery asks for the platform-owned activities available to any
// course, regardless of the teacher who will link them. When UserID is set,
// archived games the user already completed are included and flagged.
type ListGlobalGamesQuery struct {
	UserID string
}

type ListGlobalGamesHandler struct {
	gameRepo repositories.TeacherGameRepository
}

func NewListGlobalGamesHandler(gameRepo repositories.TeacherGameRepository) *ListGlobalGamesHandler {
	return &ListGlobalGamesHandler{gameRepo: gameRepo}
}

func (h *ListGlobalGamesHandler) Handle(ctx context.Context, query ListGlobalGamesQuery) ([]entities.TeacherGame, error) {
	if query.UserID == "" {
		return h.gameRepo.FindGlobal(ctx)
	}
	games, err := h.gameRepo.FindGlobalForUser(ctx, query.UserID)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(games))
	for _, game := range games {
		ids = append(ids, game.ID)
	}
	completions, err := h.gameRepo.FindCompletionsByUser(ctx, query.UserID, ids)
	if err != nil {
		return nil, err
	}
	for i := range games {
		if completion, ok := completions[games[i].ID]; ok {
			games[i].Completed = true
			games[i].CompletedStars = completion.StarsEarned
		}
	}
	return games, nil
}
