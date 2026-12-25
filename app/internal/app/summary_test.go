package app

import (
	"testing"

	"kindle-photo-frame/internal/settings"
)

func TestFormatIntervalWords(t *testing.T) {
	cases := map[int]string{
		5:    "5 min",
		15:   "15 min",
		59:   "59 min",
		60:   "1 h",
		90:   "1 h 30 min",
		180:  "3 h",
		360:  "6 h",
		720:  "12 h",
		1080: "18 h",
		1440: "24 h",
	}
	for in, want := range cases {
		if got := formatIntervalWords(in); got != want {
			t.Errorf("formatIntervalWords(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestScheduleSummary(t *testing.T) {
	st := settings.Defaults() // 15 min, start time off
	if got, want := scheduleSummary(st), "Photos will be shuffled every 15 min, counting from when the screensaver starts."; got != want {
		t.Errorf("off: %q, want %q", got, want)
	}
	st.IntervalMinutes = 60
	st.StartTimeEnabled = true
	st.StartTime = "08:00"
	if got, want := scheduleSummary(st), "Photos will be shuffled every 1 h, starting at 08:00."; got != want {
		t.Errorf("on: %q, want %q", got, want)
	}
	st.IntervalMinutes = 90
	st.StartTime = "06:45"
	if got, want := scheduleSummary(st), "Photos will be shuffled every 1 h 30 min, starting at 06:45."; got != want {
		t.Errorf("on 90: %q, want %q", got, want)
	}
}

// The web status summary must update wherever the settings change.
func TestStatusSummaryFollowsSettings(t *testing.T) {
	e := newTestEnv(t)
	want := func(w string) {
		t.Helper()
		if got := e.app.Status().Summary; got != w {
			t.Fatalf("summary = %q, want %q", got, w)
		}
	}
	want("Photos will be shuffled every 15 min, counting from when the screensaver starts.")

	e.app.adjustDuration(45) // 15 -> 60
	want("Photos will be shuffled every 1 h, counting from when the screensaver starts.")

	e.app.toggleStartTime() // on, 08:00
	want("Photos will be shuffled every 1 h, starting at 08:00.")

	e.app.adjustStartMinute(5) // 08:05
	want("Photos will be shuffled every 1 h, starting at 08:05.")

	e.app.adjustStartHour(1) // 09:05
	want("Photos will be shuffled every 1 h, starting at 09:05.")

	e.app.adjustDuration(30) // 60 -> 90
	want("Photos will be shuffled every 1 h 30 min, starting at 09:05.")

	// The menu model carries the same summary (it is what the Kindle redraws).
	model := e.app.buildCurrentMenu()
	var parts []string
	for _, it := range model.Items {
		if it.Style == styleText {
			parts = append(parts, it.Text)
		}
	}
	joined := ""
	for i, p := range parts {
		if i > 0 {
			joined += " "
		}
		joined += p
	}
	if !contains(joined, e.app.Status().Summary) {
		t.Fatalf("menu layout does not show the current summary; got text:\n%s", joined)
	}
	// Changing a setting from the web page updates it too.
	st := e.app.snapshot()
	st.IntervalMinutes = 15
	st.StartTimeEnabled = false
	status, err := e.app.SaveSettings(st)
	if err != nil {
		t.Fatal(err)
	}
	if status.Summary != "Photos will be shuffled every 15 min, counting from when the screensaver starts." {
		t.Fatalf("summary after web save = %q", status.Summary)
	}
}
