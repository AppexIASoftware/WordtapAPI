package commands_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/course/commands"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/repositories"
)

type sortOrderMockRepo struct {
	courses     []entities.Course
	sortUpdates []repositories.CourseSortOrderUpdate
}

func (m *sortOrderMockRepo) Create(_ context.Context, course *entities.Course) error {
	m.courses = append(m.courses, *course)
	return nil
}
func (m *sortOrderMockRepo) FindByAuthor(_ context.Context, authorID string) ([]entities.Course, error) {
	var out []entities.Course
	for _, c := range m.courses {
		if c.CreatedBy != nil && *c.CreatedBy == authorID {
			out = append(out, c)
		}
	}
	return out, nil
}
func (m *sortOrderMockRepo) FindPublished(_ context.Context) ([]entities.Course, error) {
	var out []entities.Course
	for _, c := range m.courses {
		if c.Status == entities.ContentStatusPublished && c.OwnerType == entities.OwnerTypePlatform {
			out = append(out, c)
		}
	}
	return out, nil
}
func (m *sortOrderMockRepo) FindAll(_ context.Context) ([]entities.Course, error) {
	return m.courses, nil
}
func (m *sortOrderMockRepo) FindAllByStatus(_ context.Context, status entities.ContentStatus, ownerType entities.OwnerType) ([]entities.Course, error) {
	var out []entities.Course
	for _, c := range m.courses {
		if c.Status == status && (ownerType == "" || c.OwnerType == ownerType) {
			out = append(out, c)
		}
	}
	return out, nil
}
func (m *sortOrderMockRepo) FindByID(_ context.Context, id string) (*entities.Course, error) {
	for i := range m.courses {
		if m.courses[i].ID == id {
			return &m.courses[i], nil
		}
	}
	return nil, errors.New("not found")
}
func (m *sortOrderMockRepo) Update(_ context.Context, course *entities.Course) error {
	for i := range m.courses {
		if m.courses[i].ID == course.ID {
			m.courses[i] = *course
			return nil
		}
	}
	return errors.New("not found")
}
func (m *sortOrderMockRepo) Delete(_ context.Context, _ string) error { return nil }
func (m *sortOrderMockRepo) NextSortOrder(_ context.Context, _ entities.OwnerType, _ entities.AccessTier, _ string) (int, error) {
	return 40, nil
}
func (m *sortOrderMockRepo) UpdateSortOrders(_ context.Context, updates []repositories.CourseSortOrderUpdate) error {
	m.sortUpdates = append(m.sortUpdates, updates...)
	for _, update := range updates {
		for i := range m.courses {
			if m.courses[i].ID == update.ID {
				m.courses[i].SortOrder = update.SortOrder
			}
		}
	}
	return nil
}

func platformCourse(id, title string, tier entities.AccessTier, status entities.ContentStatus, sortOrder int) entities.Course {
	return entities.Course{
		ID: id, Title: title, OwnerType: entities.OwnerTypePlatform,
		AccessTier: tier, Status: status, SortOrder: sortOrder,
	}
}

