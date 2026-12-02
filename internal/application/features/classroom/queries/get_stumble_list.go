package queries

import (
	"context"
	"errors"
	"strings"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
)

var (
	ErrClassroomNotFound  = errors.New("aula no encontrada")
	ErrClassroomForbidden = errors.New("no tienes permisos para consultar los tropiezos de esta aula")
)

type GetStumbleListQuery struct {
	ClassroomID   string
	RequesterID   string
	RequesterRole entities.UserRole
	CourseID      string
	MinFailRate   *int
}

type dynamicStumbleProvider interface {
	ListDynamicStumbles(ctx context.Context, classroom *entities.Classroom, courseID string, minFailRate int) ([]entities.StudentStumble, error)
}

type GetStumbleListHandler struct {
	classroomRepo repositories.ClassroomRepository
	settingRepo   repositories.PlatformSettingRepository
}

func NewGetStumbleListHandler(classroomRepo repositories.ClassroomRepository) *GetStumbleListHandler {
	return &GetStumbleListHandler{classroomRepo: classroomRepo}
}

// WithSettings injects PlatformSettingRepository to inherit Admin's global critical_fail_threshold default.
func (h *GetStumbleListHandler) WithSettings(repo repositories.PlatformSettingRepository) *GetStumbleListHandler {
	h.settingRepo = repo
	return h
}

func (h *GetStumbleListHandler) Handle(ctx context.Context, query GetStumbleListQuery) ([]entities.StudentStumble, error) {
	clsID := strings.TrimSpace(query.ClassroomID)
	if clsID == "" {
		return nil, errors.New("el identificador del aula es obligatorio")
	}

	cls, err := h.classroomRepo.FindByID(ctx, clsID)
	if err != nil || cls == nil {
		return nil, ErrClassroomNotFound
	}

	role := entities.UserRole(strings.ToLower(strings.TrimSpace(string(query.RequesterRole))))
	if role != entities.RoleAdmin && role != entities.RoleModerator {
		if strings.TrimSpace(query.RequesterID) == "" || cls.TeacherID != strings.TrimSpace(query.RequesterID) {
			return nil, ErrClassroomForbidden
		}
	}

	minFail := 40
	if h.settingRepo != nil {
		if setting, sErr := h.settingRepo.Get(ctx, entities.SettingKeySM2Policy); sErr == nil && setting != nil {
			policy := entities.ParseSM2PolicyJSON(setting.Value)
			if policy.CriticalFailThreshold >= 10 && policy.CriticalFailThreshold <= 90 {
				minFail = policy.CriticalFailThreshold
			}
		}
	}
	if query.MinFailRate != nil {
		minFail = *query.MinFailRate
	}

	if provider, ok := h.classroomRepo.(dynamicStumbleProvider); ok {
		return provider.ListDynamicStumbles(ctx, cls, query.CourseID, minFail)
	}

	stumbles, err := h.classroomRepo.ListStumbles(ctx, clsID)
	if err != nil {
		return nil, err
	}

	filtered := make([]entities.StudentStumble, 0, len(stumbles))
	for _, s := range stumbles {
		if minFail <= 0 || s.FailRate >= minFail {
			filtered = append(filtered, s)
		}
	}

	return filtered, nil
}
