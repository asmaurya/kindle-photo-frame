package app

import (
	"fmt"
	"image"
	"strings"
	"testing"

	"kindle-photo-frame/internal/settings"
)

var screenSizes = []struct {
	name   string
	w, h   int
	margin int
}{
	{"pw2-758x1024", 758, 1024, scaledSize(uiScale(758), 28)},
	{"pw3-1072x1448", 1072, 1448, scaledSize(uiScale(1072), 28)},
}

func fullModel(w, h int, startOn bool) menuModel {
	st := settings.Defaults()
	st.StartTimeEnabled = startOn
	return menuModel{
		Width:            w,
		Height:           h,
		Address:          "http://192.168.1.50:8080",
		Folder:           "/mnt/us/pics",
		PhotoCount:       14,
		LightLevel:       12,
		LightMax:         24,
		IntervalMinutes:  15,
		StartTimeEnabled: startOn,
		StartTime:        "08:00",
		Status:           "Downloaded: beach-kindle.jpg",
		Summary:          scheduleSummary(st),
	}
}

func TestMenuLayoutFitsScreenBothModesAndSizes(t *testing.T) {
	for _, sc := range screenSizes {
		for _, startOn := range []bool{false, true} {
			m := fullModel(sc.w, sc.h, startOn)
			l := buildMenu(m, sc.w, sc.h)
			screen := image.Rect(0, 0, sc.w, sc.h)
			for _, it := range l.Items {
				if it.Rect.Empty() {
					t.Fatalf("%s startOn=%v: empty rect for %q", sc.name, startOn, it.Text)
				}
				if !it.Rect.In(screen) {
					t.Fatalf("%s startOn=%v: %q at %v outside screen", sc.name, startOn, it.Text, it.Rect)
				}
				if it.Rect.Min.X < sc.margin-1 || it.Rect.Max.X > sc.w-sc.margin+1 {
					t.Fatalf("%s startOn=%v: %q (%v) outside the side margins", sc.name, startOn, it.Text, it.Rect)
				}
			}
			// The start button must be present, full width, prominently tall.
			var startRect image.Rectangle
			found := false
			for _, b := range l.Buttons() {
				if b.ID == wStart {
					startRect = b.Rect
					found = true
				}
			}
			if !found {
				t.Fatalf("%s startOn=%v: start button missing", sc.name, startOn)
			}
			if want := sc.w - 2*sc.margin; startRect.Dx() != want {
				t.Fatalf("%s startOn=%v: start button width %d, want %d", sc.name, startOn, startRect.Dx(), want)
			}
			if minH := scaledSize(uiScale(sc.w), 66); startRect.Dy() < minH {
				t.Fatalf("%s startOn=%v: start button only %d px tall, want >= %d", sc.name, startOn, startRect.Dy(), minH)
			}
			if labelOf(l, wStart) != "Start screensaver and sleep" {
				t.Fatalf("%s startOn=%v: start label %q", sc.name, startOn, labelOf(l, wStart))
			}
			// Everything, including the status, must end above the bottom edge.
			bottom := 0
			for _, it := range l.Items {
				if it.Rect.Max.Y > bottom {
					bottom = it.Rect.Max.Y
				}
			}
			if bottom > sc.h-8 {
				t.Fatalf("%s startOn=%v: layout bottom %d reaches past screen height %d", sc.name, startOn, bottom, sc.h)
			}
		}
	}
}

func labelOf(l menuLayout, id widgetID) string {
	for _, it := range l.Items {
		if it.ID == id {
			return it.Text
		}
	}
	return ""
}

func TestMenuLayoutHasAllButtons(t *testing.T) {
	for _, sc := range screenSizes {
		l := buildMenu(fullModel(sc.w, sc.h, true), sc.w, sc.h)
		want := []widgetID{
			wLightDown, wLightUp, wHoursDown, wHoursUp, wMinutesDown, wMinutesUp,
			wStartTimeToggle, wStartHourDown, wStartHourUp, wStartMinDown, wStartMinUp,
			wFolder, wStart, wReshuffle, wDownload, wExit,
		}
		for _, id := range want {
			if labelOf(l, id) == "" {
				t.Errorf("%s: widget %d missing from layout", sc.name, id)
			}
		}
		if got := labelOf(l, wStartHourDown); labelOf(l, wStartHourUp) == "" || got == "" {
			t.Errorf("%s: start-time hour stepper missing", sc.name)
		}
		// With start time off, the time steppers are not shown.
		off := buildMenu(fullModel(sc.w, sc.h, false), sc.w, sc.h)
		for _, id := range []widgetID{wStartHourDown, wStartHourUp, wStartMinDown, wStartMinUp} {
			if labelOf(off, id) != "" {
				t.Errorf("%s: start-time stepper %d shown while start time is off", sc.name, id)
			}
		}
	}
}

