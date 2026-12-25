package app

import (
	"fmt"
	"image"
	"math"
	"strings"

	"kindle-photo-frame/internal/display"
)

type widgetID int

const (
	wNone widgetID = iota
	wLightDown
	wLightUp
	wHoursDown
	wHoursUp
	wMinutesDown
	wMinutesUp
	wStartTimeToggle
	wStartHourDown
	wStartHourUp
	wStartMinDown
	wStartMinUp
	wFolder
	wStart
	wReshuffle
	wDownload
	wExit
)

type itemStyle int

const (
	styleText itemStyle = iota
	styleOutline
	styleFilled
	styleValue
	styleWifiIcon
)

// menuItem is one drawn element of the menu. Items with ID != wNone and a
// non-value style are tappable buttons.
type menuItem struct {
	ID         widgetID
	Rect       image.Rectangle
	Text       string
	Size       int
	Style      itemStyle
	AlignRight bool
	Level      int  // Wi-Fi indicator level for styleWifiIcon
	Disabled   bool // drawn greyed out and not tappable (value is at its limit)
}

// menuModel is everything the menu shows, with no hardware access.
type menuModel struct {
	Width, Height    int
	Address          string
	Folder           string
	PhotoCount       int
	LightLevel       int
	LightMax         int
	IntervalMinutes  int
	StartTimeEnabled bool
	StartTime        string
	Status           string
	Summary          string // one-line schedule description
	Wifi             int    // wifiOff / wifiReconnecting / wifiConnected
}

// menuLayout is the placed menu, in screen pixels.
type menuLayout struct {
	Items []menuItem
}

// DurationCue is the hour-to-minutes cue shown with the duration control.
const DurationCue = "1 h = 60 min · 3 h = 180 · 6 h = 360 · 12 h = 720"

const DurationCue2 = "18 h = 1080 · 24 h = 1440 · minimum 5 min"

var stepperGlyphMinus = "-"
var stepperGlyphPlus = "+"

// uiScale sizes the interface from the screen width: the Paperwhite 2 is
// 758 px wide, the Paperwhite 3 is 1072 px wide. Everything is laid out from
// this scale so the same menu fits both (and the app never hard-codes one
// model's resolution).
func uiScale(w int) float64 {
	s := float64(w) / 758.0
	if s < 0.8 {
		s = 0.8
	}
	if s > 1.6 {
		s = 1.6
	}
	return s
}

// scaledSize returns a pixel size scaled from the 758 px reference design.
func scaledSize(s float64, v int) int {
	r := int(math.Round(float64(v) * s))
	if r < 12 {
		r = 12
	}
	return r
}

// wrapForWidth wraps text so it fits contentWidth pixels at the font size,
// assuming an average glyph width of 0.58 × size.
func wrapForWidth(text string, contentWidth, size int) []string {
	if contentWidth <= 0 || size <= 0 {
		return wrapText(text, 30)
	}
	chars := contentWidth * 100 / (size * 58)
	if chars < 12 {
		chars = 12
	}
	return wrapText(text, chars)
}

func textItem(x, y, w int, text string, size int) menuItem {
	lineH := size + 6
	return menuItem{ID: wNone, Rect: image.Rect(x, y, x+w, y+lineH), Text: text, Size: size, Style: styleText}
}

func buttonItem(id widgetID, r image.Rectangle, text string, size int, style itemStyle) menuItem {
	return menuItem{ID: id, Rect: r, Text: text, Size: size, Style: style}
}

// disabledItem marks a button as disabled so it is greyed out and cannot be
// tapped (used when a stepper is already at its limit).
func disabledItem(it menuItem, d bool) menuItem {
	it.Disabled = d
	return it
}

