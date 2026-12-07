package commands

import (
	"sync"
	"time"
)

// DailyBudget limits attempts within one API process and UTC day.
type DailyBudget struct {
	mu             sync.Mutex
	perStudent     int
	total          int
	day            int64
	used           int
	usedByStudent  map[string]int
}

func NewDailyBudget(perStudent, total int) *DailyBudget {
	return &DailyBudget{perStudent: perStudent, total: total}
}

func (b *DailyBudget) allow(student string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	day := time.Now().Unix() / 86400
	if b.day != day || b.usedByStudent == nil {
		b.day = day
		b.used = 0
		b.usedByStudent = make(map[string]int)
	}
	if b.used >= b.total || b.usedByStudent[student] >= b.perStudent {
		return false
	}
	b.used++
	b.usedByStudent[student]++
	return true
}