func TestMenuButtonsDoNotOverlapAndAreTappableSize(t *testing.T) {
	for _, sc := range screenSizes {
		for _, startOn := range []bool{false, true} {
			l := buildMenu(fullModel(sc.w, sc.h, startOn), sc.w, sc.h)
			btns := l.Buttons()
			minSide := scaledSize(uiScale(sc.w), 44)
			for i := range btns {
				if btns[i].Rect.Dy() < minSide || btns[i].Rect.Dx() < minSide {
					t.Errorf("%s startOn=%v: button %q too small: %v", sc.name, startOn, btns[i].Text, btns[i].Rect)
				}
				for j := i + 1; j < len(btns); j++ {
					if btns[i].Rect.Overlaps(btns[j].Rect) {
						t.Errorf("%s startOn=%v: %q %v overlaps %q %v", sc.name, startOn, btns[i].Text, btns[i].Rect, btns[j].Text, btns[j].Rect)
					}
				}
			}
			// Non-button items must not overlap tappable buttons either
			// (text accidentally drawn across a button).
			for _, it := range l.Items {
				if it.ID != wNone {
					continue
				}
				for _, b := range btns {
					if it.Rect.Overlaps(b.Rect) {
						t.Errorf("%s startOn=%v: text %q %v overlaps button %q %v", sc.name, startOn, it.Text, it.Rect, b.Text, b.Rect)
					}
				}
			}
		}
	}
}

func TestMenuShowsWifiIndicator(t *testing.T) {
	for _, sc := range screenSizes {
		screen := image.Rect(0, 0, sc.w, sc.h)
		for _, level := range []int{0, 1, 2} {
			m := fullModel(sc.w, sc.h, false)
			m.Wifi = level
			l := buildMenu(m, sc.w, sc.h)
			icon, label := false, false
			for _, it := range l.Items {
				if it.Style == styleWifiIcon {
					icon = true
					if it.Level != level {
						t.Errorf("%s: icon level %d, want %d", sc.name, it.Level, level)
					}
					if !it.Rect.In(screen) || it.Rect.Min.Y > sc.h/8 {
						t.Errorf("%s: wifi icon not at the top of the screen: %v", sc.name, it.Rect)
					}
				}
				if it.Text == wifiLabel(level) {
					label = true
					if !it.AlignRight || !it.Rect.In(screen) {
						t.Errorf("%s: wifi label badly placed: %+v", sc.name, it)
					}
				}
			}
			if !icon || !label {
				t.Fatalf("%s: wifi indicator missing for level %d (icon=%v label=%v)", sc.name, level, icon, label)
			}
		}
	}
	if wifiLabel(0) != "Wi-Fi: off" || wifiLabel(1) != "Wi-Fi: reconnecting…" || wifiLabel(2) != "Wi-Fi: connected" {
		t.Fatal("unexpected wifi labels")
	}
}

func TestMenuHitTesting(t *testing.T) {
	for _, sc := range screenSizes {
		l := buildMenu(fullModel(sc.w, sc.h, true), sc.w, sc.h)
		for _, b := range l.Buttons() {
			c := b.Rect.Min.Add(b.Rect.Max).Div(2)
			got := l.Hit(c)
			if b.Disabled {
				if got != wNone {
					t.Errorf("%s: disabled button %q is still tappable (hits %d)", sc.name, b.Text, got)
				}
				continue
			}
			if got != b.ID {
				t.Errorf("%s: centre of %q hits %d, want %d", sc.name, b.Text, got, b.ID)
			}
		}
		if got := l.Hit(image.Pt(2, 2)); got != wNone {
			t.Errorf("%s: corner hits %d, want wNone", sc.name, got)
		}
	}
}