// buildMenu lays the whole menu out for a w×h screen. It is pure so it can be
// tested on the host for every screen size.
func buildMenu(m menuModel, w, h int) menuLayout {
	s := uiScale(w)
	sz := func(v int) int { return scaledSize(s, v) }
	margin := sz(28)
	left := margin
	right := w - margin
	contentW := right - left
	var l menuLayout
	y := sz(16)

	// Title, with the Wi-Fi indicator (icon + state) on the right.
	l.Items = append(l.Items, textItem(left, y, right-sz(230)-left, "Kindle Photo Frame", sz(34)))
	iconSize := sz(30)
	iconRect := image.Rect(right-iconSize, y+sz(4), right, y+sz(4)+iconSize)
	labelRect := image.Rect(iconRect.Min.X-sz(190), y, iconRect.Min.X-sz(8), y+sz(44))
	l.Items = append(l.Items,
		menuItem{ID: wNone, Style: styleText, Rect: labelRect, Text: wifiLabel(m.Wifi), Size: sz(21), AlignRight: true},
		menuItem{ID: wNone, Style: styleWifiIcon, Rect: iconRect, Level: m.Wifi, Size: iconSize},
	)
	y += sz(48)

	// Address of the settings page.
	if m.Address != "" {
		l.Items = append(l.Items, textItem(left, y, contentW, "Settings page — open on your laptop's browser:", sz(20)))
		y += sz(29)
		l.Items = append(l.Items, textItem(left, y, contentW, m.Address, sz(28)))
		y += sz(38)
	} else {
		for _, ln := range wrapForWidth("Wi-Fi is off — connect the Kindle to Wi-Fi to open the settings page.", contentW, sz(21)) {
			l.Items = append(l.Items, textItem(left, y, contentW, ln, sz(21)))
			y += sz(26)
			if y > h/3 {
				break
			}
		}
	}
	y += sz(10)

	// Photo folder button and count.
	l.Items = append(l.Items, buttonItem(wFolder, image.Rect(left, y, right, y+sz(50)),
		"Photo folder: "+m.Folder, sz(23), styleOutline))
	y += sz(56)
	l.Items = append(l.Items, textItem(left, y, contentW, fmt.Sprintf("Photos in folder: %d", m.PhotoCount), sz(20)))
	y += sz(28)

	rowH := sz(50)
	btnW := sz(68)
	valW := sz(96)
	minValW := sz(110)

	// Front light row.
	l.Items = append(l.Items, textItem(left, y+rowH/5, sz(200), "Front light", sz(23)))
	xPlus := right - btnW
	xVal := xPlus - valW
	xMinus := xVal - btnW
	// Steppers grey out and ignore taps at their limits, so the hours and
	// minutes boxes can never show a combination outside 5 min .. 24 h.
	total := m.IntervalMinutes
	if total < 0 {
		total = 0
	}
	durHours := total / 60
	durMins := total % 60
	l.Items = append(l.Items,
		disabledItem(buttonItem(wLightDown, image.Rect(xMinus, y, xMinus+btnW, y+rowH), stepperGlyphMinus, sz(28), styleOutline), m.LightLevel <= 0),
		menuItem{ID: wNone, Rect: image.Rect(xVal, y, xVal+valW, y+rowH),
			Text: fmt.Sprintf("%d / %d", m.LightLevel, m.LightMax), Size: sz(21), Style: styleValue},
		disabledItem(buttonItem(wLightUp, image.Rect(xPlus, y, xPlus+btnW, y+rowH), stepperGlyphPlus, sz(28), styleOutline), m.LightLevel >= m.LightMax),
	)
	y += rowH + sz(6)

	// Duration label, then hours and minutes steppers.
	l.Items = append(l.Items, textItem(left, y, contentW, "Change photo every", sz(23)))
	y += sz(29)
	hx := left
	l.Items = append(l.Items,
		disabledItem(buttonItem(wHoursDown, image.Rect(hx, y, hx+btnW, y+rowH), stepperGlyphMinus, sz(28), styleOutline), durHours == 0),
		menuItem{ID: wNone, Rect: image.Rect(hx+btnW, y, hx+btnW+valW, y+rowH), Text: fmt.Sprintf("%d h", durHours), Size: sz(23), Style: styleValue},
		disabledItem(buttonItem(wHoursUp, image.Rect(hx+btnW+valW, y, hx+btnW+valW+btnW, y+rowH), stepperGlyphPlus, sz(28), styleOutline), total >= 24*60),
	)
	mx := left + sz(300)
	l.Items = append(l.Items,
		disabledItem(buttonItem(wMinutesDown, image.Rect(mx, y, mx+btnW, y+rowH), stepperGlyphMinus, sz(28), styleOutline), total <= 5),
		menuItem{ID: wNone, Rect: image.Rect(mx+btnW, y, mx+btnW+minValW, y+rowH), Text: fmt.Sprintf("%d min", durMins), Size: sz(23), Style: styleValue},
		disabledItem(buttonItem(wMinutesUp, image.Rect(mx+btnW+minValW, y, mx+btnW+minValW+btnW, y+rowH), stepperGlyphPlus, sz(28), styleOutline), total >= 24*60),
	)
	y += rowH + sz(4)

	// Cue lines with the hour-to-minutes equivalents.
	l.Items = append(l.Items, textItem(left, y, contentW, DurationCue, sz(19)))
	y += sz(26)
	l.Items = append(l.Items, textItem(left, y, contentW, DurationCue2, sz(19)))
	y += sz(30)

	// Start time toggle and optional time steppers.
	toggleText := "Start time: Off — tap to set a start time"
	if m.StartTimeEnabled {
		toggleText = "Start time: On — tap to turn off"
	}
	l.Items = append(l.Items, buttonItem(wStartTimeToggle, image.Rect(left, y, right, y+sz(50)), toggleText, sz(23), styleOutline))
	y += sz(56)
	if m.StartTimeEnabled {
		l.Items = append(l.Items, textItem(left, y, contentW, "First change at", sz(21)))
		y += sz(29)
		sh, sm := 8, 0
		if hh, mm, ok := parseClock(m.StartTime); ok {
			sh, sm = hh, mm
		}
		l.Items = append(l.Items,
			buttonItem(wStartHourDown, image.Rect(hx, y, hx+btnW, y+rowH), stepperGlyphMinus, sz(28), styleOutline),
			menuItem{ID: wNone, Rect: image.Rect(hx+btnW, y, hx+btnW+valW, y+rowH), Text: fmt.Sprintf("%d h", sh), Size: sz(23), Style: styleValue},
			buttonItem(wStartHourUp, image.Rect(hx+btnW+valW, y, hx+btnW+valW+btnW, y+rowH), stepperGlyphPlus, sz(28), styleOutline),
		)
		l.Items = append(l.Items,
			buttonItem(wStartMinDown, image.Rect(mx, y, mx+btnW, y+rowH), stepperGlyphMinus, sz(28), styleOutline),
			menuItem{ID: wNone, Rect: image.Rect(mx+btnW, y, mx+btnW+minValW, y+rowH), Text: fmt.Sprintf("%02d min", sm), Size: sz(23), Style: styleValue},
			buttonItem(wStartMinUp, image.Rect(mx+btnW+minValW, y, mx+btnW+minValW+btnW, y+rowH), stepperGlyphPlus, sz(28), styleOutline),
		)
		y += rowH + sz(8)
	}
	y += sz(4)

	// Plain-language summary of what the screensaver will do with the current
	// settings; it is rebuilt from the settings on every redraw.
	if m.Summary != "" {
		for _, ln := range wrapForWidth(m.Summary, contentW, sz(21)) {
			l.Items = append(l.Items, textItem(left, y, contentW, ln, sz(21)))
			y += sz(27)
		}
		y += sz(4)
	}

	// Primary button: the only control that starts the screensaver.
	l.Items = append(l.Items, buttonItem(wStart, image.Rect(left, y, right, y+sz(72)),
		"Start screensaver and sleep", sz(28), styleFilled))
	y += sz(72) + sz(8)

	// Reshuffle: reorders only, never starts.
	l.Items = append(l.Items, buttonItem(wReshuffle, image.Rect(left, y, right, y+sz(50)),
		"Reshuffle photos", sz(25), styleOutline))
	y += sz(50) + sz(8)

	// Secondary buttons side by side.
	gap := sz(12)
	half := (contentW - gap) / 2
	l.Items = append(l.Items,
		buttonItem(wDownload, image.Rect(left, y, left+half, y+sz(50)), "Download now", sz(23), styleOutline),
		buttonItem(wExit, image.Rect(left+half+gap, y, right, y+sz(50)), "Exit to Kindle", sz(23), styleOutline),
	)
	y += sz(50) + sz(10)

	// Status lines.
	if m.Status != "" {
		lineH := sz(24)
		for _, ln := range wrapForWidth(m.Status, contentW, sz(20)) {
			if y+lineH > h-sz(8) {
				break
			}
			l.Items = append(l.Items, textItem(left, y, contentW, ln, sz(20)))
			y += lineH
		}
	}
	return l
}

