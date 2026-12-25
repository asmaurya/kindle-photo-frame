package schedule

import (
	"strings"
	"testing"
	"time"
)

func at(y int, mo time.Month, d, h, mi int) time.Time {
	return time.Date(y, mo, d, h, mi, 0, 0, time.Local)
}

func TestOffModeFirstAndNext(t *testing.T) {
	s := New(at(2026, 12, 25, 10, 0), 15*time.Minute, false, 8, 0)
	now := at(2026, 12, 25, 10, 0)
	first := s.First(now)
	if want := at(2026, 12, 25, 10, 15); !first.Equal(want) {
		t.Fatalf("First = %v, want %v", first, want)
	}
	// No drift: next is due + interval, not now + interval, even if now is 20 s late.
	next := s.Next(first, first.Add(20*time.Second))
	if want := at(2026, 12, 25, 10, 30); !next.Equal(want) {
		t.Fatalf("Next = %v, want %v", next, want)
	}
	// Several steps keep exact multiples of the interval.
	due := first
	for i := 2; i <= 8; i++ {
		due = s.Next(due, due.Add(45*time.Second))
		want := at(2026, 12, 25, 10, 0).Add(time.Duration(i) * 15 * time.Minute)
		if !due.Equal(want) {
			t.Fatalf("step %d: %v, want %v", i, due, want)
		}
	}
}

func TestOffModeMissedDueCountsFromNow(t *testing.T) {
	s := New(at(2026, 12, 25, 10, 0), 15*time.Minute, false, 8, 0)
	prev := at(2026, 12, 25, 10, 15)
	now := at(2026, 12, 25, 11, 0) // far past prev+interval
	if got, want := s.Next(prev, now), now.Add(15*time.Minute); !got.Equal(want) {
		t.Fatalf("Next = %v, want %v", got, want)
	}
}

func TestOnModeBeforeAnchorGivesAnchor(t *testing.T) {
	s := New(at(2026, 12, 25, 7, 0), 15*time.Minute, true, 8, 0)
	first := s.First(at(2026, 12, 25, 7, 0))
	if want := at(2026, 12, 25, 8, 0); !first.Equal(want) {
		t.Fatalf("First = %v, want %v", first, want)
	}
}

func TestOnModeAnchorWithinGuardWaitsForNextSlot(t *testing.T) {
	// Start at 07:59 with start time 08:00: 08:00 is 1 minute away, inside the guard.
	s := New(at(2026, 12, 25, 7, 59), 15*time.Minute, true, 8, 0)
	first := s.First(at(2026, 12, 25, 7, 59))
	if want := at(2026, 12, 25, 8, 15); !first.Equal(want) {
		t.Fatalf("First = %v, want %v", first, want)
	}
}

func TestOnModeAnchorExactlyGuardAway(t *testing.T) {
	// 07:58: 08:00 is exactly the guard away, so 08:00 is valid.
	s := New(at(2026, 12, 25, 7, 58), 15*time.Minute, true, 8, 0)
	first := s.First(at(2026, 12, 25, 7, 58))
	if want := at(2026, 12, 25, 8, 0); !first.Equal(want) {
		t.Fatalf("First = %v, want %v", first, want)
	}
}

func TestOnModeAnchorPassedGivesNextSlot(t *testing.T) {
	now := at(2026, 12, 25, 10, 14)
	s := New(now, 15*time.Minute, true, 8, 0)
	if got, want := s.First(now), at(2026, 12, 25, 10, 30); !got.Equal(want) {
		t.Fatalf("First = %v, want %v", got, want)
	}
	now = at(2026, 12, 25, 10, 15)
	s = New(now, 15*time.Minute, true, 8, 0)
	if got, want := s.First(now), at(2026, 12, 25, 10, 30); !got.Equal(want) {
		t.Fatalf("exactly on a slot: First = %v, want %v", got, want)
	}
	now = at(2026, 12, 25, 10, 13)
	s = New(now, 15*time.Minute, true, 8, 0)
	if got, want := s.First(now), at(2026, 12, 25, 10, 15); !got.Equal(want) {
		t.Fatalf("2-minute guard boundary: First = %v, want %v", got, want)
	}
}