func TestUpdateCourseSortOrder(t *testing.T) {
	admin := "admin-1"
	newSort := func(v int) *int { return &v }

	t.Run("admin sets a free position on a platform course", func(t *testing.T) {
		repo := &sortOrderMockRepo{courses: []entities.Course{
			platformCourse("a", "Inglés desde cero", entities.AccessTierFree, entities.ContentStatusPublished, 20),
		}}
		handler := commands.NewUpdateCourseHandler(repo)
		updated, err := handler.Handle(context.Background(), commands.UpdateCourseCommand{
			CourseID: "a", SortOrder: newSort(30), RequesterID: admin, RequesterRole: entities.RoleAdmin,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if updated.SortOrder != 30 {
			t.Errorf("expected sort_order 30, got %d", updated.SortOrder)
		}
	})

	t.Run("non-admin cannot set the position", func(t *testing.T) {
		repo := &sortOrderMockRepo{courses: []entities.Course{
			platformCourse("a", "Inglés desde cero", entities.AccessTierFree, entities.ContentStatusPublished, 20),
		}}
		handler := commands.NewUpdateCourseHandler(repo)
		_, err := handler.Handle(context.Background(), commands.UpdateCourseCommand{
			CourseID: "a", SortOrder: newSort(30), RequesterID: "mod-1", RequesterRole: entities.RoleModerator,
		})
		if err == nil || !strings.Contains(err.Error(), "administrador") {
			t.Fatalf("expected admin-only error, got %v", err)
		}
		if repo.courses[0].SortOrder != 20 {
			t.Errorf("rejected edit changed sort_order to %d", repo.courses[0].SortOrder)
		}
	})

	t.Run("negative position is rejected", func(t *testing.T) {
		repo := &sortOrderMockRepo{courses: []entities.Course{
			platformCourse("a", "Inglés desde cero", entities.AccessTierFree, entities.ContentStatusDraft, 20),
		}}
		handler := commands.NewUpdateCourseHandler(repo)
		_, err := handler.Handle(context.Background(), commands.UpdateCourseCommand{
			CourseID: "a", SortOrder: newSort(-5), RequesterID: admin, RequesterRole: entities.RoleAdmin,
		})
		if err == nil {
			t.Fatal("expected error for negative sort_order, got nil")
		}
	})

	t.Run("occupied position names the course holding it", func(t *testing.T) {
		repo := &sortOrderMockRepo{courses: []entities.Course{
			platformCourse("a", "Sabores y Conversaciones", entities.AccessTierFree, entities.ContentStatusPublished, 20),
			platformCourse("b", "Inglés desde cero", entities.AccessTierFree, entities.ContentStatusPublished, 30),
		}}
		handler := commands.NewUpdateCourseHandler(repo)
		_, err := handler.Handle(context.Background(), commands.UpdateCourseCommand{
			CourseID: "a", SortOrder: newSort(30), RequesterID: admin, RequesterRole: entities.RoleAdmin,
		})
		if err == nil || !strings.Contains(err.Error(), "Inglés desde cero") {
			t.Fatalf("expected error naming occupying course, got %v", err)
		}
	})

	t.Run("same number in a different tier group is free", func(t *testing.T) {
		repo := &sortOrderMockRepo{courses: []entities.Course{
			platformCourse("a", "Sabores y Conversaciones", entities.AccessTierFree, entities.ContentStatusPublished, 20),
			platformCourse("p", "Primeros Pasos en el Mundo Laboral", entities.AccessTierSubscription, entities.ContentStatusPublished, 30),
		}}
		handler := commands.NewUpdateCourseHandler(repo)
		updated, err := handler.Handle(context.Background(), commands.UpdateCourseCommand{
			CourseID: "a", SortOrder: newSort(30), RequesterID: admin, RequesterRole: entities.RoleAdmin,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if updated.SortOrder != 30 {
			t.Errorf("expected sort_order 30, got %d", updated.SortOrder)
		}
	})
}

func TestReorderCourses(t *testing.T) {
	admin := "admin-1"

	t.Run("swaps positions within the same group", func(t *testing.T) {
		repo := &sortOrderMockRepo{courses: []entities.Course{
			platformCourse("a", "Curso A", entities.AccessTierFree, entities.ContentStatusPublished, 10),
			platformCourse("b", "Curso B", entities.AccessTierFree, entities.ContentStatusPublished, 20),
		}}
		handler := commands.NewReorderCoursesHandler(repo)
		updated, err := handler.Handle(context.Background(), commands.ReorderCoursesCommand{
			Items: []commands.ReorderCourseItem{
				{ID: "b", SortOrder: 10},
				{ID: "a", SortOrder: 20},
			},
			RequesterID: admin, RequesterRole: entities.RoleAdmin,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if updated != 2 || repo.courses[0].SortOrder != 20 || repo.courses[1].SortOrder != 10 {
			t.Fatalf("expected swapped positions, got updated=%d courses=%+v", updated, repo.courses)
		}
	})

	t.Run("non-admin is rejected and nothing is persisted", func(t *testing.T) {
		repo := &sortOrderMockRepo{courses: []entities.Course{
			platformCourse("a", "Curso A", entities.AccessTierFree, entities.ContentStatusPublished, 10),
		}}
		handler := commands.NewReorderCoursesHandler(repo)
		_, err := handler.Handle(context.Background(), commands.ReorderCoursesCommand{
			Items:         []commands.ReorderCourseItem{{ID: "a", SortOrder: 50}},
			RequesterID:   "mod-1",
			RequesterRole: entities.RoleModerator,
		})
		if err == nil || len(repo.sortUpdates) != 0 {
			t.Fatalf("expected rejection without writes, got err=%v writes=%d", err, len(repo.sortUpdates))
		}
	})

	t.Run("duplicate position inside the batch is rejected", func(t *testing.T) {
		repo := &sortOrderMockRepo{courses: []entities.Course{
			platformCourse("a", "Curso A", entities.AccessTierFree, entities.ContentStatusPublished, 10),
			platformCourse("b", "Curso B", entities.AccessTierFree, entities.ContentStatusPublished, 20),
		}}
		handler := commands.NewReorderCoursesHandler(repo)
		_, err := handler.Handle(context.Background(), commands.ReorderCoursesCommand{
			Items: []commands.ReorderCourseItem{
				{ID: "a", SortOrder: 10},
				{ID: "b", SortOrder: 10},
			},
			RequesterID: admin, RequesterRole: entities.RoleAdmin,
		})
		if err == nil || len(repo.sortUpdates) != 0 {
			t.Fatalf("expected duplicate rejection without writes, got err=%v writes=%d", err, len(repo.sortUpdates))
		}
	})

	t.Run("position held by a course outside the batch is rejected", func(t *testing.T) {
		repo := &sortOrderMockRepo{courses: []entities.Course{
			platformCourse("a", "Curso A", entities.AccessTierFree, entities.ContentStatusPublished, 30),
			platformCourse("d", "Borrador ocupado", entities.AccessTierFree, entities.ContentStatusDraft, 10),
		}}
		handler := commands.NewReorderCoursesHandler(repo)
		_, err := handler.Handle(context.Background(), commands.ReorderCoursesCommand{
			Items:         []commands.ReorderCourseItem{{ID: "a", SortOrder: 10}},
			RequesterID:   admin,
			RequesterRole: entities.RoleAdmin,
		})
		if err == nil || !strings.Contains(err.Error(), "Borrador ocupado") || len(repo.sortUpdates) != 0 {
			t.Fatalf("expected conflict naming draft, got err=%v writes=%d", err, len(repo.sortUpdates))
		}
	})

	t.Run("teacher courses cannot be reordered", func(t *testing.T) {
		teacherID := "teacher-1"
		repo := &sortOrderMockRepo{courses: []entities.Course{
			{ID: "t", Title: "Curso Docente", OwnerType: entities.OwnerTypeTeacher, CreatedBy: &teacherID,
				AccessTier: entities.AccessTierCourse, Status: entities.ContentStatusPublished, SortOrder: 10},
		}}
		handler := commands.NewReorderCoursesHandler(repo)
		_, err := handler.Handle(context.Background(), commands.ReorderCoursesCommand{
			Items:         []commands.ReorderCourseItem{{ID: "t", SortOrder: 20}},
			RequesterID:   admin,
			RequesterRole: entities.RoleAdmin,
		})
		if err == nil || len(repo.sortUpdates) != 0 {
			t.Fatalf("expected platform-only rejection, got err=%v writes=%d", err, len(repo.sortUpdates))
		}
	})
}

func TestCreateCourseUsesNextSortOrder(t *testing.T) {
	repo := &sortOrderMockRepo{}
	handler := commands.NewCreateCourseHandler(repo)
	course, err := handler.Handle(context.Background(), commands.CreateCourseCommand{
		Title: "Curso Nuevo", Level: "A1", AccessTier: entities.AccessTierFree, AuthorID: "admin-1",
		OwnerType: entities.OwnerTypePlatform,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if course.SortOrder != 40 {
		t.Errorf("expected next sort_order 40 from repository, got %d", course.SortOrder)
	}
}

func teacherCourse(id, title, ownerID string, status entities.ContentStatus, sortOrder int) entities.Course {
	return entities.Course{
		ID: id, Title: title, OwnerType: entities.OwnerTypeTeacher, CreatedBy: &ownerID,
		AccessTier: entities.AccessTierCourse, PriceCents: 2000, Status: status, SortOrder: sortOrder,
	}
}

func TestUpdateCourseSortOrderTeacherSelfService(t *testing.T) {
	teacher := "teacher-1"
	newSort := func(v int) *int { return &v }

	t.Run("teacher reorders own published course without sending it to review", func(t *testing.T) {
		repo := &sortOrderMockRepo{courses: []entities.Course{
			teacherCourse("t1", "Inglés técnico", teacher, entities.ContentStatusPublished, 10),
		}}
		handler := commands.NewUpdateCourseHandler(repo)
		updated, err := handler.Handle(context.Background(), commands.UpdateCourseCommand{
			CourseID: "t1", SortOrder: newSort(30), RequesterID: teacher, RequesterRole: entities.RoleInstructor,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if updated.SortOrder != 30 {
			t.Errorf("expected sort_order 30, got %d", updated.SortOrder)
		}
		if updated.Status != entities.ContentStatusPublished {
			t.Errorf("expected status to stay published, got %s", updated.Status)
		}
	})

	t.Run("teacher cannot reorder another teacher's course", func(t *testing.T) {
		repo := &sortOrderMockRepo{courses: []entities.Course{
			teacherCourse("t1", "Curso ajeno", "teacher-2", entities.ContentStatusPublished, 10),
		}}
		handler := commands.NewUpdateCourseHandler(repo)
		_, err := handler.Handle(context.Background(), commands.UpdateCourseCommand{
			CourseID: "t1", SortOrder: newSort(30), RequesterID: teacher, RequesterRole: entities.RoleInstructor,
		})
		if err == nil {
			t.Fatalf("expected owner rejection, got nil")
		}
		if repo.courses[0].SortOrder != 10 {
			t.Errorf("rejected edit changed sort_order to %d", repo.courses[0].SortOrder)
		}
	})

	t.Run("occupied number inside own catalog names the holder", func(t *testing.T) {
		repo := &sortOrderMockRepo{courses: []entities.Course{
			teacherCourse("t1", "Inglés básico", teacher, entities.ContentStatusPublished, 10),
			teacherCourse("t2", "Inglés técnico", teacher, entities.ContentStatusPublished, 20),
		}}
		handler := commands.NewUpdateCourseHandler(repo)
		_, err := handler.Handle(context.Background(), commands.UpdateCourseCommand{
			CourseID: "t1", SortOrder: newSort(20), RequesterID: teacher, RequesterRole: entities.RoleInstructor,
		})
		if err == nil || !strings.Contains(err.Error(), "Inglés técnico") {
			t.Fatalf("expected error naming occupying course, got %v", err)
		}
	})
}

func TestReorderCoursesTeacherScope(t *testing.T) {
	teacher := "teacher-1"

	t.Run("teacher reorders own courses", func(t *testing.T) {
		repo := &sortOrderMockRepo{courses: []entities.Course{
			teacherCourse("t1", "Curso uno", teacher, entities.ContentStatusPublished, 10),
			teacherCourse("t2", "Curso dos", teacher, entities.ContentStatusPublished, 20),
		}}
		handler := commands.NewReorderCoursesHandler(repo)
		updated, err := handler.Handle(context.Background(), commands.ReorderCoursesCommand{
			Items: []commands.ReorderCourseItem{
				{ID: "t2", SortOrder: 10},
				{ID: "t1", SortOrder: 20},
			},
			RequesterID: teacher, RequesterRole: entities.RoleInstructor,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if updated != 2 || repo.courses[0].SortOrder != 20 || repo.courses[1].SortOrder != 10 {
			t.Fatalf("expected swapped positions, got updated=%d courses=%+v", updated, repo.courses)
		}
	})

	t.Run("teacher cannot reorder another teacher's course", func(t *testing.T) {
		repo := &sortOrderMockRepo{courses: []entities.Course{
			teacherCourse("t1", "Curso ajeno", "teacher-2", entities.ContentStatusPublished, 10),
		}}
		handler := commands.NewReorderCoursesHandler(repo)
		_, err := handler.Handle(context.Background(), commands.ReorderCoursesCommand{
			Items:         []commands.ReorderCourseItem{{ID: "t1", SortOrder: 20}},
			RequesterID:   teacher,
			RequesterRole: entities.RoleInstructor,
		})
		if err == nil || len(repo.sortUpdates) != 0 {
			t.Fatalf("expected rejection without writes, got err=%v writes=%d", err, len(repo.sortUpdates))
		}
	})

	t.Run("teacher cannot reorder platform courses", func(t *testing.T) {
		repo := &sortOrderMockRepo{courses: []entities.Course{
			platformCourse("a", "Curso A", entities.AccessTierFree, entities.ContentStatusPublished, 10),
		}}
		handler := commands.NewReorderCoursesHandler(repo)
		_, err := handler.Handle(context.Background(), commands.ReorderCoursesCommand{
			Items:         []commands.ReorderCourseItem{{ID: "a", SortOrder: 20}},
			RequesterID:   teacher,
			RequesterRole: entities.RoleInstructor,
		})
		if err == nil || len(repo.sortUpdates) != 0 {
			t.Fatalf("expected rejection without writes, got err=%v writes=%d", err, len(repo.sortUpdates))
		}
	})
}