// parseClock parses HH:MM into hours and minutes.
func parseClock(s string) (h, m int, ok bool) {
	if _, err := fmt.Sscanf(s, "%d:%d", &h, &m); err != nil {
		return 0, 0, false
	}
	if h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, 0, false
	}
	return h, m, true
}

// Buttons returns the tappable items in drawing order.
func (l menuLayout) Buttons() []menuItem {
	var out []menuItem
	for _, it := range l.Items {
		if it.ID != wNone {
			out = append(out, it)
		}
	}
	return out
}

// Hit returns the tappable button under p, or wNone. Disabled buttons (at
// their value limit) are not tappable.
func (l menuLayout) Hit(p image.Point) widgetID {
	for _, it := range l.Buttons() {
		if !it.Disabled && p.In(it.Rect) {
			return it.ID
		}
	}
	return wNone
}

// Draw paints the layout onto the canvas.
func (l menuLayout) Draw(c *display.Canvas) {
	for _, it := range l.Items {
		switch it.Style {
		case styleFilled:
			c.FillRect(it.Rect, display.Black)
			c.TextCentered(it.Rect, fitText(c, it.Text, it.Size, it.Rect.Dx()-16), it.Size, display.White)
		case styleOutline, styleValue:
			ink := display.Black
			if it.Disabled {
				ink = 0x88 // greyed out: this stepper is at its limit
			}
			c.FillRect(it.Rect, display.White)
			c.FrameRect(it.Rect, ink, 3)
			c.TextCentered(it.Rect, fitText(c, it.Text, it.Size, it.Rect.Dx()-12), it.Size, ink)
		case styleWifiIcon:
			c.WifiIcon(it.Rect, it.Level)
		default:
			if it.AlignRight {
				text := fitText(c, it.Text, it.Size, it.Rect.Dx())
				x := it.Rect.Max.X - c.TextWidth(text, it.Size)
				if x < it.Rect.Min.X {
					x = it.Rect.Min.X
				}
				c.Text(x, it.Rect.Min.Y, text, it.Size, display.Black)
			} else {
				c.Text(it.Rect.Min.X, it.Rect.Min.Y, fitText(c, it.Text, it.Size, it.Rect.Dx()), it.Size, display.Black)
			}
		}
	}
}

// fitText truncates s with an ellipsis so it fits into maxW pixels at size.
func fitText(c *display.Canvas, s string, size, maxW int) string {
	if maxW <= 0 || c.TextWidth(s, size) <= maxW {
		return s
	}
	runes := []rune(s)
	for len(runes) > 1 {
		runes = runes[:len(runes)-1]
		cand := strings.TrimRight(string(runes), " ") + "…"
		if c.TextWidth(cand, size) <= maxW {
			return cand
		}
	}
	return "…"
}

// wrapText breaks text into lines of at most width runes at word boundaries.
func wrapText(s string, width int) []string {
	words := strings.Fields(s)
	if len(words) == 0 {
		return nil
	}
	var lines []string
	cur := words[0]
	for _, w := range words[1:] {
		if len([]rune(cur))+1+len([]rune(w)) <= width {
			cur += " " + w
		} else {
			lines = append(lines, cur)
			cur = w
		}
	}
	lines = append(lines, cur)
	return lines
}
