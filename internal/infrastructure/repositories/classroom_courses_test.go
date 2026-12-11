package repositories

import (
	"reflect"
	"testing"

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

// Each classroom owns its order: the AssignedCourses sequence must survive
// even when it differs from catalog position or from CourseID.
func TestAssignedCourseIDsPreservesClassroomOrder(t *testing.T) {
	primary := "basico"
	assigned := "tecnico, basico, gratis"

	got := assignedCourseIDs(entities.Classroom{CourseID: &primary, AssignedCourses: &assigned})
	want := []string{"tecnico", "basico", "gratis"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("assignedCourseIDs() = %v; want %v", got, want)
	}
}

func TestAssignedCourseIDsFillsLegacyCourseID(t *testing.T) {
	primary := "legacy"
	assigned := "course-2,course-1"

	got := assignedCourseIDs(entities.Classroom{CourseID: &primary, AssignedCourses: &assigned})
	want := []string{"course-2", "course-1", "legacy"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("assignedCourseIDs() = %v; want %v", got, want)
	}
}
