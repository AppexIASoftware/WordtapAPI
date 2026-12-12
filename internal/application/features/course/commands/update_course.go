package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	courseAccess "github.com/AppexIASoftware/WordtapAPI/internal/application/access"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/apperrors"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
)

type UpdateCourseCommand struct {
	CourseID      string
	Title         *string
	Description   *string
	Level         *string
	CategoryID    *string
	CategoryIDSet bool
	CoverImageURL *string
	AccessTier    *entities.AccessTier
	PriceCents    *int
	Status        *entities.ContentStatus
	SortOrder     *int
	ChangeSummary *string
	RequesterID   string
	RequesterRole entities.UserRole
}

type UpdateCourseHandler struct {
	courseRepo  repositories.CourseRepository
	reviewRepo  repositories.CourseReviewRepository
	settingRepo repositories.PlatformSettingRepository
}

func NewUpdateCourseHandler(courseRepo repositories.CourseRepository, reviewRepo ...repositories.CourseReviewRepository) *UpdateCourseHandler {
	var rRepo repositories.CourseReviewRepository
	if len(reviewRepo) > 0 {
		rRepo = reviewRepo[0]
	}
	return &UpdateCourseHandler{courseRepo: courseRepo, reviewRepo: rRepo}
}

func (h *UpdateCourseHandler) WithSettingRepo(settingRepo repositories.PlatformSettingRepository) *UpdateCourseHandler {
	h.settingRepo = settingRepo
	return h
}

