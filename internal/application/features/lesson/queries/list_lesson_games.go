package queries

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/access"
	lessonAccess "github.com/AppexIASoftware/WordtapAPI/internal/application/features/lesson"
	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/lesson/gamecontent"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/apperrors"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
)

var (
	ErrLessonGamesNotFound     = fmt.Errorf("%w", apperrors.New("No se encontró la lección."))
	ErrLessonGamesAccessDenied = fmt.Errorf("%w", apperrors.New("No tienes permisos para ver los juegos de esta lección."))
)

// LessonGameWordDTO represents a playable word pair.
type LessonGameWordDTO = gamecontent.Word

// LessonGameDTO projects a lesson-game link.
type LessonGameDTO struct {
	ID               string              `json:"id"`
	GameID           string              `json:"game_id"`
	Title            string              `json:"title"`
	Description      *string             `json:"description,omitempty"`
	BaseArchetype    string              `json:"base_archetype"`
	Level            string              `json:"level"`
	RewardXP         int                 `json:"reward_xp"`
	TimeLimitSeconds int                 `json:"time_limit_seconds"`
	AllowedMistakes  int                 `json:"allowed_mistakes"`
	ItemCount        int                 `json:"item_count"`
	OwnerType        entities.OwnerType  `json:"owner_type"`
	IsGlobal         bool                `json:"is_global"`
	IsActive         bool                `json:"is_active"`
	IsRequired       bool                `json:"is_required"`
	IsCompleted      bool                `json:"is_completed"`
	IsLocked         bool                `json:"is_locked"`
	SortOrder        int                 `json:"sort_order"`
	UsageCount       int                 `json:"usage_count"`
	LevelWarning     string              `json:"level_warning,omitempty"`
	Words            []LessonGameWordDTO `json:"words"`
}

// ToLessonGameDTO converts an entity link to DTO.
func ToLessonGameDTO(link entities.LessonGame) LessonGameDTO {
	dto := LessonGameDTO{
		ID:         link.ID,
		GameID:     link.TeacherGameID,
		IsRequired: link.IsRequired,
		SortOrder:  link.SortOrder,
		Words:      make([]LessonGameWordDTO, 0),
	}
	if link.TeacherGame == nil {
		return dto
	}

	game := link.TeacherGame
	dto.Title = game.Title
	dto.Description = game.Description
	dto.BaseArchetype = game.BaseArchetype
	dto.Level = game.Level
	dto.RewardXP = game.RewardXP
	dto.TimeLimitSeconds = game.TimeLimitSeconds
	dto.AllowedMistakes = game.AllowedMistakes
	dto.ItemCount = game.ItemCount
	dto.OwnerType = game.OwnerType
	dto.IsGlobal = game.IsGlobal
	dto.IsActive = game.IsActive
	dto.UsageCount = game.UsageCount
	dto.LevelWarning = link.LevelWarning
	return dto
}

type ListLessonGamesQuery struct {
	LessonID      string
	RequesterID   string
	RequesterRole entities.UserRole
}

type LessonGameProgressReader interface {
	CompletedGameIDs(ctx context.Context, userID, lessonID string) (map[string]bool, error)
}

type ListLessonGamesHandler struct {
	lessonRepo     repositories.LessonRepository
	courseRepo     repositories.CourseRepository
	linkRepo       repositories.LessonGameRepository
	policy         *access.ContentPolicy
	progressReader LessonGameProgressReader
}

func (h *ListLessonGamesHandler) WithContentPolicy(policy *access.ContentPolicy) *ListLessonGamesHandler {
	h.policy = policy
	return h
}

func (h *ListLessonGamesHandler) WithProgressReader(reader LessonGameProgressReader) *ListLessonGamesHandler {
	h.progressReader = reader
	return h
}

func NewListLessonGamesHandler(
	lessonRepo repositories.LessonRepository,
	courseRepo repositories.CourseRepository,
	linkRepo repositories.LessonGameRepository,
) *ListLessonGamesHandler {
	return &ListLessonGamesHandler{
		lessonRepo: lessonRepo,
		courseRepo: courseRepo,
		linkRepo:   linkRepo,
	}
}

func (h *ListLessonGamesHandler) Handle(ctx context.Context, query ListLessonGamesQuery) ([]LessonGameDTO, error) {
	if strings.TrimSpace(query.LessonID) == "" {
		return nil, ErrLessonGamesNotFound
	}

	lesson, err := h.lessonRepo.FindByID(ctx, query.LessonID)
	if err != nil || lesson == nil {
		return nil, ErrLessonGamesNotFound
	}

	course, err := h.courseRepo.FindByID(ctx, lesson.CourseID)
	if err != nil || course == nil {
		return nil, ErrLessonGamesNotFound
	}

	canManage := lessonAccess.CanManageCourse(course, query.RequesterID, query.RequesterRole)
	if err := h.policy.Authorize(ctx, course, lesson, query.RequesterID, query.RequesterRole); err != nil {
		if errors.Is(err, access.ErrContentDenied) {
			return nil, ErrLessonGamesAccessDenied
		}
		return nil, err
	}

	links, err := h.linkRepo.FindByLesson(ctx, query.LessonID)
	if err != nil {
		return nil, err
	}

	completedMap := map[string]bool{}
	if h.progressReader != nil && strings.TrimSpace(query.RequesterID) != "" {
		if m, err := h.progressReader.CompletedGameIDs(ctx, query.RequesterID, query.LessonID); err == nil {
			completedMap = m
		}
	}

	visible := make([]entities.LessonGame, 0, len(links))
	for _, link := range links {
		if link.TeacherGame == nil {
			continue
		}
		if !canManage && !link.TeacherGame.IsActive && !completedMap[link.TeacherGameID] {
			continue
		}
		visible = append(visible, link)
	}

	ids := make([]string, 0, len(visible))
	for _, link := range visible {
		ids = append(ids, link.TeacherGameID)
	}

	usage, err := h.linkRepo.CountByGameIDs(ctx, ids)
	if err != nil {
		return nil, err
	}

	dtos := make([]LessonGameDTO, 0, len(visible))
	prevRequiredCompleted := true
	for _, link := range visible {
		dto := ToLessonGameDTO(link)
		dto.UsageCount = usage[link.TeacherGameID]
		dto.LevelWarning = entities.LevelWarningMessage(
			entities.CompareLevels(course.Level, link.TeacherGame.Level),
		)
		dto.Words = gamecontent.Resolve(lesson, link.TeacherGame)
		dto.IsCompleted = completedMap[link.TeacherGameID]
		dto.IsLocked = !canManage && !prevRequiredCompleted
		if dto.IsRequired && !dto.IsCompleted {
			prevRequiredCompleted = false
		}
		dtos = append(dtos, dto)
	}

	return dtos, nil
}
