package app

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"kindle-photo-frame/internal/device"
	"kindle-photo-frame/internal/input"
	"kindle-photo-frame/internal/power"
	"kindle-photo-frame/internal/settings"
)

type fakeScreen struct {
	w, h  int
	shown int
	last  *image.Gray
}

func (f *fakeScreen) Size() (int, int) { return f.w, f.h }
func (f *fakeScreen) Show(img *image.Gray, full bool) error {
	f.shown++
	f.last = img
	return nil
}

type testEnv struct {
	app        *App
	home       string
	folder     string
	screen     *fakeScreen
	brightness string
	maxbright  string
	sys        *device.System
	lipcMu     *sync.Mutex
	lipcVals   map[string]string
}

// lipc returns a fake LIPC property value, e.g. "com.lab126.powerd/flIntensity".
func (e *testEnv) lipc(key string) string {
	e.lipcMu.Lock()
	defer e.lipcMu.Unlock()
	return e.lipcVals[key]
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	t.Setenv("TZ", "UTC")
	root := t.TempDir()
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	bl := filepath.Join(root, "backlight", "max77696-bl")
	if err := os.MkdirAll(bl, 0o755); err != nil {
		t.Fatal(err)
	}
	brightness := filepath.Join(bl, "brightness")
	maxbright := filepath.Join(bl, "max_brightness")
	if err := os.WriteFile(brightness, []byte("12"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(maxbright, []byte("24"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Fake LIPC: the power daemon's flIntensity and preventScreenSaver
	// properties keep their values across calls, like on the Kindle.
	lipcVals := map[string]string{
		"com.lab126.powerd/flIntensity":        "12", // matches the brightness file
		"com.lab126.powerd/preventScreenSaver": "0",
	}
	var lipcMu sync.Mutex
	sys := &device.System{
		BacklightRoot: filepath.Join(root, "backlight"),
		Run: func(name string, args ...string) (string, error) {
			lipcMu.Lock()
			defer lipcMu.Unlock()
			a := args
			if len(a) > 0 && a[0] == "-i" {
				a = a[1:]
			}
			switch name {
			case "lipc-get-prop":
				if len(a) >= 2 {
					return lipcVals[a[0]+"/"+a[1]], nil
				}
			case "lipc-set-prop":
				if len(a) >= 3 {
					lipcVals[a[0]+"/"+a[1]] = a[2]
				}
			}
			return "", nil
		},
	}
	folder := filepath.Join(root, "pics")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	screen := &fakeScreen{w: 1072, h: 1448}
	a, err := New(Options{
		Home:   home,
		Screen: screen,
		Sys:    sys,
		Power:  power.New(),
		Log:    NewLog(filepath.Join(home, "log.txt")),
	})
	if err != nil {
		t.Fatal(err)
	}
	// Use a folder under /mnt/us semantics for the app; the folder setting is
	// validated as /mnt/us by real settings save only via SaveSettings, so keep
	// the temp folder for direct tests of folder scans.
	return &testEnv{app: a, home: home, folder: folder, screen: screen, brightness: brightness, maxbright: maxbright, sys: sys,
		lipcMu: &lipcMu, lipcVals: lipcVals}
}

func (e *testEnv) addPhotos(t *testing.T, names ...string) {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, 1, 1))
	img.Pix[0] = 128
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		p := filepath.Join(e.folder, n)
		if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestNewCapturesLightLevelFromDevice(t *testing.T) {
	e := newTestEnv(t)
	if got := e.app.snapshot().LightLevel; got != 12 {
		t.Fatalf("first-run light level = %d, want 12 captured from brightness file", got)
	}
	if e.app.maxLight != 24 {
		t.Fatalf("maxLight = %d", e.app.maxLight)
	}
	// Saved to the settings file so the next start keeps it.
	st, _ := settings.Load(filepath.Join(e.home, "settings.json"), 24)
	if st.LightLevel != 12 {
		t.Fatalf("saved light level = %d", st.LightLevel)
	}
}

func TestAdjustLightWritesHardwareAndClamps(t *testing.T) {
	e := newTestEnv(t)
	e.app.adjustLight(1)
	// Non-zero levels go through the power daemon's flIntensity only.
	if got := e.lipc("com.lab126.powerd/flIntensity"); got != "13" {
		t.Fatalf("lipc flIntensity = %q, want 13", got)
	}
	if got := readFile(t, e.brightness); got != "12" {
		t.Fatalf("sysfs brightness = %q, want untouched 12", got)
	}
	// Set to max, then try to go beyond.
	e.app.mu.Lock()
	st := e.app.st
	st.LightLevel = 24
	e.app.st = st
	e.app.mu.Unlock()
	e.app.adjustLight(1)
	if got := e.app.snapshot().LightLevel; got != 24 {
		t.Fatalf("light above max: %d", got)
	}
	e.app.adjustLight(-30)
	if got := e.app.snapshot().LightLevel; got != 0 {
		t.Fatalf("light below zero: %d", got)
	}
	// Zero turns the light off for real: lipc 0 and sysfs 0.
	if got := e.lipc("com.lab126.powerd/flIntensity"); got != "0" {
		t.Fatalf("lipc flIntensity = %q, want 0", got)
	}
	if got := readFile(t, e.brightness); got != "0" {
		t.Fatalf("brightness = %q, want 0", got)
	}
}

func TestAdjustDurationClampsAndSaves(t *testing.T) {
	e := newTestEnv(t)
	e.app.adjustDuration(5)
	if got := e.app.snapshot().IntervalMinutes; got != 20 {
		t.Fatalf("interval = %d, want 20", got)
	}
	e.app.adjustDuration(60)
	if got := e.app.snapshot().IntervalMinutes; got != 80 {
		t.Fatalf("interval = %d, want 80", got)
	}
	e.app.adjustDuration(-1000)
	if got := e.app.snapshot().IntervalMinutes; got != 5 {
		t.Fatalf("interval = %d, want clamp to 5", got)
	}
	e.app.adjustDuration(-5)
	if got := e.app.snapshot().IntervalMinutes; got != 5 {
		t.Fatalf("interval below min = %d", got)
	}
	st := e.app.snapshot()
	st.IntervalMinutes = 1440
	if err := e.app.saveSettings(st); err != nil {
		t.Fatal(err)
	}
	e.app.adjustDuration(5)
	if got := e.app.snapshot().IntervalMinutes; got != 1440 {
		t.Fatalf("interval above max = %d", got)
	}
	saved, _ := settings.Load(filepath.Join(e.home, "settings.json"), 24)
	if saved.IntervalMinutes != 1440 {
		t.Fatalf("saved interval = %d", saved.IntervalMinutes)
	}
}

func TestToggleStartTimeAndAdjust(t *testing.T) {
	e := newTestEnv(t)
	e.app.toggleStartTime()
	if !e.app.snapshot().StartTimeEnabled {
		t.Fatal("start time not enabled")
	}
	if got := e.app.snapshot().StartTime; got != "08:00" {
		t.Fatalf("default start time = %q", got)
	}
	e.app.adjustStartHour(1)
	if got := e.app.snapshot().StartTime; got != "09:00" {
		t.Fatalf("after +1 h: %q", got)
	}
	e.app.adjustStartMinute(5)
	if got := e.app.snapshot().StartTime; got != "09:05" {
		t.Fatalf("after +5 min: %q", got)
	}
	e.app.adjustStartMinute(-5)
	if got := e.app.snapshot().StartTime; got != "09:00" {
		t.Fatalf("after -5 min: %q", got)
	}
	// Minutes carry into the hour like a clock (09:00 − 5 min → 08:55), so the
	// hour and minute boxes never show a contradictory combination.
	e.app.adjustStartMinute(-5)
	if got := e.app.snapshot().StartTime; got != "08:55" {
		t.Fatalf("minute borrow from the hour: %q, want 08:55", got)
	}
	e.app.adjustStartMinute(10)
	if got := e.app.snapshot().StartTime; got != "09:05" {
		t.Fatalf("minute carry: %q, want 09:05", got)
	}
	// 09:55 +5 → 10:00 (carry), 10:00 −5 → 09:55 (borrow).
	e.app.adjustStartMinute(50) // 09:55
	if got := e.app.snapshot().StartTime; got != "09:55" {
		t.Fatalf("set to 09:55: %q", got)
	}
	e.app.adjustStartMinute(5)
	if got := e.app.snapshot().StartTime; got != "10:00" {
		t.Fatalf("carry over the hour: %q, want 10:00", got)
	}
	e.app.adjustStartMinute(-5)
	if got := e.app.snapshot().StartTime; got != "09:55" {
		t.Fatalf("borrow from the hour: %q, want 09:55", got)
	}
	// Hours wrap around midnight, keeping minutes.
	e.app.adjustStartMinute(5) // 10:00
	e.app.adjustStartHour(-11) // 23:00
	if got := e.app.snapshot().StartTime; got != "23:00" {
		t.Fatalf("hour wrap backwards: %q", got)
	}
	e.app.adjustStartHour(1)
	if got := e.app.snapshot().StartTime; got != "00:00" {
		t.Fatalf("hour wrap to midnight: %q", got)
	}
	// Minute stepping wraps around midnight too: 00:00 − 5 min → 23:55, +5 → 00:00.
	e.app.adjustStartMinute(-5)
	if got := e.app.snapshot().StartTime; got != "23:55" {
		t.Fatalf("minute wrap backwards over midnight: %q, want 23:55", got)
	}
	e.app.adjustStartMinute(5)
	if got := e.app.snapshot().StartTime; got != "00:00" {
		t.Fatalf("minute wrap forwards over midnight: %q, want 00:00", got)
	}
	// The change is saved to the settings file.
	saved, _ := settings.Load(filepath.Join(e.home, "settings.json"), 24)
	if saved.StartTime != "00:00" || !saved.StartTimeEnabled {
		t.Fatalf("saved start time = %+v", saved)
	}
	e.app.toggleStartTime()
	if e.app.snapshot().StartTimeEnabled {
		t.Fatal("start time not disabled")
	}
}

func TestReshuffleDoesNotStartOrSignalStart(t *testing.T) {
	e := newTestEnv(t)
	e.app.mu.Lock()
	st := e.app.st
	st.Folder = e.folder // temp folder, bypassing /mnt/us validation
	e.app.st = st
	e.app.mu.Unlock()
	e.addPhotos(t, "a.png", "b.png", "c.png")
	if err := e.app.Reshuffle(); err != nil {
		t.Fatal(err)
	}
	if len(e.app.startCh) != 0 {
		t.Fatal("Reshuffle sent a start signal")
	}
	a := e.app.Status()
	if !strings.Contains(a.Message, "Photos reshuffled") {
		t.Fatalf("message = %q", a.Message)
	}
	if a.Settings.IntervalMinutes != 15 {
		t.Fatal("reshuffle changed settings")
	}
	if e.app.cat == nil || len(e.app.cat.All) != 3 {
		t.Fatalf("catalogue = %+v", e.app.cat)
	}
	// Second reshuffle only reorders; the catalogue set stays the same.
	if err := e.app.Reshuffle(); err != nil {
		t.Fatal(err)
	}
	if len(e.app.cat.All) != 3 || len(e.app.startCh) != 0 {
		t.Fatal("second reshuffle changed the catalogue or started")
	}
}

func TestStartSignalsAndErrors(t *testing.T) {
	e := newTestEnv(t)
	e.app.mu.Lock()
	st := e.app.st
	st.Folder = e.folder
	e.app.st = st
	e.app.mu.Unlock()
	if err := e.app.Start(); err == nil || !strings.Contains(err.Error(), "no photos") {
		t.Fatalf("empty folder Start error = %v", err)
	}
	if len(e.app.startCh) != 0 {
		t.Fatal("start signalled with no photos")
	}
	e.addPhotos(t, "a.png")
	if err := e.app.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if len(e.app.startCh) != 1 {
		t.Fatal("Start did not signal")
	}
}

func TestDownloadNowWithoutURL(t *testing.T) {
	e := newTestEnv(t)
	if _, err := e.app.DownloadNow(); err == nil || !strings.Contains(err.Error(), "No image URL") {
		t.Fatalf("err = %v", err)
	}
	if got := e.app.Status().LastDownload; !strings.Contains(got, "No image URL") {
		t.Fatalf("last download = %q", got)
	}
}

func TestSaveSettingsRejectsFolderOutsideMntUs(t *testing.T) {
	e := newTestEnv(t)
	in := settings.Defaults()
	in.Folder = "/etc"
	if _, err := e.app.SaveSettings(in); err == nil {
		t.Fatal("folder /etc accepted")
	}
	if got := e.app.snapshot().Folder; got == "/etc" {
		t.Fatal("bad folder stored")
	}
}

func TestSaveSettingsAppliesLightAndWarnings(t *testing.T) {
	e := newTestEnv(t)
	in := settings.Defaults()
	in.Folder = "/mnt/us/pics"
	in.IntervalMinutes = 3 // out of range -> reset to default with a warning
	in.URL = "http://192.168.1.20:8765/image/current"
	in.LightLevel = 20
	in.StartTimeEnabled = true
	in.StartTime = "07:30"
	status, err := e.app.SaveSettings(in)
	if err != nil {
		t.Fatal(err)
	}
	if status.Settings.IntervalMinutes != settings.DefaultIntervalMinutes {
		t.Fatalf("interval not reset: %d", status.Settings.IntervalMinutes)
	}
	if len(status.Warnings) == 0 {
		t.Fatal("no warning for out-of-range interval")
	}
	if status.Settings.URL != in.URL || status.Settings.LightLevel != 20 || !status.Settings.StartTimeEnabled || status.Settings.StartTime != "07:30" {
		t.Fatalf("settings not applied: %+v", status.Settings)
	}
	if got := e.lipc("com.lab126.powerd/flIntensity"); got != "20" {
		t.Fatalf("lipc flIntensity = %q, want 20", got)
	}
	saved, _ := settings.Load(filepath.Join(e.home, "settings.json"), 24)
	if saved.URL != in.URL || saved.LightLevel != 20 {
		t.Fatalf("not persisted: %+v", saved)
	}
}

func TestStatusIncludesAddressAndLightMax(t *testing.T) {
	e := newTestEnv(t)
	st := e.app.Status()
	if st.MaxLight != 24 {
		t.Fatalf("max light = %d", st.MaxLight)
	}
	if st.PhotoCount != 0 || st.Running {
		t.Fatalf("unexpected status: %+v", st)
	}
}

func TestHandlerButtonsTriggerAppActions(t *testing.T) {
	e := newTestEnv(t)
	// Layout hit test through handleMenuTap: Start button starts, Reshuffle
	// only reshuffles, light and duration steppers adjust.
	e.app.mu.Lock()
	st := e.app.st
	st.Folder = e.folder
	st.LightLevel = 10
	e.app.st = st
	e.app.mu.Unlock()
	e.addPhotos(t, "a.png", "b.png")
	e.app.layout = e.app.buildCurrentMenu()
	tapAt := func(id widgetID) input.Tap {
		for _, b := range e.app.layout.Buttons() {
			if b.ID == id {
				c := b.Rect.Min.Add(b.Rect.Max).Div(2)
				return input.Tap{X: c.X, Y: c.Y}
			}
		}
		t.Fatalf("no button %d in layout", id)
		return input.Tap{}
	}
	if start, exit := e.app.handleMenuTap(tapAt(wStart)); !start || exit {
		t.Fatalf("start tap: start=%v exit=%v", start, exit)
	}
	if start, exit := e.app.handleMenuTap(tapAt(wExit)); start || !exit {
		t.Fatalf("exit tap: start=%v exit=%v", start, exit)
	}
	start, _ := e.app.handleMenuTap(tapAt(wReshuffle))
	if start {
		t.Fatal("reshuffle tap started the screensaver")
	}
	e.app.layout = e.app.buildCurrentMenu()
	start, _ = e.app.handleMenuTap(tapAt(wMinutesUp))
	if start {
		t.Fatal("minutes stepper started the screensaver")
	}
	if got := e.app.snapshot().IntervalMinutes; got != 20 {
		t.Fatalf("minutes stepper: %d", got)
	}
	start, _ = e.app.handleMenuTap(tapAt(wHoursUp))
	if start {
		t.Fatal("hours stepper started the screensaver")
	}
	if got := e.app.snapshot().IntervalMinutes; got != 80 {
		t.Fatalf("hours stepper: %d", got)
	}
	// Pressing an empty area does nothing.
	if start, exit := e.app.handleMenuTap(input.Tap{X: 5, Y: 5}); start || exit {
		t.Fatal("tap on empty area did something")
	}
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(b))
}

func TestBrightnessValueRoundTrip(t *testing.T) {
	e := newTestEnv(t)
	if err := e.app.sys.SetFrontLight(5); err != nil {
		t.Fatal(err)
	}
	info := &device.System{BacklightRoot: e.sys.BacklightRoot, Run: e.sys.Run}
	li, err := info.ReadFrontLight()
	if err != nil || li.Level != 5 {
		t.Fatalf("light = %+v err %v", li, err)
	}
	if err := e.app.sys.SetFrontLight(99); err != nil {
		t.Fatal(err)
	}
	li, _ = info.ReadFrontLight()
	if li.Level != 24 {
		t.Fatalf("clamped level = %d, want 24", li.Level)
	}
	if got := readFile(t, e.brightness); got != "12" {
		t.Fatalf("sysfs brightness = %q, want untouched 12 for non-zero levels", got)
	}
}
