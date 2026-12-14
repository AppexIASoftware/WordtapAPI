package commands

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	courseAccess "github.com/AppexIASoftware/WordtapAPI/internal/application/access"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/apperrors"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
)

var nonAlphanumericRegex = regexp.MustCompile(`[^a-z0-9]+`)

func slugifyLesson(text string) string {
	lower := strings.ToLower(strings.TrimSpace(text))
	clean := nonAlphanumericRegex.ReplaceAllString(lower, "-")
	clean = strings.Trim(clean, "-")
	if clean == "" {
		clean = "lesson"
	}
	suffix := make([]byte, 2)
	_, _ = rand.Read(suffix)
	return fmt.Sprintf("%s-%s", clean, hex.EncodeToString(suffix))
}

func ensureCourseEditable(course *entities.Course, requesterID string, role entities.UserRole, deniedMsg string) error {
	if !courseAccess.CanEditCourseContent(course, requesterID, role) {
		return apperrors.New(deniedMsg)
	}
	if course.Status == entities.ContentStatusInReview {
		return apperrors.New("No puedes modificar las lecciones mientras el curso está en revisión.")
	}
	return nil
}

// --- Create Lesson ---

type CreateLessonCommand struct {
	CourseID         string
	Title            string
	Description      *string
	EstimatedMinutes *int
	SortOrder        int
	RequesterID      string
	RequesterRole    entities.UserRole
}

type CreateLessonHandler struct {
	lessonRepo repositories.LessonRepository
	courseRepo repositories.CourseRepository
}

func NewCreateLessonHandler(
	lessonRepo repositories.LessonRepository,
	courseRepo repositories.CourseRepository,
) *CreateLessonHandler {
	return &CreateLessonHandler{
		lessonRepo: lessonRepo,
		courseRepo: courseRepo,
	}
}

func (h *CreateLessonHandler) Handle(ctx context.Context, cmd CreateLessonCommand) (*entities.Lesson, error) {
	if cmd.CourseID == "" {
		return nil, errors.New("course id is required")
	}
	title := strings.TrimSpace(cmd.Title)
	if title == "" {
		return nil, apperrors.New("El título de la lección es obligatorio.")
	}

	course, err := h.courseRepo.FindByID(ctx, cmd.CourseID)
	if err != nil {
		return nil, fmt.Errorf("course not found: %w", err)
	}

	if err := ensureCourseEditable(course, cmd.RequesterID, cmd.RequesterRole, "No tienes permisos para crear lecciones en este curso."); err != nil {
		return nil, err
	}

	effectiveCourse, err := ensureDraftClone(ctx, h.courseRepo, course, cmd.RequesterID, cmd.RequesterRole)
	if err != nil {
		return nil, err
	}
	if effectiveCourse.Status == entities.ContentStatusInReview {
		return nil, apperrors.New("Los cambios ya están en revisión: no puedes seguir editando hasta que el administrador decida.")
	}

	lessonStatus := entities.ContentStatusDraft
	if effectiveCourse.Status == entities.ContentStatusPublished &&
		courseAccess.EffectiveOwnerType(course) == entities.OwnerTypePlatform {
		lessonStatus = entities.ContentStatusPublished
	}

	lesson := &entities.Lesson{
		ID:               uuid.NewString(),
		CourseID:         effectiveCourse.ID,
		Title:            title,
		Slug:             slugifyLesson(title),
		Description:      cmd.Description,
		AccessTier:       course.AccessTier,
		Status:           lessonStatus,
		SortOrder:        cmd.SortOrder,
		EstimatedMinutes: cmd.EstimatedMinutes,
		CreatedAt:        time.Now(),
		UpdatedAt:        time.Now(),
	}

	if err := h.lessonRepo.Create(ctx, lesson); err != nil {
		return nil, fmt.Errorf("failed to create lesson: %w", err)
	}

	return lesson, nil
}

// --- Update Lesson ---

