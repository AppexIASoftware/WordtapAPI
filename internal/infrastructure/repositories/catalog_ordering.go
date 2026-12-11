package repositories

// Priority free > course > subscription via FIELD() (varchar would sort alphabetically).
// Qualify joined columns, e.g. "lessons.access_tier".
func accessTierOrder(column string) string {
	return "FIELD(" + column + ", 'free', 'course', 'subscription')"
}
