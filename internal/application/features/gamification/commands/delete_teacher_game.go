package commands

import (
	"context"
	"errors"
	"time"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/apperrors"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
)

type DeleteTeacherGameCommand struct {
	GameID    string
	TeacherID string
}

// DeleteTeacherGameResult informa si la actividad se archivó en lugar de borrarse.
type DeleteTeacherGameResult struct {
	Archived         bool `json:"archived"`
	UsageCount       int  `json:"usage_count"`
	CompletionsCount int  `json:"completions_count"`
}

type DeleteTeacherGameHandler struct {
	gameRepo repositories.TeacherGameRepository
}

func NewDeleteTeacherGameHandler(gameRepo repositories.TeacherGameRepository) *DeleteTeacherGameHandler {
	return &DeleteTeacherGameHandler{gameRepo: gameRepo}
}

// Handle deletes a teacher's own activity. If the activity is linked to
// lessons or already has student completion progress it is archived instead
// of deleted, to preserve those links and records.
func (h *DeleteTeacherGameHandler) Handle(ctx context.Context, cmd DeleteTeacherGameCommand) (*DeleteTeacherGameResult, error) {
	if cmd.TeacherID == "" {
		return nil, errors.New("el identificador del docente es obligatorio")
	}
	if cmd.GameID == "" {
		return nil, errors.New("el identificador del juego es obligatorio")
	}

	game, err := h.gameRepo.FindByID(ctx, cmd.GameID)
	if err != nil {
		return nil, err
	}
	if game == nil {
		return nil, apperrors.New("No se encontró la actividad.")
	}
	if game.OwnerType == entities.OwnerTypePlatform {
		return nil, apperrors.New("Solo puedes eliminar tus propias actividades.")
	}
	if game.TeacherID != cmd.TeacherID {
		return nil, apperrors.New("No tienes permisos para eliminar esta actividad.")
	}

	usage, err := h.gameRepo.CountLessonUsage(ctx, cmd.GameID)
	if err != nil {
		return nil, err
	}
	completions, err := h.gameRepo.CountCompletions(ctx, cmd.GameID)
	if err != nil {
		return nil, err
	}

	// Active activities with lesson links or student progress are archived
	// first. If already archived, the teacher confirms permanent deletion.
	if game.IsActive && (usage > 0 || completions > 0) {
		game.IsActive = false
		game.UpdatedAt = time.Now()
		if err := h.gameRepo.Update(ctx, game); err != nil {
			return nil, err
		}
		return &DeleteTeacherGameResult{Archived: true, UsageCount: usage, CompletionsCount: completions}, nil
	}

	if err := h.gameRepo.Delete(ctx, cmd.GameID); err != nil {
		return nil, err
	}
	return &DeleteTeacherGameResult{Archived: false, UsageCount: usage, CompletionsCount: completions}, nil
}