type UpdateLessonCommand struct {
	LessonID         string
	Title            *string
	Description      *string
	EstimatedMinutes *int
	SortOrder        *int
	RequesterID      string
	RequesterRole    entities.UserRole
}

type UpdateLessonHandler struct {
	lessonRepo repositories.LessonRepository
	courseRepo repositories.CourseRepository
}

func NewUpdateLessonHandler(
	lessonRepo repositories.LessonRepository,
	courseRepo repositories.CourseRepository,
) *UpdateLessonHandler {
	return &UpdateLessonHandler{
		lessonRepo: lessonRepo,
		courseRepo: courseRepo,
	}
}

func (h *UpdateLessonHandler) Handle(ctx context.Context, cmd UpdateLessonCommand) (*entities.Lesson, error) {
	lesson, err := h.lessonRepo.FindByID(ctx, cmd.LessonID)
	if err != nil {
		return nil, fmt.Errorf("lesson not found: %w", err)
	}

	course, err := h.courseRepo.FindByID(ctx, lesson.CourseID)
	if err != nil {
		return nil, fmt.Errorf("associated course not found: %w", err)
	}

	if err := ensureCourseEditable(course, cmd.RequesterID, cmd.RequesterRole, "No tienes permisos para actualizar esta lección."); err != nil {
		return nil, err
	}

	resolvedLessonID, _, err := resolveDraftLesson(ctx, h.courseRepo, h.lessonRepo, course, cmd.LessonID, cmd.RequesterID, cmd.RequesterRole)
	if err != nil {
		return nil, err
	}
	if resolvedLessonID != cmd.LessonID {
		lesson, err = h.lessonRepo.FindByID(ctx, resolvedLessonID)
		if err != nil {
			return nil, fmt.Errorf("lesson not found: %w", err)
		}
	}

	if cmd.Title != nil {
		trimmed := strings.TrimSpace(*cmd.Title)
		if trimmed != "" {
			lesson.Title = trimmed
		}
	}
	if cmd.Description != nil {
		lesson.Description = cmd.Description
	}
	if cmd.EstimatedMinutes != nil {
		lesson.EstimatedMinutes = cmd.EstimatedMinutes
	}
	if cmd.SortOrder != nil {
		lesson.SortOrder = *cmd.SortOrder
	}
	lesson.UpdatedAt = time.Now()

	if err := h.lessonRepo.Update(ctx, lesson); err != nil {
		return nil, fmt.Errorf("failed to update lesson: %w", err)
	}

	return lesson, nil
}

// --- Delete Lesson ---

type DeleteLessonCommand struct {
	LessonID      string
	RequesterID   string
	RequesterRole entities.UserRole
}

type DeleteLessonHandler struct {
	lessonRepo repositories.LessonRepository
	courseRepo repositories.CourseRepository
}

func NewDeleteLessonHandler(
	lessonRepo repositories.LessonRepository,
	courseRepo repositories.CourseRepository,
) *DeleteLessonHandler {
	return &DeleteLessonHandler{
		lessonRepo: lessonRepo,
		courseRepo: courseRepo,
	}
}

func (h *DeleteLessonHandler) Handle(ctx context.Context, cmd DeleteLessonCommand) error {
	lesson, err := h.lessonRepo.FindByID(ctx, cmd.LessonID)
	if err != nil {
		return fmt.Errorf("lesson not found: %w", err)
	}

	course, err := h.courseRepo.FindByID(ctx, lesson.CourseID)
	if err != nil {
		return fmt.Errorf("associated course not found: %w", err)
	}

	if err := ensureCourseEditable(course, cmd.RequesterID, cmd.RequesterRole, "No tienes permisos para eliminar esta lección."); err != nil {
		return err
	}

	resolvedLessonID, _, err := resolveDraftLesson(ctx, h.courseRepo, h.lessonRepo, course, cmd.LessonID, cmd.RequesterID, cmd.RequesterRole)
	if err != nil {
		return err
	}

	return h.lessonRepo.Delete(ctx, resolvedLessonID)
}