func TestOnModeNextStaysOnGrid(t *testing.T) {
	s := New(at(2026, 12, 25, 10, 14), 15*time.Minute, true, 8, 0)
	due := at(2026, 12, 25, 10, 30)
	// Woken 8 s late: next is 10:45, on the grid.
	next := s.Next(due, due.Add(8*time.Second))
	if want := at(2026, 12, 25, 10, 45); !next.Equal(want) {
		t.Fatalf("Next = %v, want %v", next, want)
	}
}

func TestOnModeNextWhenLateSkipsToNextValidSlot(t *testing.T) {
	s := New(at(2026, 12, 25, 10, 0), 15*time.Minute, true, 8, 0)
	due := at(2026, 12, 25, 10, 15)
	// Device woke late: now is 10:43, so the next valid grid slot is 10:45.
	got := s.Next(due, at(2026, 12, 25, 10, 43))
	if want := at(2026, 12, 25, 10, 45); !got.Equal(want) {
		t.Fatalf("Next = %v, want %v", got, want)
	}
	// now is 10:44: 10:45 is inside the guard, so 11:00 is the next valid slot.
	got = s.Next(due, at(2026, 12, 25, 10, 44))
	if want := at(2026, 12, 25, 11, 0); !got.Equal(want) {
		t.Fatalf("Next = %v, want %v", got, want)
	}
}

func TestOnModeGridContinuesPastMidnight(t *testing.T) {
	s := New(at(2026, 12, 25, 21, 0), 15*time.Minute, true, 8, 0)
	due := at(2026, 12, 26, 0, 0)
	next := s.Next(due, due.Add(10*time.Second))
	if want := at(2026, 12, 26, 0, 15); !next.Equal(want) {
		t.Fatalf("Next = %v, want %v", next, want)
	}
	// 25-minute interval (does not divide a day): the grid anchored on the start
	// day keeps advancing 25 minutes at a time across midnight.
	s2 := New(at(2026, 12, 25, 22, 0), 25*time.Minute, true, 8, 0)
	due = at(2026, 12, 25, 23, 50) // 08:00 + 38*25m = 23:50
	next = s2.Next(due, due.Add(5*time.Second))
	if want := at(2026, 12, 26, 0, 15); !next.Equal(want) {
		t.Fatalf("25-min grid: Next = %v, want %v", next, want)
	}
}

func TestOnModeWithinGuardWhenStartingBeforeAnchorByInterval(t *testing.T) {
	// 07:45 start time, now 07:00: anchor is 07:45, 45 min away.
	s := New(at(2026, 12, 25, 7, 0), 10*time.Minute, true, 7, 45)
	if got, want := s.First(at(2026, 12, 25, 7, 0)), at(2026, 12, 25, 7, 45); !got.Equal(want) {
		t.Fatalf("First = %v, want %v", got, want)
	}
}

func TestResultsAreWallClockTimes(t *testing.T) {
	// Times that cross a suspend must not carry Go's monotonic reading, which
	// stops during suspend. time.Now() carries one; String() shows it as "m=".
	now := time.Now()
	if !strings.Contains(now.String(), "m=") {
		t.Skip("time.Now() has no monotonic reading on this platform")
	}
	for _, on := range []bool{false, true} {
		s := New(now, 15*time.Minute, on, 8, 0)
		first := s.First(now)
		if strings.Contains(first.String(), "m=") {
			t.Fatalf("startOn=%v: First returned a monotonic time: %v", on, first)
		}
		next := s.Next(first, now)
		if strings.Contains(next.String(), "m=") {
			t.Fatalf("startOn=%v: Next returned a monotonic time: %v", on, next)
		}
		// A wake up to 10 minutes "late" by wall clock must still advance.
		later := first.Add(10 * time.Minute)
		next2 := s.Next(first, later)
		if !next2.After(later) {
			t.Fatalf("startOn=%v: Next did not advance after a late wake: %v <= %v", on, next2, later)
		}
	}
}

func TestIntervalPreserved(t *testing.T) {
	for _, m := range []int{5, 60, 180, 360, 720, 1080, 1440} {
		s := New(at(2026, 12, 25, 10, 0), time.Duration(m)*time.Minute, false, 8, 0)
		now := at(2026, 12, 25, 10, 0)
		if got, want := s.First(now), now.Add(time.Duration(m)*time.Minute); !got.Equal(want) {
			t.Fatalf("interval %d: First = %v want %v", m, got, want)
		}
	}
}
