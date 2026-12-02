package repositories

import (
	"context"
	"time"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/notificationdispatch"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"gorm.io/gorm"
)

// MySQLClassroomAutoReinforceStore loads classrooms due for automated SM-2 reinforcement.
type MySQLClassroomAutoReinforceStore struct {
	db            *gorm.DB
	classroomRepo *MySQLClassroomRepository
}

// NewMySQLClassroomAutoReinforceStore constructs a MySQLClassroomAutoReinforceStore.
func NewMySQLClassroomAutoReinforceStore(db *gorm.DB) *MySQLClassroomAutoReinforceStore {
	return &MySQLClassroomAutoReinforceStore{
		db:            db,
		classroomRepo: &MySQLClassroomRepository{db: db},
	}
}

// ListDueAutoReinforceClassrooms returns active classrooms with auto-reinforcement enabled
// whose cooldown elapsed and that currently have struggling students on critical terms.
func (s *MySQLClassroomAutoReinforceStore) ListDueAutoReinforceClassrooms(
	ctx context.Context,
	nowUTC time.Time,
	limit int,
) ([]notificationdispatch.AutoReinforceClassroomCandidate, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}

	var classrooms []entities.Classroom
	if err := s.db.WithContext(ctx).
		Where("is_active = ? AND auto_reinforce_enabled = ?", true, true).
		Limit(limit).
		Find(&classrooms).Error; err != nil {
		return nil, err
	}

	dueClassrooms := make([]entities.Classroom, 0, len(classrooms))
	dueIDs := make([]string, 0, len(classrooms))
	for i := range classrooms {
		cls := &classrooms[i]
		cls.NormalizeAutoReinforce()
		if cls.AutoReinforceLastRunAt != nil {
			nextDue := cls.AutoReinforceLastRunAt.UTC().Add(time.Duration(cls.AutoReinforceCooldownH) * time.Hour)
			if nextDue.After(nowUTC.UTC()) {
				continue
			}
		}
		dueClassrooms = append(dueClassrooms, *cls)
		dueIDs = append(dueIDs, cls.ID)
	}
	if len(dueClassrooms) == 0 {
		return []notificationdispatch.AutoReinforceClassroomCandidate{}, nil
	}

	_ = s.classroomRepo.loadAssignedCourses(ctx, dueClassrooms)

	var enrRows []struct {
		ClassroomID string `gorm:"column:classroom_id"`
		StudentID   string `gorm:"column:student_id"`
	}
	if err := s.db.WithContext(ctx).
		Table("classroom_enrollments").
		Select("classroom_id, student_id").
		Where("classroom_id IN ?", dueIDs).
		Scan(&enrRows).Error; err != nil {
		return nil, err
	}
	studentsByClass := make(map[string][]string, len(dueIDs))
	for _, er := range enrRows {
		if er.ClassroomID != "" && er.StudentID != "" {
			studentsByClass[er.ClassroomID] = append(studentsByClass[er.ClassroomID], er.StudentID)
		}
	}

	out := make([]notificationdispatch.AutoReinforceClassroomCandidate, 0, len(dueClassrooms))
	for i := range dueClassrooms {
		cls := &dueClassrooms[i]
		studentIDs := studentsByClass[cls.ID]
		if len(studentIDs) == 0 {
			continue
		}

		stumbles, err := s.classroomRepo.ListDynamicStumbles(ctx, cls, "", cls.AutoReinforceMinFail)
		if err != nil || len(stumbles) == 0 {
			continue
		}
		if len(stumbles) > 6 {
			stumbles = stumbles[:6]
		}
		terms := make([]notificationdispatch.ReinforceTermInput, 0, len(stumbles))
		for _, st := range stumbles {
			terms = append(terms, notificationdispatch.ReinforceTermInput{
				ItemID:   st.ItemID,
				ItemKind: st.ItemKind,
				Term:     st.Term,
			})
		}

		strugglingIDs, err := findStrugglingStudentIDs(ctx, s.db, studentIDs, assignedCourseIDs(*cls), terms)
		if err != nil || len(strugglingIDs) == 0 {
			continue
		}

		out = append(out, notificationdispatch.AutoReinforceClassroomCandidate{
			ClassroomID: cls.ID,
			Name:        cls.Name,
			GameKey:     cls.AutoReinforceGameKey,
			StudentIDs:  strugglingIDs,
			Terms:       terms,
		})
	}
	return out, nil
}

// MarkClassroomAutoReinforced updates auto_reinforce_last_run_at for a processed classroom.
func (s *MySQLClassroomAutoReinforceStore) MarkClassroomAutoReinforced(ctx context.Context, classroomID string, ranAt time.Time) error {
	return s.db.WithContext(ctx).
		Model(&entities.Classroom{}).
		Where("id = ?", classroomID).
		Update("auto_reinforce_last_run_at", ranAt.UTC()).Error
}