// --- Save Lesson Item (Card/Step) ---

type SaveLessonItemCommand struct {
	ItemID            string
	LessonID          string
	ContentBankItemID *string
	ItemType          entities.LessonContentType
	ContentText       *string
	SortOrder         int
	IsRequired        bool
	RequesterID       string
	RequesterRole     entities.UserRole
}

// validateLessonItemContent rejects empty lesson cards. Items linked to the
// content bank carry their text there; inline cards must carry non-empty
// content and, when the payload declares en/es fields, both must be non-blank.
func validateLessonItemContent(contentBankItemID *string, contentText *string) error {
	if contentBankItemID != nil && strings.TrimSpace(*contentBankItemID) != "" {
		return nil
	}
	if contentText == nil || strings.TrimSpace(*contentText) == "" {
		return apperrors.New("La tarjeta debe tener contenido: término en inglés y traducción o contenido pedagógico.")
	}

	var payload map[string]json.RawMessage
	if json.Unmarshal([]byte(*contentText), &payload) != nil {
		return nil // Legacy plain-text content: non-blank is enough.
	}
	for key, message := range map[string]string{
		"en": "El término en inglés (target) es obligatorio.",
		"es": "La traducción al español (prompt) es obligatoria.",
	} {
		raw, present := payload[key]
		if !present {
			continue
		}
		var value string
		if json.Unmarshal(raw, &value) != nil || strings.TrimSpace(value) == "" {
			return apperrors.New(message)
		}
	}
	return nil
}

type SaveLessonItemHandler struct {
	lessonRepo repositories.LessonRepository
	courseRepo repositories.CourseRepository
	bankRepo   repositories.ContentBankRepository
}

func NewSaveLessonItemHandler(
	lessonRepo repositories.LessonRepository,
	courseRepo repositories.CourseRepository,
) *SaveLessonItemHandler {
	return &SaveLessonItemHandler{
		lessonRepo: lessonRepo,
		courseRepo: courseRepo,
	}
}

// WithContentBankRepo attaches ContentBankRepository to prevent cross-tenant linking of private vault items.
func (h *SaveLessonItemHandler) WithContentBankRepo(bankRepo repositories.ContentBankRepository) *SaveLessonItemHandler {
	h.bankRepo = bankRepo
	return h
}

