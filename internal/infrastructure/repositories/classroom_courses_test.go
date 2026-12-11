package repositories

import (
	"reflect"
	"testing"
	"time"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

func TestAssignedCourseIDs(t *testing.T) {
	primary := "course-1"
	assigned := "course-1, course-2, ,course-2,course-3"
	got := assignedCourseIDs(entities.Classroom{CourseID: &primary, AssignedCourses: &assigned})
	want := []string{"course-1", "course-2", "course-3"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("assignedCourseIDs() = %v; want %v", got, want)
	}
}

func TestSortCoursesByCatalogOrder(t *testing.T) {
	at := func(day int) time.Time { return time.Date(2026, time.October, day, 0, 0, 0, 0, time.UTC) }
	// Input order mirrors a classroom's assigned order (tecnico first), which
	// must not survive: catalog position wins (tier, then sort_order).
	courses := []entities.Course{
		{ID: "tecnico", AccessTier: entities.AccessTierCourse, SortOrder: 30, CreatedAt: at(6)},
		{ID: "basico", AccessTier: entities.AccessTierCourse, SortOrder: 20, CreatedAt: at(18)},
		{ID: "prueba", AccessTier: entities.AccessTierCourse, SortOrder: 10, CreatedAt: at(13)},
		{ID: "pro", AccessTier: entities.AccessTierSubscription, SortOrder: 10, CreatedAt: at(29)},
		{ID: "gratis", AccessTier: entities.AccessTierFree, SortOrder: 40, CreatedAt: at(1)},
	}

	sortCoursesByCatalogOrder(courses)

	got := make([]string, 0, len(courses))
	for _, course := range courses {
		got = append(got, course.ID)
	}
	want := []string{"gratis", "prueba", "basico", "tecnico", "pro"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("sortCoursesByCatalogOrder() = %v; want %v", got, want)
	}
}
