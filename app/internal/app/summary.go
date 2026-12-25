package app

import (
	"fmt"

	"kindle-photo-frame/internal/settings"
)

// formatIntervalWords renders an interval in minutes as "15 min", "1 h" or
// "1 h 30 min".
func formatIntervalWords(minutes int) string {
	if minutes < 60 {
		return fmt.Sprintf("%d min", minutes)
	}
	h, m := minutes/60, minutes%60
	if m == 0 {
		return fmt.Sprintf("%d h", h)
	}
	return fmt.Sprintf("%d h %d min", h, m)
}

// scheduleSummary describes what the screensaver will do with the current
// settings, in one line. It is rebuilt from the settings on every menu redraw
// and returned in the web page status, so it always matches the settings.
func scheduleSummary(st settings.Settings) string {
	if st.StartTimeEnabled {
		return fmt.Sprintf("Photos will be shuffled every %s, starting at %s.",
			formatIntervalWords(st.IntervalMinutes), st.StartTime)
	}
	return fmt.Sprintf("Photos will be shuffled every %s, counting from when the screensaver starts.",
		formatIntervalWords(st.IntervalMinutes))
}
