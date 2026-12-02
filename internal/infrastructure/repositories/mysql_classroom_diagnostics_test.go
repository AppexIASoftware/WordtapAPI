package repositories

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/AppexIASoftware/WordtapAPI/internal/application/features/notificationdispatch"
	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

func TestResolveTargetClassroomCourses(t *testing.T) {
	primary := "course-a"
	csv := "course-a, course-b"
	cls := &entities.Classroom{CourseID: &primary, AssignedCourses: &csv}

	all, ok := resolveTargetClassroomCourses(cls, "")
	if !ok || !reflect.DeepEqual(all, []string{"course-a", "course-b"}) {
		t.Fatalf("unexpected all courses: ok=%v got=%v", ok, all)
	}

	scoped, ok := resolveTargetClassroomCourses(cls, "course-b")
	if !ok || !reflect.DeepEqual(scoped, []string{"course-b"}) {
		t.Fatalf("unexpected scoped courses: ok=%v got=%v", ok, scoped)
	}

	foreign, ok := resolveTargetClassroomCourses(cls, "course-z")
	if ok || len(foreign) != 0 {
		t.Fatalf("expected foreign course rejected, got ok=%v foreign=%v", ok, foreign)
	}
}

func TestFormatStumbleNote(t *testing.T) {
	got := formatStumbleNote("saber", 3, 8, 2, "Inglés básico")
	want := "saber · 3/8 fallos · 2 alumno(s) · Inglés básico"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestMatchesStumbleThreshold(t *testing.T) {
	// Mastered term (hasDifficult=0) with 38% historical fail rate must not appear in "Con dificultad" (-1).
	if matchesStumbleThreshold(38, 0, 1, -1) {
		t.Fatal("expected mastered 38% term excluded from difficult (-1) mode")
	}
	// Non-mastered difficult term (hasDifficult=1) with 33% fail rate must appear in "Con dificultad" (-1).
	if !matchesStumbleThreshold(33, 1, 1, -1) {
		t.Fatal("expected difficult 33% term included in difficult (-1) mode")
	}
	if !matchesStumbleThreshold(33, 1, 1, 20) || matchesStumbleThreshold(33, 1, 1, 40) {
		t.Fatal("unexpected threshold matching for 20% vs 40%")
	}
}

func TestClassroomDiagnosticsSQLQueries(t *testing.T) {
	state := &stubSQLState{}
	db := openStubMySQLGORM(t, state)
	repo := &MySQLClassroomRepository{db: db}

	primary := "course-1"
	cls := &entities.Classroom{
		ID:       "cls-1",
		CourseID: &primary,
		Enrollments: []entities.ClassroomEnrollment{
			{ID: "e-1", ClassroomID: "cls-1", StudentID: "stu-1"},
		},
	}

	if _, err := repo.ListDynamicStumbles(context.Background(), cls, "", 40); err != nil {
		t.Fatalf("ListDynamicStumbles failed: %v", err)
	}
	if _, err := repo.FindStrugglingStudentIDs(context.Background(), cls, []string{"stu-1"}, []notificationdispatch.ReinforceTermInput{{ItemID: "cb-1", Term: "know"}}); err != nil {
		t.Fatalf("FindStrugglingStudentIDs failed: %v", err)
	}

	joined := strings.Join(state.queries, "\n")
	if !strings.Contains(joined, "classroom_enrollments") {
		t.Fatalf("expected classroom_enrollments query, got:\n%s", joined)
	}
	if !strings.Contains(joined, "user_vocabularies uv") {
		t.Fatalf("expected user_vocabularies query, got:\n%s", joined)
	}
}
