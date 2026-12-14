package commands

import (
	"context"
	"errors"
	"strings"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
)

var (
	ErrReportReasonRequired       = errors.New("el motivo del reporte es obligatorio")
	ErrReportDescriptionRequired  = errors.New("la descripción del reporte es obligatoria")
)

// CreateContentReportInput contains fields submitted by a student from mobile/web.
type CreateContentReportInput struct {
	ReporterUserID string
	LessonID       *string
	GameQuestionID *string
	GameID         *string
	ClassroomID    *string
	Reason         string
	Description    *string
}

// trimmedIDPtr normalizes an optional ID pointer: trimmed copy, or nil when blank.
func trimmedIDPtr(value *string) *string {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	return &trimmed
}

// CreateContentReportHandler handles creating a new student content report.
type CreateContentReportHandler struct {
	repo repositories.AuditRepository
}

// NewCreateContentReportHandler creates a CreateContentReportHandler.
func NewCreateContentReportHandler(repo repositories.AuditRepository) *CreateContentReportHandler {
	return &CreateContentReportHandler{repo: repo}
}

// Handle persists a new content report in MySQL.
func (h *CreateContentReportHandler) Handle(ctx context.Context, input CreateContentReportInput) (*entities.ContentReport, error) {
	reason := strings.TrimSpace(input.Reason)
	if reason == "" {
		return nil, ErrReportReasonRequired
	}
	if input.Description == nil || strings.TrimSpace(*input.Description) == "" {
		return nil, ErrReportDescriptionRequired
	}
	description := strings.TrimSpace(*input.Description)
	var reporterPtr *string
	if strings.TrimSpace(input.ReporterUserID) != "" {
		reporterPtr = &input.ReporterUserID
	}
	report := &entities.ContentReport{
		ReporterUserID: reporterPtr,
		LessonID:       input.LessonID,
		GameQuestionID: input.GameQuestionID,
		GameID:         trimmedIDPtr(input.GameID),
		ClassroomID:    trimmedIDPtr(input.ClassroomID),
		Reason:         reason,
		Description:    &description,
		Status:         "open",
	}
	if err := h.repo.CreateContentReport(ctx, report); err != nil {
		return nil, err
	}
	return report, nil
}
