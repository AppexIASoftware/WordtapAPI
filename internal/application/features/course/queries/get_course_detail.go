package queries

import (
	"context"
	"errors"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/access"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/apperrors"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
)

var (
	ErrCourseNotFound     = apperrors.New("No se encontró el curso.")
	ErrCourseAccessDenied = apperrors.New("No tienes permisos para ver este curso.")
)

type GetCourseDetailQuery struct {
	CourseID      string
	RequesterID   string
	RequesterRole entities.UserRole
}

type GetCourseDetailHandler struct {
	courseRepo repositories.CourseRepository
}

func NewGetCourseDetailHandler(courseRepo repositories.CourseRepository) *GetCourseDetailHandler {
	return &GetCourseDetailHandler{courseRepo: courseRepo}
}

func (h *GetCourseDetailHandler) Handle(ctx context.Context, query GetCourseDetailQuery) (*entities.Course, error) {
	if query.CourseID == "" {
		return nil, errors.New("course id is required")
	}

	course, err := h.courseRepo.FindByID(ctx, query.CourseID)
	if err != nil || course == nil {
		return nil, ErrCourseNotFound
	}

	isOwner := access.EffectiveOwnerType(course) == entities.OwnerTypeTeacher &&
		query.RequesterID != "" && course.CreatedBy != nil && *course.CreatedBy == query.RequesterID
	isAdmin := query.RequesterRole == entities.RoleAdmin
	isModerator := query.RequesterRole == entities.RoleModerator &&
		(course.Status == entities.ContentStatusInReview || access.EffectiveOwnerType(course) == entities.OwnerTypePlatform)
	if course.Status != entities.ContentStatusPublished {
		if !isOwner && !isAdmin && !isModerator {
			return nil, ErrCourseAccessDenied
		}
	}

	// Privileged viewers (owner teacher, admin, reviewing moderator) see the
	// pending draft clone overlay; students keep seeing only what is published.
	if course.Status == entities.ContentStatusPublished && (isOwner || isAdmin || isModerator) {
		overlaid := withPendingDraft(ctx, h.courseRepo, *course)
		course = &overlaid
	}

	return course, nil
}
