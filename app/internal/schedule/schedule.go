// Package schedule computes when the next photo change is due.
package schedule

import "time"

// Guard is how far in the future a change must be so the Kindle has time to
// fall asleep before the alarm fires.
const Guard = 2 * time.Minute

// Schedule describes the change cadence of one screensaver run.
//
// When start time is off, changes are one interval after Start and one interval
// after the previous due time. When start time is on, changes are due at the
// anchor (the start clock time on the day the run started) plus whole multiples
// of the interval, never before the anchor.
type Schedule struct {
	Interval    time.Duration
	StartTimeOn bool
	Hour        int
	Min         int
	anchor      time.Time
}

// New creates the schedule for a run that starts at now.
func New(now time.Time, interval time.Duration, startEnabled bool, hour, min int) *Schedule {
	s := &Schedule{
		Interval:    interval,
		StartTimeOn: startEnabled,
		Hour:        hour,
		Min:         min,
	}
	if startEnabled {
		s.anchor = time.Date(now.Year(), now.Month(), now.Day(), hour, min, 0, 0, now.Location())
	}
	return s
}

// wall strips the monotonic clock reading. The monotonic clock stops while the
// Kindle is suspended, so all times that cross a sleep must be wall-clock times
// (a wake 90 seconds later would otherwise look like one second).
func wall(t time.Time) time.Time { return t.Round(0) }

// slotOnOrAfter returns the first anchor + k*interval (k >= 0) at or after earliest.
func slotOnOrAfter(anchor time.Time, interval time.Duration, earliest time.Time) time.Time {
	earliest = wall(earliest)
	if !earliest.After(anchor) {
		return anchor
	}
	elapsed := earliest.Sub(anchor)
	k := elapsed / interval
	if elapsed%interval != 0 {
		k++
	}
	return anchor.Add(k * interval)
}

// First returns when the first photo change is due for a run starting at start.
func (s *Schedule) First(start time.Time) time.Time {
	start = wall(start)
	if !s.StartTimeOn {
		return start.Add(s.Interval)
	}
	return slotOnOrAfter(s.anchor, s.Interval, start.Add(Guard))
}

// Next returns when the change after prevDue is due, given the current time now.
// prevDue is always a time this schedule returned earlier in the same run.
func (s *Schedule) Next(prevDue, now time.Time) time.Time {
	prevDue = wall(prevDue)
	now = wall(now)
	if !s.StartTimeOn {
		c := prevDue.Add(s.Interval)
		if !c.After(now) {
			// The device missed the due time (clock jump, long stall): count
			// a fresh interval from now.
			c = now.Add(s.Interval)
		}
		return c
	}
	earliest := now.Add(Guard)
	if next := prevDue.Add(s.Interval); next.After(earliest) {
		earliest = next
	}
	return slotOnOrAfter(s.anchor, s.Interval, earliest)
}
