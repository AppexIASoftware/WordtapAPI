package commands

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/access"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/apperrors"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
)

// ReorderCourseItem carries one platform course's new catalog position.
type ReorderCourseItem struct {
	ID        string `json:"id"`
	SortOrder int    `json:"sort_order"`
}

// ReorderCoursesCommand assigns catalog positions to platform courses in bulk.
type ReorderCoursesCommand struct {
	Items         []ReorderCourseItem
	RequesterID   string
	RequesterRole entities.UserRole
}

type reorderCourseRepository interface {
	FindAll(ctx context.Context) ([]entities.Course, error)
	UpdateSortOrders(ctx context.Context, updates []repositories.CourseSortOrderUpdate) error
}

// ReorderCoursesHandler persists a full catalog reordering atomically.
type ReorderCoursesHandler struct {
	courseRepo reorderCourseRepository
}

func NewReorderCoursesHandler(courseRepo repositories.CourseRepository) *ReorderCoursesHandler {
	return &ReorderCoursesHandler{courseRepo: courseRepo}
}

func (h *ReorderCoursesHandler) Handle(ctx context.Context, cmd ReorderCoursesCommand) (int, error) {
	if cmd.RequesterRole != entities.RoleAdmin {
		return 0, apperrors.New("Solo un administrador puede reordenar el catálogo.")
	}
	if len(cmd.Items) == 0 {
		return 0, apperrors.New("No hay cursos para reordenar.")
	}

	seenIDs := make(map[string]struct{}, len(cmd.Items))
	for _, item := range cmd.Items {
		id := strings.TrimSpace(item.ID)
		if id == "" {
			return 0, errors.New("course id is required")
		}
		if item.SortOrder < 0 {
			return 0, apperrors.New("El orden no puede ser negativo.")
		}
		if _, dup := seenIDs[id]; dup {
			return 0, apperrors.New("La lista de ordenamiento repite un curso.")
		}
		seenIDs[id] = struct{}{}
	}

	all, err := h.courseRepo.FindAll(ctx)
	if err != nil {
		return 0, fmt.Errorf("course catalog lookup failed: %w", err)
	}
	byID := make(map[string]entities.Course, len(all))
	for _, course := range all {
		byID[course.ID] = course
	}

	submittedPositions := make(map[string]struct{}, len(cmd.Items))
	updates := make([]repositories.CourseSortOrderUpdate, 0, len(cmd.Items))
	for _, item := range cmd.Items {
		id := strings.TrimSpace(item.ID)
		course, ok := byID[id]
		if !ok {
			return 0, apperrors.New("Uno de los cursos a reordenar ya no existe.")
		}
		if access.EffectiveOwnerType(&course) != entities.OwnerTypePlatform {
			return 0, apperrors.New("Solo se pueden reordenar cursos de la plataforma.")
		}
		positionKey := fmt.Sprintf("%s|%d", course.AccessTier, item.SortOrder)
		if _, dup := submittedPositions[positionKey]; dup {
			return 0, apperrors.New(fmt.Sprintf("El orden %d está repetido en la misma lista.", item.SortOrder))
		}
		submittedPositions[positionKey] = struct{}{}
		updates = append(updates, repositories.CourseSortOrderUpdate{ID: id, SortOrder: item.SortOrder})
	}

	// A submitted position may only collide with a course outside the batch
	// when that course sits in a different access-tier group.
	for _, course := range all {
		if _, submitted := seenIDs[course.ID]; submitted {
			continue
		}
		if access.EffectiveOwnerType(&course) != entities.OwnerTypePlatform {
			continue
		}
		key := fmt.Sprintf("%s|%d", course.AccessTier, course.SortOrder)
		if _, clash := submittedPositions[key]; clash {
			return 0, apperrors.New(fmt.Sprintf("El orden %d ya lo ocupa \"%s\". Elegí un número libre.", course.SortOrder, course.Title))
		}
	}

	if err := h.courseRepo.UpdateSortOrders(ctx, updates); err != nil {
		return 0, fmt.Errorf("failed to reorder courses: %w", err)
	}
	return len(updates), nil
}