func findButton(t *testing.T, l menuLayout, id widgetID) menuItem {
	t.Helper()
	for _, b := range l.Buttons() {
		if b.ID == id {
			return b
		}
	}
	t.Fatalf("button %d missing", id)
	return menuItem{}
}

// Duration steppers must never allow contradictory combinations: the limit
// steppers are disabled so the value stays within 5 min .. 24 h.
func TestDurationStepperLimits(t *testing.T) {
	for _, sc := range screenSizes {
		cases := []struct {
			interval int
			disabled []widgetID
			enabled  []widgetID
		}{
			{5, []widgetID{wHoursDown, wMinutesDown}, []widgetID{wHoursUp, wMinutesUp}},
			{15, []widgetID{wHoursDown}, []widgetID{wHoursUp, wMinutesDown, wMinutesUp}},
			{60, []widgetID{}, []widgetID{wHoursDown, wHoursUp, wMinutesDown, wMinutesUp}},
			{1440, []widgetID{wHoursUp, wMinutesUp}, []widgetID{wHoursDown, wMinutesDown}},
			{1435, []widgetID{}, []widgetID{wHoursUp, wMinutesUp, wMinutesDown, wHoursDown}},
			{6, []widgetID{wHoursDown}, []widgetID{wMinutesDown, wMinutesUp, wHoursUp}},
		}
		for _, c := range cases {
			m := fullModel(sc.w, sc.h, false)
			m.IntervalMinutes = c.interval
			l := buildMenu(m, sc.w, sc.h)
			for _, id := range c.disabled {
				if b := findButton(t, l, id); !b.Disabled {
					t.Errorf("%s interval %d: button %d should be disabled", sc.name, c.interval, id)
				}
			}
			for _, id := range c.enabled {
				if b := findButton(t, l, id); b.Disabled {
					t.Errorf("%s interval %d: button %d should be enabled", sc.name, c.interval, id)
				}
			}
			// The displayed hours and minutes always add up to the total.
			var h, mins = -1, -1
			for _, it := range l.Items {
				if it.Style != styleValue {
					continue
				}
				if strings.HasSuffix(it.Text, " h") {
					fmt.Sscanf(it.Text, "%d h", &h)
				} else if strings.HasSuffix(it.Text, " min") {
					fmt.Sscanf(it.Text, "%d min", &mins)
				}
			}
			if h*60+mins != c.interval {
				t.Errorf("%s interval %d: display shows %d h %d min", sc.name, c.interval, h, mins)
			}
			if h < 0 || h > 24 || mins < 0 || mins > 55 || (h == 24 && mins != 0) {
				t.Errorf("%s interval %d: display shows impossible %d h %d min", sc.name, c.interval, h, mins)
			}
		}
	}
}

func TestLightStepperLimits(t *testing.T) {
	for _, sc := range screenSizes {
		m := fullModel(sc.w, sc.h, false)
		m.LightLevel = 0
		l := buildMenu(m, sc.w, sc.h)
		if !findButton(t, l, wLightDown).Disabled || findButton(t, l, wLightUp).Disabled {
			t.Fatalf("%s: light at 0: minus must be disabled, plus enabled", sc.name)
		}
		m.LightLevel = m.LightMax
		l = buildMenu(m, sc.w, sc.h)
		if findButton(t, l, wLightDown).Disabled || !findButton(t, l, wLightUp).Disabled {
			t.Fatalf("%s: light at max: plus must be disabled, minus enabled", sc.name)
		}
		m.LightLevel = 12
		l = buildMenu(m, sc.w, sc.h)
		if findButton(t, l, wLightDown).Disabled || findButton(t, l, wLightUp).Disabled {
			t.Fatalf("%s: light mid-range: both steppers must be enabled", sc.name)
		}
	}
}

// layoutText joins the menu's text items with single spaces so wrapped summary
// sentences can be matched as a whole.
func layoutText(l menuLayout) string {
	var parts []string
	for _, it := range l.Items {
		if it.Style == styleText || it.Style == styleValue {
			parts = append(parts, it.Text)
		}
	}
	return strings.Join(parts, " ")
}