func (h *UpdateCourseHandler) Handle(ctx context.Context, cmd UpdateCourseCommand) (*entities.Course, error) {
	if cmd.CourseID == "" {
		return nil, errors.New("course id is required")
	}

	course, err := h.courseRepo.FindByID(ctx, cmd.CourseID)
	if err != nil {
		return nil, fmt.Errorf("course not found: %w", err)
	}

	// Content edits follow ownership: admins own platform courses, instructors
	// own their teacher courses. Staff may still change only the review status
	// of a teacher course (approve/publish), never its content.
	isStaff := cmd.RequesterRole == entities.RoleAdmin || cmd.RequesterRole == entities.RoleModerator
	hasContentChanges := cmd.Title != nil || cmd.Description != nil || cmd.Level != nil ||
		cmd.CoverImageURL != nil || cmd.AccessTier != nil || cmd.PriceCents != nil || cmd.CategoryIDSet || cmd.CategoryID != nil
	if !courseAccess.CanEditCourseContent(course, cmd.RequesterID, cmd.RequesterRole) {
		if !isStaff || hasContentChanges {
			if courseAccess.EffectiveOwnerType(course) == entities.OwnerTypePlatform {
				return nil, apperrors.New("No puedes editar un curso de la plataforma.")
			}
			return nil, apperrors.New("No puedes editar el contenido de un curso de un docente.")
		}
	}

	// A pending review may only be changed through its decision or withdrawal.
	// The repository must also enforce this transactionally against races.
	if course.Status == entities.ContentStatusInReview {
		return nil, apperrors.New("No puedes editar un curso mientras está en revisión.")
	}

	originalCourse := *course

	var changed []string
	var catalogChanged []string

	// Catalog position is metadata, not content: it never triggers review.
	// Admin (platform) or owning teacher only; number must be free in its tier group.
	if cmd.SortOrder != nil {
		if *cmd.SortOrder < 0 {
			return nil, apperrors.New("El orden no puede ser negativo.")
		}
		isPlatformCourse := courseAccess.EffectiveOwnerType(course) == entities.OwnerTypePlatform
		isOwnTeacherCourse := !isPlatformCourse && course.CreatedBy != nil && *course.CreatedBy == cmd.RequesterID
		canSetSortOrder := cmd.RequesterRole == entities.RoleAdmin ||
			(cmd.RequesterRole == entities.RoleInstructor && isOwnTeacherCourse)
		if !canSetSortOrder {
			return nil, apperrors.New("Solo un administrador o el docente dueño del curso puede cambiar su orden.")
		}
		if *cmd.SortOrder != course.SortOrder {
			siblings, err := h.courseRepo.FindAll(ctx)
			if err != nil {
				return nil, fmt.Errorf("course catalog lookup failed: %w", err)
			}
			for _, sibling := range siblings {
				if sibling.ID == course.ID || sibling.AccessTier != course.AccessTier || sibling.SortOrder != *cmd.SortOrder {
					continue
				}
				sameScope := false
				if isPlatformCourse {
					sameScope = courseAccess.EffectiveOwnerType(&sibling) == entities.OwnerTypePlatform
				} else {
					sameScope = courseAccess.EffectiveOwnerType(&sibling) == entities.OwnerTypeTeacher &&
						sibling.CreatedBy != nil && course.CreatedBy != nil && *sibling.CreatedBy == *course.CreatedBy
				}
				if sameScope {
					return nil, apperrors.New(fmt.Sprintf("El orden %d ya lo ocupa \"%s\". Elegí un número libre.", *cmd.SortOrder, sibling.Title))
				}
			}
			catalogChanged = append(catalogChanged, fmt.Sprintf("Orden en la app: '%d' -> '%d'", course.SortOrder, *cmd.SortOrder))
			course.SortOrder = *cmd.SortOrder
		}
	}
	if courseAccess.EffectiveOwnerType(course) == entities.OwnerTypeTeacher && hasContentChanges {
		tier, price := course.AccessTier, course.PriceCents
		if cmd.AccessTier != nil {
			tier = *cmd.AccessTier
		}
		if cmd.PriceCents != nil {
			price = *cmd.PriceCents
		}
		if err := validateTeacherCoursePricing(ctx, h.settingRepo, tier, price); err != nil {
			return nil, err
		}
	}

	// Apply field updates and track changes
	if cmd.Title != nil {
		cleanTitle := strings.TrimSpace(*cmd.Title)
		if cleanTitle != "" && cleanTitle != course.Title {
			changed = append(changed, fmt.Sprintf("Título: '%s' -> '%s'", course.Title, cleanTitle))
			course.Title = cleanTitle
		}
	}

	if cmd.Description != nil {
		changed = append(changed, "Descripción actualizada")
		course.Description = cmd.Description
	}

	if cmd.Level != nil {
		cleanLevel := strings.TrimSpace(*cmd.Level)
		if cleanLevel != "" && cleanLevel != course.Level {
			changed = append(changed, fmt.Sprintf("Nivel: '%s' -> '%s'", course.Level, cleanLevel))
			course.Level = cleanLevel
		}
	}

	if cmd.CoverImageURL != nil {
		changed = append(changed, "Portada actualizada")
		course.CoverImageURL = cmd.CoverImageURL
	}

	if cmd.CategoryIDSet || cmd.CategoryID != nil {
		var newCatID *string
		if cmd.CategoryID != nil {
			cleanCatID := strings.TrimSpace(*cmd.CategoryID)
			if cleanCatID != "" && cleanCatID != "all" {
				newCatID = &cleanCatID
			}
		}
		if (course.CategoryID == nil) != (newCatID == nil) || (course.CategoryID != nil && newCatID != nil && *course.CategoryID != *newCatID) {
			course.CategoryID = newCatID
			course.Category = nil
			changed = append(changed, "Categoría temática actualizada")
		}
	}

	if cmd.AccessTier != nil && *cmd.AccessTier != "" && *cmd.AccessTier != course.AccessTier {
		if *cmd.AccessTier == entities.AccessTierSubscription && cmd.RequesterRole != entities.RoleAdmin {
			return nil, apperrors.New("Solo los administradores pueden asignar un curso a la Suscripción Pro.")
		}
		changed = append(changed, fmt.Sprintf("Tier: '%s' -> '%s'", course.AccessTier, *cmd.AccessTier))
		course.AccessTier = *cmd.AccessTier
	}

	if cmd.PriceCents != nil && *cmd.PriceCents != course.PriceCents {
		changed = append(changed, fmt.Sprintf("Precio: S/ %.2f -> S/ %.2f", float64(course.PriceCents)/100.0, float64(*cmd.PriceCents)/100.0))
		course.PriceCents = *cmd.PriceCents
	}

	if courseAccess.EffectiveOwnerType(course) != entities.OwnerTypeTeacher && (course.AccessTier == entities.AccessTierSubscription || course.AccessTier == entities.AccessTierFree) {
		if course.PriceCents != 0 {
			course.PriceCents = 0
		}
	}

	if cmd.Status != nil && (cmd.RequesterRole == entities.RoleAdmin || cmd.RequesterRole == entities.RoleModerator) {
		course.Status = *cmd.Status
	}

	now := time.Now()
	wasPublished := originalCourse.Status == entities.ContentStatusPublished
	isTeacher := cmd.RequesterRole == entities.RoleInstructor

	if course.Currency == "" {
		course.Currency = entities.CurrencyPEN
	}
	course.UpdatedAt = now

	// Draft-clone path: edits to a published teacher course land on its draft
	// clone; the published course stays live until a reviewer approves.
	var cloneRepo repositories.CourseDraftCloneRepository
	useDraftClone := false
	if wasPublished && isTeacher && len(changed) > 0 &&
		courseAccess.EffectiveOwnerType(&originalCourse) == entities.OwnerTypeTeacher {
		if cr, ok := h.courseRepo.(repositories.CourseDraftCloneRepository); ok {
			cloneRepo = cr
			useDraftClone = true
		}
	}

	if useDraftClone {
		draft, err := cloneRepo.FindPendingDraft(ctx, originalCourse.ID)
		if err != nil {
			return nil, err
		}
		if draft == nil {
			draft, err = cloneRepo.ClonePublishedCourse(ctx, &originalCourse)
			if err != nil {
				return nil, err
			}
		}
		if draft.Status == entities.ContentStatusInReview {
			return nil, apperrors.New("Los cambios ya están en revisión: no puedes seguir editando hasta que el administrador decida.")
		}
		draft.Title = course.Title
		draft.Description = course.Description
		draft.Level = course.Level
		draft.CategoryID = course.CategoryID
		draft.CoverImageURL = course.CoverImageURL
		draft.AccessTier = course.AccessTier
		draft.PriceCents = course.PriceCents
		draft.Currency = course.Currency
		draft.SortOrder = course.SortOrder
		draft.Category = nil
		draft.UpdatedAt = now
		if err := h.courseRepo.Update(ctx, draft); err != nil {
			return nil, fmt.Errorf("failed to save course changes: %w", err)
		}
		view := originalCourse
		view.Title = course.Title
		view.Description = course.Description
		view.Level = course.Level
		view.CategoryID = course.CategoryID
		view.Category = course.Category
		view.CoverImageURL = course.CoverImageURL
		view.AccessTier = course.AccessTier
		view.PriceCents = course.PriceCents
		view.Currency = course.Currency
		view.SortOrder = course.SortOrder
		view.HasPendingDraft = true
		view.UpdatedAt = now
		course = &view
	} else if wasPublished && isTeacher && len(changed) > 0 {
		// Legacy fallback (repositories without clone support): the published
		// course itself moves to in_review together with its review request.
		course.Status = entities.ContentStatusInReview
		atomicRepo, ok := h.reviewRepo.(repositories.PublishedCourseEditRepository)
		if !ok {
			return nil, errors.New("course review submission is unavailable; no changes were saved")
		}
		changed = append(changed, catalogChanged...)
		summaryText := strings.Join(changed, "; ")
		if cmd.ChangeSummary != nil && strings.TrimSpace(*cmd.ChangeSummary) != "" {
			summaryText = fmt.Sprintf("%s (%s)", *cmd.ChangeSummary, summaryText)
		}
		diffJSON, _ := json.Marshal(map[string]any{
			"fields_changed": changed,
			"updated_at":     now,
		})
		reviewReq := &entities.CourseReviewRequest{
			CourseID:      course.ID,
			InstructorID:  cmd.RequesterID,
			Status:        entities.CourseReviewStatusPending,
			ChangeSummary: &summaryText,
			DiffSummary:   string(diffJSON),
			SubmittedAt:   now,
		}
		if err := atomicRepo.UpdatePublishedAndSubmit(ctx, course, reviewReq); err != nil {
			return nil, fmt.Errorf("failed to save course and submit for review: %w", err)
		}
	} else if err := h.courseRepo.Update(ctx, course); err != nil {
		return nil, fmt.Errorf("failed to update course: %w", err)
	}

	if !useDraftClone && course.CategoryID != nil && course.Category == nil {
		refreshed, err := h.courseRepo.FindByID(ctx, course.ID)
		// The update is already committed; a failed enrichment must not turn it
		// into an apparent failed write that clients might retry.
		if err == nil && refreshed != nil {
			course = refreshed
		}
	}
	return course, nil
}
