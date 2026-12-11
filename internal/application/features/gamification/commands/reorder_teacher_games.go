package commands

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/apperrors"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
)

// ReorderTeacherGameItem carries one game's new catalog position.
type ReorderTeacherGameItem struct {
	ID        string `json:"id"`
	SortOrder int    `json:"sort_order"`
}

// ReorderTeacherGamesCommand assigns positions in bulk: global games for
// administrators, own games for teachers.
type ReorderTeacherGamesCommand struct {
	Items         []ReorderTeacherGameItem
	RequesterID   string
	RequesterRole entities.UserRole
}

type reorderTeacherGameRepository interface {
	FindAll(ctx context.Context) ([]entities.TeacherGame, error)
	UpdateSortOrders(ctx context.Context, updates []repositories.TeacherGameSortOrderUpdate) error
}

// ReorderTeacherGamesHandler persists a full catalog reordering atomically.
type ReorderTeacherGamesHandler struct {
	gameRepo reorderTeacherGameRepository
}

func NewReorderTeacherGamesHandler(gameRepo repositories.TeacherGameRepository) *ReorderTeacherGamesHandler {
	return &ReorderTeacherGamesHandler{gameRepo: gameRepo}
}

func (h *ReorderTeacherGamesHandler) Handle(ctx context.Context, cmd ReorderTeacherGamesCommand) (int, error) {
	if cmd.RequesterRole != entities.RoleAdmin && cmd.RequesterRole != entities.RoleInstructor {
		return 0, apperrors.New("Solo un administrador o un docente puede reordenar juegos.")
	}
	if len(cmd.Items) == 0 {
		return 0, apperrors.New("No hay juegos para reordenar.")
	}

	seenIDs := make(map[string]struct{}, len(cmd.Items))
	for _, item := range cmd.Items {
		id := strings.TrimSpace(item.ID)
		if id == "" {
			return 0, errors.New("game id is required")
		}
		if item.SortOrder < 0 {
			return 0, apperrors.New("El orden no puede ser negativo.")
		}
		if _, dup := seenIDs[id]; dup {
			return 0, apperrors.New("La lista de ordenamiento repite un juego.")
		}
		seenIDs[id] = struct{}{}
	}

	all, err := h.gameRepo.FindAll(ctx)
	if err != nil {
		return 0, fmt.Errorf("game catalog lookup failed: %w", err)
	}
	byID := make(map[string]entities.TeacherGame, len(all))
	for _, game := range all {
		byID[game.ID] = game
	}

	// Admins position global games; teachers only their own non-global games.
	inScope := func(game *entities.TeacherGame) bool {
		if cmd.RequesterRole == entities.RoleAdmin {
			return game.IsGlobal
		}
		return !game.IsGlobal && game.TeacherID == cmd.RequesterID
	}

	// Positions are numbered per destination bucket, so a standalone game
	// and a lesson-only game may share the same number.
	bucketOf := func(game *entities.TeacherGame) string {
		if cmd.RequesterRole == entities.RoleAdmin {
			return "global"
		}
		if game.IsPublishedStandalone {
			return "standalone"
		}
		return "lesson"
	}

	submittedPositions := make(map[string]struct{}, len(cmd.Items))
	updates := make([]repositories.TeacherGameSortOrderUpdate, 0, len(cmd.Items))
	for _, item := range cmd.Items {
		id := strings.TrimSpace(item.ID)
		game, ok := byID[id]
		if !ok {
			return 0, apperrors.New("Uno de los juegos a reordenar ya no existe.")
		}
		if !inScope(&game) {
			if cmd.RequesterRole == entities.RoleAdmin {
				return 0, apperrors.New("Solo se pueden reordenar juegos globales de la plataforma.")
			}
			return 0, apperrors.New("Solo podés reordenar tus propios juegos.")
		}
		positionKey := fmt.Sprintf("%s|%s|%d", bucketOf(&game), game.AccessTier, item.SortOrder)
		if _, dup := submittedPositions[positionKey]; dup {
			return 0, apperrors.New(fmt.Sprintf("El orden %d está repetido en la misma lista.", item.SortOrder))
		}
		submittedPositions[positionKey] = struct{}{}
		updates = append(updates, repositories.TeacherGameSortOrderUpdate{ID: id, SortOrder: item.SortOrder})
	}

	for _, game := range all {
		if _, submitted := seenIDs[game.ID]; submitted {
			continue
		}
		if !inScope(&game) {
			continue
		}
		key := fmt.Sprintf("%s|%s|%d", bucketOf(&game), game.AccessTier, game.SortOrder)
		if _, clash := submittedPositions[key]; clash {
			return 0, apperrors.New(fmt.Sprintf("El orden %d ya lo ocupa \"%s\". Elegí un número libre.", game.SortOrder, game.Title))
		}
	}

	if err := h.gameRepo.UpdateSortOrders(ctx, updates); err != nil {
		return 0, fmt.Errorf("failed to reorder games: %w", err)
	}
	return len(updates), nil
}
