package repositories

import (
	"sort"

	"github.com/AppexIASoftware/WordtapAPI/internal/domain/entities"
)

// Priority free > course > subscription via FIELD() (varchar would sort alphabetically).
// Qualify joined columns, e.g. "lessons.access_tier".
func accessTierOrder(column string) string {
	return "FIELD(" + column + ", 'free', 'course', 'subscription')"
}

// accessTierRank is the in-memory equivalent of accessTierOrder for slices
// that were already loaded (for example, a classroom's resolved courses).
func accessTierRank(tier entities.AccessTier) int {
	switch tier {
	case entities.AccessTierFree:
		return 0
	case entities.AccessTierCourse:
		return 1
	case entities.AccessTierSubscription:
		return 2
	default:
		return 3
	}
}

// sortCoursesByCatalogOrder stable-sorts courses in place by catalog
// position: access-tier group, then sort_order, then creation time.
func sortCoursesByCatalogOrder(courses []entities.Course) {
	sort.SliceStable(courses, func(i, j int) bool {
		a, b := courses[i], courses[j]
		if rankA, rankB := accessTierRank(a.AccessTier), accessTierRank(b.AccessTier); rankA != rankB {
			return rankA < rankB
		}
		if a.SortOrder != b.SortOrder {
			return a.SortOrder < b.SortOrder
		}
		return a.CreatedAt.Before(b.CreatedAt)
	})
}
