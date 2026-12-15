package scheduler

import (
	"testing"
	"time"
)

func TestTakeDueIntervalKeepsSchedule(t *testing.T) {
	s := New()
	base := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	task := &task{name: "interval", interval: time.Second, next: base.Add(time.Second)}
	s.tasks[task.name] = task

	due := s.takeDue(base.Add(1500 * time.Millisecond))
	if len(due) != 1 {
		t.Fatalf("due = %#v", due)
	}
	if want := base.Add(2 * time.Second); !task.next.Equal(want) {
		t.Fatalf("next after first due = %s, want %s", task.next, want)
	}

	due = s.takeDue(base.Add(2600 * time.Millisecond))
	if len(due) != 1 {
		t.Fatalf("second due = %#v", due)
	}
	if want := base.Add(3 * time.Second); !task.next.Equal(want) {
		t.Fatalf("next after second due = %s, want %s", task.next, want)
	}
}