func TestMenuShowsScheduleSummary(t *testing.T) {
	for _, sc := range screenSizes {
		on := fullModel(sc.w, sc.h, true)
		on.Summary = "Photos will be shuffled every 15 min, starting at 08:00."
		l := buildMenu(on, sc.w, sc.h)
		if !strings.Contains(layoutText(l), "Photos will be shuffled every 15 min, starting at 08:00.") {
			t.Errorf("%s: summary line missing from menu", sc.name)
		}
		off := fullModel(sc.w, sc.h, false)
		off.Summary = "Photos will be shuffled every 3 h, counting from when the screensaver starts."
		l = buildMenu(off, sc.w, sc.h)
		if !strings.Contains(layoutText(l), "Photos will be shuffled every 3 h, counting from when the screensaver starts.") {
			t.Errorf("%s: summary line missing from menu:\n%s", sc.name, layoutText(l))
		}
		// A built menu with the summary still fits the screen.
		screen := image.Rect(0, 0, sc.w, sc.h)
		for _, it := range l.Items {
			if !it.Rect.In(screen) {
				t.Fatalf("%s: %q outside screen with summary", sc.name, it.Text)
			}
		}
	}
}

func TestMenuShowsCueAndRename(t *testing.T) {
	for _, sc := range screenSizes {
		l := buildMenu(fullModel(sc.w, sc.h, false), sc.w, sc.h)
		all := ""
		for _, it := range l.Items {
			all += it.Text + "\n"
		}
		for _, want := range []string{
			"Start screensaver and sleep", "Reshuffle photos",
			"1 h = 60 min · 3 h = 180 · 6 h = 360 · 12 h = 720",
			"18 h = 1080 · 24 h = 1440",
			"http://192.168.1.50:8080", "Photo folder: /mnt/us/pics", "Front light",
			"Download now", "Exit to Kindle",
		} {
			if !contains(all, want) {
				t.Errorf("%s: menu missing text %q", sc.name, want)
			}
		}
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestMenuNoWiFiShowsNotice(t *testing.T) {
	for _, sc := range screenSizes {
		m := fullModel(sc.w, sc.h, false)
		m.Address = ""
		l := buildMenu(m, sc.w, sc.h)
		all := ""
		for _, it := range l.Items {
			all += it.Text + "\n"
		}
		if !contains(all, "Wi-Fi is off") {
			t.Fatalf("%s: no Wi-Fi notice shown when there is no address", sc.name)
		}
	}
}

func TestMenuLongFolderAndStatusStayInBounds(t *testing.T) {
	for _, sc := range screenSizes {
		m := fullModel(sc.w, sc.h, true)
		m.Folder = "/mnt/us/very/long/path/to/some/deeply/nested/folder/with/a/long/name/that/keeps/going/on"
		m.Status = "Download failed: Get \"http://192.168.1.200:8765/image/current\": dial tcp 192.168.1.200:8765: connect: no route to host"
		l := buildMenu(m, sc.w, sc.h)
		screen := image.Rect(0, 0, sc.w, sc.h)
		for _, it := range l.Items {
			if !it.Rect.In(screen) {
				t.Fatalf("%s: %q outside screen: %v", sc.name, it.Text, it.Rect)
			}
		}
		texts := ""
		for _, it := range l.Items {
			if it.ID == wNone && it.Style == styleText {
				texts += it.Text + "\n"
			}
		}
		if !contains(texts, "Download failed") {
			t.Fatalf("%s: status not shown:\n%s", sc.name, texts)
		}
		if contains(texts, m.Status+"\n") {
			t.Fatalf("%s: long status was not wrapped (single line)", sc.name)
		}
		// The status must not start above the Download/Exit row.
		var rowBottom int
		for _, b := range l.Buttons() {
			if b.ID == wDownload || b.ID == wExit {
				if b.Rect.Max.Y > rowBottom {
					rowBottom = b.Rect.Max.Y
				}
			}
		}
		for _, it := range l.Items {
			if it.ID == wNone && it.Style == styleText && contains(it.Text, "Download failed") {
				if it.Rect.Min.Y < rowBottom {
					t.Fatalf("%s: status overlaps the button row", sc.name)
				}
			}
		}
	}
}

func TestDurationStepperDisplay(t *testing.T) {
	for _, sc := range screenSizes {
		m := fullModel(sc.w, sc.h, false)
		m.IntervalMinutes = 90
		l := buildMenu(m, sc.w, sc.h)
		texts := ""
		for _, it := range l.Items {
			if it.Style == styleValue {
				texts += it.Text + "|"
			}
		}
		if !contains(texts, "1 h|") || !contains(texts, "30 min|") {
			t.Fatalf("%s: duration values not shown as 1 h / 30 min: %q", sc.name, texts)
		}
	}
}

func TestStartTimeStepperDisplay(t *testing.T) {
	for _, sc := range screenSizes {
		m := fullModel(sc.w, sc.h, true)
		m.StartTime = "08:05"
		l := buildMenu(m, sc.w, sc.h)
		texts := ""
		for _, it := range l.Items {
			if it.Style == styleValue {
				texts += it.Text + "|"
			}
		}
		if !contains(texts, "8 h|") || !contains(texts, "05 min|") {
			t.Fatalf("%s: start-time values not shown as 8 h / 05 min: %q", sc.name, texts)
		}
	}
}

func TestFolderScreenLayout(t *testing.T) {
	for _, sc := range screenSizes {
		dirs := []string{"/mnt/us/a", "/mnt/us/b", "/mnt/us/c"}
		hits, pageSize := buildFolderHits(sc.w, sc.h, "/mnt/us", dirs, 0, "")
		if pageSize < 3 {
			t.Fatalf("%s: page size %d too small for 3 folders", sc.name, pageSize)
		}
		screen := image.Rect(0, 0, sc.w, sc.h)
		kinds := map[folderHitKind]int{}
		for _, h := range hits {
			if !h.Rect.In(screen) {
				t.Fatalf("%s: %q outside screen: %v", sc.name, h.Label, h.Rect)
			}
			kinds[h.Kind]++
		}
		if kinds[fkDir] != 3 || kinds[fkUse] != 1 || kinds[fkCancel] != 1 || kinds[fkUp] != 1 {
			t.Fatalf("%s: unexpected hits: %v", sc.name, kinds)
		}
		for i := range hits {
			if hits[i].Kind == fkNone {
				continue
			}
			for j := i + 1; j < len(hits); j++ {
				if hits[j].Kind == fkNone {
					continue
				}
				if hits[i].Rect.Overlaps(hits[j].Rect) {
					t.Fatalf("%s: folder hit %q overlaps %q", sc.name, hits[i].Label, hits[j].Label)
				}
			}
		}
		// Many folders: page size is respected and pager buttons appear.
		var many []string
		for i := 0; i < pageSize+3; i++ {
			many = append(many, "/mnt/us/dir")
		}
		hits, pageSize = buildFolderHits(sc.w, sc.h, "/mnt/us", many, 0, "")
		kinds = map[folderHitKind]int{}
		for _, h := range hits {
			if !h.Rect.In(screen) {
				t.Fatalf("%s: %q outside screen with pager: %v", sc.name, h.Label, h.Rect)
			}
			kinds[h.Kind]++
		}
		if kinds[fkDir] != pageSize || kinds[fkPrev] != 1 || kinds[fkNext] != 1 {
			t.Fatalf("%s: page 1 with %d folders: pageSize %d kinds %v", sc.name, len(many), pageSize, kinds)
		}
	}
}

func TestWrapTextAndWrapForWidth(t *testing.T) {
	lines := wrapText("one two three four five six", 10)
	if len(lines) < 2 {
		t.Fatalf("not wrapped: %v", lines)
	}
	for _, l := range lines {
		if len(l) > 10 {
			t.Fatalf("line too long: %q", l)
		}
	}
	if got := wrapText("", 10); got != nil {
		t.Fatalf("empty text gave %v", got)
	}
	wrapped := wrapForWidth("Download failed: Get \"http://192.168.1.200:8765/image/current\": dial tcp: no route to host", 702, 20)
	if len(wrapped) < 2 || len(wrapped[0]) > 60 {
		t.Fatalf("wrapForWidth on a 758 screen = %v", wrapped)
	}
}
