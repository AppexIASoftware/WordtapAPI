package queries

import (
	"testing"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

func courseFixture(id, level string, lessons ...entities.Lesson) entities.Course {
	return entities.Course{ID: id, Level: level, Lessons: lessons}
}

func lessonFixture(id, title string, tier entities.AccessTier) entities.Lesson {
	return entities.Lesson{ID: id, Title: title, AccessTier: tier}
}

func TestMasteryTreatsEmptyLevelAsMastered(t *testing.T) {
	if got := (levelProgress{}).mastery(); got != 1 {
		t.Fatalf("empty level mastery = %v, want 1", got)
	}
	if got := (levelProgress{total: 5, completed: 4}).mastery(); got < ProgressionThreshold {
		t.Fatalf("4/5 mastery = %v, want >= %v", got, ProgressionThreshold)
	}
	if got := (levelProgress{total: 5, completed: 3}).mastery(); got >= ProgressionThreshold {
		t.Fatalf("3/5 mastery = %v, want < %v", got, ProgressionThreshold)
	}
}

func TestBuildLevelProgressCountsOnlyFreeLessons(t *testing.T) {
	courses := []entities.Course{
		courseFixture("c-a1", "A1",
			lessonFixture("l1", "Uno", entities.AccessTierFree),
			lessonFixture("l2", "Dos", entities.AccessTierFree),
			lessonFixture("l3", "Pro", entities.AccessTierSubscription),
		),
	}

	byRank := buildLevelProgress(courses, map[string]struct{}{"l1": {}, "l3": {}})

	if byRank[1].total != 2 {
		t.Fatalf("A1 total = %d, want 2 (subscription lessons excluded)", byRank[1].total)
	}
	if byRank[1].completed != 1 {
		t.Fatalf("A1 completed = %d, want 1", byRank[1].completed)
	}
}

func TestBlockingLevelOpensNextLevelAtThreshold(t *testing.T) {
	almost := map[int]levelProgress{1: {total: 5, completed: 4}}
	if blocker, blocked := blockingLevel(2, almost); blocked {
		t.Fatalf("A2 blocked at %d, want unlocked at 80%%", blocker)
	}

	short := map[int]levelProgress{1: {total: 5, completed: 3}}
	blocker, blocked := blockingLevel(2, short)
	if !blocked || blocker != 1 {
		t.Fatalf("A2 blocker = (%d, %v), want (1, true)", blocker, blocked)
	}
}

func TestBlockingLevelIgnoresLevelsWithoutFreeContent(t *testing.T) {
	byRank := map[int]levelProgress{1: {total: 2, completed: 2}}
	if _, blocked := blockingLevel(4, byRank); blocked {
		t.Fatal("B2 should stay unlocked when A2 and B1 have no free lessons")
	}
}

func TestApplyLessonChainLocksLessonsAfterUncompletedFreeLesson(t *testing.T) {
	lessons := []entities.Lesson{
		lessonFixture("l1", "Primera", entities.AccessTierFree),
		lessonFixture("l2", "Segunda", entities.AccessTierFree),
		lessonFixture("l3", "Tercera", entities.AccessTierFree),
	}

	locks := make(map[string]LockStateDTO)
	applyLessonChain(lessons, map[string]struct{}{"l1": {}}, locks)

	if _, locked := locks["l1"]; locked {
		t.Fatal("first lesson must never be progression-locked")
	}
	if _, locked := locks["l2"]; locked {
		t.Fatal("l2 must be unlocked once the previous lesson is completed")
	}
	if lock, locked := locks["l3"]; !locked || lock.Requires != "Segunda" {
		t.Fatalf("l3 lock = %+v, want requires Segunda", lock)
	}
}

func TestApplyLessonChainIgnoresNonFreeLessons(t *testing.T) {
	lessons := []entities.Lesson{
		lessonFixture("l1", "Primera", entities.AccessTierFree),
		lessonFixture("pro", "Premium", entities.AccessTierSubscription),
		lessonFixture("l2", "Segunda", entities.AccessTierFree),
	}

	locks := make(map[string]LockStateDTO)
	applyLessonChain(lessons, map[string]struct{}{"l1": {}}, locks)

	if _, locked := locks["pro"]; locked {
		t.Fatal("subscription lessons belong to the entitlement gate, not the chain")
	}
	if _, locked := locks["l2"]; locked {
		t.Fatal("a pro lesson must not block the free chain")
	}
}

func TestReachedLevelAdvancesOnlyWithMastery(t *testing.T) {
	if got := reachedLevel(map[int]levelProgress{1: {total: 2, completed: 2}}); got != 2 {
		t.Fatalf("reachedLevel = %d, want 2", got)
	}
	if got := reachedLevel(map[int]levelProgress{1: {total: 4, completed: 1}}); got != 1 {
		t.Fatalf("reachedLevel = %d, want 1", got)
	}
}

func TestLevelLabelsRoundTrip(t *testing.T) {
	for rank := 1; rank <= 6; rank++ {
		label := entities.LevelLabel(rank)
		gotRank, ok := entities.LevelRank(label)
		if !ok || gotRank != rank {
			t.Fatalf("LevelRank(%q) = (%d, %v), want (%d, true)", label, gotRank, ok, rank)
		}
	}
	if _, ok := entities.LevelRank("beginner"); !ok {
		t.Fatal("legacy 'beginner' alias must keep a rank")
	}
}

func TestApplyCourseChainLocksNextCourseUntilPreviousCompleted(t *testing.T) {
	c1 := courseFixture("c-1", "A1",
		lessonFixture("l1", "Lección 1", entities.AccessTierFree),
		lessonFixture("l2", "Lección 2", entities.AccessTierFree),
	)
	c1.Title = "Comunícate en tus Primeros Viajes"
	c1.AccessTier = entities.AccessTierFree

	c2 := courseFixture("c-2", "A1", lessonFixture("l3", "Lección 3", entities.AccessTierFree))
	c2.Title = "prueba curso"
	c2.AccessTier = entities.AccessTierFree

	c3 := courseFixture("c-3", "A1", lessonFixture("l4", "Lección 4", entities.AccessTierFree))
	c3.Title = "Sabores y Conversaciones"
	c3.AccessTier = entities.AccessTierFree

	// Only 1/2 lessons completed in c1: c2 and c3 must be locked.
	state := &CatalogUnlockStateDTO{
		Courses: make(map[string]LockStateDTO),
		Lessons: make(map[string]LockStateDTO),
	}
	applyCourseChain([]entities.Course{c1, c2, c3}, map[string]struct{}{"l1": {}}, state)

	if _, locked := state.Courses["c-1"]; locked {
		t.Fatal("first free course must stay unlocked")
	}
	if lock, locked := state.Courses["c-2"]; !locked || lock.Requires != c1.Title {
		t.Fatalf("c-2 lock = %+v, want requires %q", lock, c1.Title)
	}
	if lock, locked := state.Courses["c-3"]; !locked || lock.Requires != c2.Title {
		t.Fatalf("c-3 lock = %+v, want requires %q", lock, c2.Title)
	}

	// Complete c1 (l1 + l2): c2 opens, c3 stays locked until c2 is completed.
	stateUnlocked := &CatalogUnlockStateDTO{
		Courses: make(map[string]LockStateDTO),
		Lessons: make(map[string]LockStateDTO),
	}
	applyCourseChain([]entities.Course{c1, c2, c3}, map[string]struct{}{"l1": {}, "l2": {}}, stateUnlocked)
	if _, locked := stateUnlocked.Courses["c-2"]; locked {
		t.Fatal("c-2 should unlock once c-1 is 100% completed")
	}
	if _, locked := stateUnlocked.Courses["c-3"]; !locked {
		t.Fatal("c-3 should stay locked while c-2 is uncompleted")
	}
}

func TestApplyCourseChainNeverLocksStartedCourse(t *testing.T) {
	c1 := courseFixture("c-1", "A1",
		lessonFixture("l1", "Lección 1", entities.AccessTierFree),
		lessonFixture("l2", "Lección 2", entities.AccessTierFree),
	)
	c1.Title = "Inglés desde cero"
	c1.AccessTier = entities.AccessTierFree

	c2 := courseFixture("c-2", "A1",
		lessonFixture("l3", "Lección 3", entities.AccessTierFree),
		lessonFixture("l4", "Lección 4", entities.AccessTierFree),
	)
	c2.Title = "Comunícate en tus Primeros Viajes"
	c2.AccessTier = entities.AccessTierFree

	c3 := courseFixture("c-3", "A1", lessonFixture("l5", "Lección 5", entities.AccessTierFree))
	c3.Title = "Sabores y Conversaciones"
	c3.AccessTier = entities.AccessTierFree

	// c1 is incomplete (l2 pending) but the learner already started c2 (l3 done):
	// c2 must stay unlocked while c3 remains gated by the unfinished c2.
	state := &CatalogUnlockStateDTO{
		Courses: make(map[string]LockStateDTO),
		Lessons: make(map[string]LockStateDTO),
	}
	applyCourseChain([]entities.Course{c1, c2, c3}, map[string]struct{}{"l1": {}, "l3": {}}, state)

	if _, locked := state.Courses["c-2"]; locked {
		t.Fatal("a started course must never be progression-locked by the chain")
	}
	if lock, locked := state.Courses["c-3"]; !locked || lock.Requires != c2.Title {
		t.Fatalf("c-3 lock = %+v, want requires %q", lock, c2.Title)
	}
}

func TestApplyCourseChainIgnoresEmptyOrNonFreeCourses(t *testing.T) {
	c1 := courseFixture("c-1", "A1", lessonFixture("l1", "Uno", entities.AccessTierFree))
	c1.Title = "Curso 1"
	c1.AccessTier = entities.AccessTierFree

	emptyCourse := courseFixture("c-empty", "A1")
	emptyCourse.Title = "Vacío"
	emptyCourse.AccessTier = entities.AccessTierFree

	premium := courseFixture("c-pro", "A1", lessonFixture("l-pro", "Pro", entities.AccessTierSubscription))
	premium.Title = "Premium"
	premium.AccessTier = entities.AccessTierSubscription

	c2 := courseFixture("c-2", "A1", lessonFixture("l2", "Dos", entities.AccessTierFree))
	c2.Title = "Curso 2"
	c2.AccessTier = entities.AccessTierFree

	state := &CatalogUnlockStateDTO{
		Courses: make(map[string]LockStateDTO),
		Lessons: make(map[string]LockStateDTO),
	}
	applyCourseChain([]entities.Course{c1, emptyCourse, premium, c2}, map[string]struct{}{"l1": {}}, state)
	if _, locked := state.Courses["c-2"]; locked {
		t.Fatal("empty or subscription courses must not block the following free course")
	}
}