func (h *SaveLessonItemHandler) Handle(ctx context.Context, cmd SaveLessonItemCommand) (*entities.LessonItem, error) {
	lesson, err := h.lessonRepo.FindByID(ctx, cmd.LessonID)
	if err != nil {
		return nil, fmt.Errorf("lesson not found: %w", err)
	}

	course, err := h.courseRepo.FindByID(ctx, lesson.CourseID)
	if err != nil {
		return nil, fmt.Errorf("associated course not found: %w", err)
	}

	if err := ensureCourseEditable(course, cmd.RequesterID, cmd.RequesterRole, "No tienes permisos para modificar las tarjetas de esta lección."); err != nil {
		return nil, err
	}

	resolvedLessonID, _, err := resolveDraftLesson(ctx, h.courseRepo, h.lessonRepo, course, cmd.LessonID, cmd.RequesterID, cmd.RequesterRole)
	if err != nil {
		return nil, err
	}
	if resolvedLessonID != cmd.LessonID {
		lesson, err = h.lessonRepo.FindByID(ctx, resolvedLessonID)
		if err != nil {
			return nil, fmt.Errorf("lesson not found: %w", err)
		}
	}

	resolvedItemID, err := resolveDraftItem(ctx, h.lessonRepo, resolvedLessonID, cmd.ItemID)
	if err != nil {
		return nil, err
	}
	originItemID := resolveOriginItemID(ctx, h.lessonRepo, lesson, resolvedLessonID, cmd.ItemID, resolvedItemID)

	if h.bankRepo != nil && cmd.ContentBankItemID != nil && strings.TrimSpace(*cmd.ContentBankItemID) != "" {
		bankItem, err := h.bankRepo.FindItemByID(ctx, strings.TrimSpace(*cmd.ContentBankItemID))
		if err != nil || bankItem == nil {
			return nil, apperrors.New("El elemento del banco de contenido no existe.")
		}
		if bankItem.CreatedBy != nil && strings.TrimSpace(*bankItem.CreatedBy) != "" &&
			strings.TrimSpace(*bankItem.CreatedBy) != strings.TrimSpace(cmd.RequesterID) &&
			cmd.RequesterRole != entities.RoleAdmin && cmd.RequesterRole != entities.RoleModerator {
			return nil, apperrors.New("No tienes permisos para vincular este elemento privado.")
		}
	}

	if cmd.ContentBankItemID != nil && strings.TrimSpace(*cmd.ContentBankItemID) != "" {
		bankID := strings.TrimSpace(*cmd.ContentBankItemID)
		for _, existing := range lesson.Items {
			if existing.ID == resolvedItemID {
				continue
			}
			if existing.ContentBankItemID != nil && strings.TrimSpace(*existing.ContentBankItemID) == bankID {
				return nil, apperrors.New("Esta palabra ya está en la lección.")
			}
		}
	}

	if err := validateLessonItemContent(cmd.ContentBankItemID, cmd.ContentText); err != nil {
		return nil, err
	}

	itemID := resolvedItemID
	if itemID == "" {
		itemID = uuid.NewString()
	}

	itemType := cmd.ItemType
	if itemType == "" {
		itemType = entities.LessonContentTypeWord
	}

	item := &entities.LessonItem{
		ID:                itemID,
		LessonID:          resolvedLessonID,
		ContentBankItemID: cmd.ContentBankItemID,
		ItemType:          itemType,
		ContentText:       cmd.ContentText,
		SortOrder:         cmd.SortOrder,
		OriginItemID:      originItemID,
		IsRequired:        cmd.IsRequired,
	}

	if err := h.lessonRepo.SaveItem(ctx, item); err != nil {
		return nil, fmt.Errorf("failed to save lesson card: %w", err)
	}

	return item, nil
}

// --- Delete Lesson Item ---

type DeleteLessonItemCommand struct {
	LessonID      string
	ItemID        string
	RequesterID   string
	RequesterRole entities.UserRole
}

type DeleteLessonItemHandler struct {
	lessonRepo repositories.LessonRepository
	courseRepo repositories.CourseRepository
}

func NewDeleteLessonItemHandler(
	lessonRepo repositories.LessonRepository,
	courseRepo repositories.CourseRepository,
) *DeleteLessonItemHandler {
	return &DeleteLessonItemHandler{
		lessonRepo: lessonRepo,
		courseRepo: courseRepo,
	}
}

func (h *DeleteLessonItemHandler) Handle(ctx context.Context, cmd DeleteLessonItemCommand) error {
	lesson, err := h.lessonRepo.FindByID(ctx, cmd.LessonID)
	if err != nil {
		return fmt.Errorf("lesson not found: %w", err)
	}

	course, err := h.courseRepo.FindByID(ctx, lesson.CourseID)
	if err != nil {
		return fmt.Errorf("associated course not found: %w", err)
	}

	if err := ensureCourseEditable(course, cmd.RequesterID, cmd.RequesterRole, "No tienes permisos para eliminar tarjetas de esta lección."); err != nil {
		return err
	}

	resolvedLessonID, _, err := resolveDraftLesson(ctx, h.courseRepo, h.lessonRepo, course, cmd.LessonID, cmd.RequesterID, cmd.RequesterRole)
	if err != nil {
		return err
	}
	resolvedItemID, err := resolveDraftItem(ctx, h.lessonRepo, resolvedLessonID, cmd.ItemID)
	if err != nil {
		return err
	}

	return h.lessonRepo.DeleteItem(ctx, resolvedLessonID, resolvedItemID)
}
