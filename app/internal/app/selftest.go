package app

import (
	"fmt"
	"image"
	"path/filepath"
	"time"

	"kindle-photo-frame/internal/catalogue"
	"kindle-photo-frame/internal/device"
	"kindle-photo-frame/internal/display"
	"kindle-photo-frame/internal/input"
	"kindle-photo-frame/internal/photo"
	"kindle-photo-frame/internal/power"
	"kindle-photo-frame/internal/settings"
)

// SelfTestDeps are the real devices the self-test runs against.
type SelfTestDeps struct {
	Log    *Log
	Dev    *display.Device
	Sys    *device.System
	Power  *power.Manager
	PowerW *input.PowerWatcher
	TouchW *input.TouchWatcher
	Home   string
}

// RunSelfTest runs the first-contact test on the Kindle: screen geometry and
// one full refresh, a photo draw, the front light, a touch tap, an alarm wake
// after 90 seconds and a power-button wake. It draws every result on screen and
// writes it to the log. It returns the number of failed checks.
func RunSelfTest(d SelfTestDeps) int {
	log := d.Log
	var lines []string
	failed := 0
	pass := func(format string, args ...any) {
		lines = append(lines, "OK   "+fmt.Sprintf(format, args...))
		log.Printf("selftest OK: "+format, args...)
	}
	fail := func(format string, args ...any) {
		failed++
		lines = append(lines, "FAIL "+fmt.Sprintf(format, args...))
		log.Printf("selftest FAIL: "+format, args...)
	}
	info := func(format string, args ...any) {
		lines = append(lines, fmt.Sprintf(format, args...))
		log.Printf("selftest: "+format, args...)
	}

	geo := d.Dev.Geometry()
	w, h := geo.XRes, geo.YRes

	// ---- Gather facts ----
	info("Kindle Photo Frame self-test")
	info("Time: %s", time.Now().Format("2006-01-02 15:04:05 MST"))
	tzName := "not found (UTC)"
	if loc, name, err := d.Sys.LoadTimeZone(); err == nil && loc != nil {
		tzName = name
	}
	info("Time zone: %s", tzName)
	ip := d.Sys.LocalIP()
	ws := d.Sys.WifiState()
	we := "unknown"
	if on, err := d.Sys.WifiEnabled(); err == nil {
		if on {
			we = "on"
		} else {
			we = "off"
		}
	}
	if ip == "" {
		info("Wi-Fi address: none (wifid state %q, enabled %s)", ws, we)
	} else {
		info("Wi-Fi address: %s (wifid state %q, enabled %s)", ip, ws, we)
	}
	info("Screen: %dx%d, %d bits per pixel, line length %d (read from the driver)",
		geo.XRes, geo.YRes, geo.BitsPerPixel, geo.LineLength)
	if d.PowerW != nil {
		info("Power button: %q at %s", d.PowerW.Name, d.PowerW.Path)
	} else {
		fail("Power button device not found")
	}
	if d.TouchW != nil {
		info("Touch: %q at %s", d.TouchW.Name, d.TouchW.Path)
	} else {
		fail("Touch device not found")
	}
	info("Alarm: %s   Suspend: %s", d.Power.AlarmPath, d.Power.StatePath)

	maxLight := settings.DefaultMaxLight
	lightLevel := -1
	lightOK := false
	if li, err := d.Sys.ReadFrontLight(); err == nil {
		maxLight = li.Max
		lightLevel = li.Level
		lightOK = true
		lipcVal, sysfsVal := d.Sys.FrontLightRaw()
		info("Front light: level %d of %d (lipc flIntensity=%s, sysfs brightness=%s, %s)",
			li.Level, li.Max, lipcVal, sysfsVal, li.Dir)
	} else {
		fail("Front light not readable: %v", err)
	}

	st, warns := settings.Load(filepath.Join(d.Home, "settings.json"), maxLight)
	info("Settings: folder=%s interval=%d min start_time=%v(%s) light=%d",
		st.Folder, st.IntervalMinutes, st.StartTimeEnabled, st.StartTime, st.LightLevel)
	for _, wn := range warns {
		info("Warning: %s", wn)
	}
	if target, ok := probeNetwork(d.Sys, st.URL); ok {
		info("Wi-Fi probe: %s answers (network works)", target)
	} else {
		info("Wi-Fi probe: no answer from %v", probeTargets(d.Sys, st.URL))
	}

	// ---- Screen refresh ----
	refreshOK := func(full bool) int64 {
		c := display.NewCanvas(w, h)
		s := uiScale(w)
		margin := scaledSize(s, 28)
		c.Text(margin, scaledSize(s, 20), "Kindle Photo Frame self-test", scaledSize(s, 34), display.Black)
		c.Text(margin, scaledSize(s, 70), "Drawing report…", scaledSize(s, 23), display.Black)
		t0 := time.Now()
		if err := d.Dev.Blit(c.Img); err != nil {
			fail("Blit failed: %v", err)
			return 0
		}
		if err := d.Dev.Refresh(full); err != nil {
			fail("Refresh failed: %v", err)
			return 0
		}
		ms := time.Since(t0).Milliseconds()
		pass("Screen draw and refresh: %d ms", ms)
		return ms
	}
	refreshOK(true)
	showReport(d.Dev, "Kindle Photo Frame self-test", lines)
	pass("Screen geometry read and first full refresh drawn")

	// ---- Photo draw ----
	var img *image.Gray
	photoName := "generated test pattern"
	if files, err := catalogue.Scan(st.Folder); err == nil && len(files) > 0 {
		// Prefer a photo from the configured folder; fall back to the default one.
		for _, f := range files {
			if g, e := photo.Decode(f); e == nil {
				img = g
				photoName = filepath.Base(f)
				break
			}
		}
	}
	if img == nil {
		img = testPattern(w, h)
	}
	t0 := time.Now()
	canvas := display.NewCanvas(w, h)
	photo.Fit(canvas.Img, img)
	if err := d.Dev.Blit(canvas.Img); err == nil {
		if err := d.Dev.Refresh(true); err != nil {
			fail("Photo refresh failed: %v", err)
		} else {
			pass("Photo drawn and refreshed: %s (%dx%d) in %d ms", photoName, img.Rect.Dx(), img.Rect.Dy(), time.Since(t0).Milliseconds())
		}
	} else {
		fail("Photo blit failed: %v", err)
	}

	// ---- Front light ----
	if lightOK {
		if err := d.Sys.SetFrontLight(0); err != nil {
			fail("Front light off failed: %v", err)
		} else {
			off, _ := d.Sys.ReadFrontLight()
			if off.Level != 0 {
				fail("Front light did not go off (reads %d)", off.Level)
			} else {
				time.Sleep(1 * time.Second)
				if err := d.Sys.SetFrontLight(lightLevel); err != nil {
					fail("Front light restore failed: %v", err)
				} else {
					back, _ := d.Sys.ReadFrontLight()
					if back.Level != lightLevel {
						fail("Front light restored to %d, wanted %d", back.Level, lightLevel)
					} else {
						pass("Front light: off, then restored to %d", lightLevel)
					}
				}
			}
		}
	}

	// ---- Touch tap ----
	if d.TouchW != nil {
		c := display.NewCanvas(w, h)
		c.FillRect(image.Rect(0, 0, w, 140), display.Black)
		c.TextCentered(image.Rect(0, 0, w, 140), "Tap the centre of the screen", 36, display.White)
		box := image.Rect(w/2-120, h/2-120, w/2+120, h/2+120)
		c.FrameRect(box, display.Black, 6)
		d.Dev.Blit(c.Img)
		d.Dev.Refresh(true)
		select {
		case tap := <-d.TouchW.Taps():
			pass("Touch: tap at (%d, %d), centre box %v", tap.X, tap.Y, box)
			// Draw a cross at the reported position so the mapping is visible.
			c.FillRect(image.Rect(tap.X-6, tap.Y-40, tap.X+6, tap.Y+40), display.Black)
			c.FillRect(image.Rect(tap.X-40, tap.Y-6, tap.X+40, tap.Y+6), display.Black)
			c.TextCentered(image.Rect(0, 0, w, 140), fmt.Sprintf("Tap seen at (%d, %d)", tap.X, tap.Y), 36, display.White)
			d.Dev.Blit(c.Img)
			d.Dev.Refresh(false)
			time.Sleep(1500 * time.Millisecond)
		case <-time.After(90 * time.Second):
			fail("Touch: no tap seen in 90 s")
		}
	}

	// ---- Alarm wake after 90 seconds ----
	showReport(d.Dev, "Self-test: alarm wake", append(lines,
		"", "Next: the Kindle sleeps for 90 seconds and must wake by itself.", "Do not touch the device."))
	// All times compared across a sleep are wall-clock times: Go's monotonic
	// clock stops while the Kindle is suspended.
	alarmTarget := wallNow().Add(90 * time.Second)
	if err := d.Power.SetAlarm(alarmTarget); err != nil {
		fail("Set alarm failed: %v", err)
	} else {
		t0 = wallNow()
		if err := d.Power.Suspend(); err != nil {
			fail("Suspend failed: %v", err)
		} else {
			time.Sleep(250 * time.Millisecond)
			woke := wallNow()
			slept := woke.Sub(t0)
			delta := woke.Sub(alarmTarget)
			switch {
			case d.PowerW != nil && d.PowerW.Pending():
				fail("Alarm wake: the device woke by the power button, not the alarm (slept %s)", slept.Round(time.Second))
			case delta >= -2*time.Second:
				pass("Alarm wake: woke at the alarm after %s (%s, %+.1f s)", slept.Round(time.Second), woke.Format("15:04:05"), delta.Seconds())
			default:
				fail("Alarm wake: woke %.0f s early (slept %s)", -delta.Seconds(), slept.Round(time.Second))
			}
		}
	}

	// ---- Power button wake ----
	showReport(d.Dev, "Self-test: power button wake", append(lines,
		"", "Next: the Kindle sleeps again.", "Press the POWER BUTTON to wake it (within 3 minutes)."))
	btnTarget := wallNow().Add(180 * time.Second)
	if d.PowerW != nil {
		d.PowerW.Drain()
		btnOK := false
		for {
			if err := d.Power.SetAlarm(btnTarget); err != nil {
				fail("Set alarm failed: %v", err)
				break
			}
			if err := d.Power.Suspend(); err != nil {
				fail("Suspend failed: %v", err)
				break
			}
			time.Sleep(400 * time.Millisecond)
			if d.PowerW.Pending() {
				pass("Power button wake: the device woke by the power button")
				btnOK = true
				break
			}
			if !wallNow().Before(btnTarget.Add(-2 * time.Second)) {
				break
			}
			if d.PowerW.Pending() {
				pass("Power button wake: the device woke by the power button")
				btnOK = true
				break
			}
			// Woke for another reason (e.g. charger); sleep again.
		}
		if !btnOK {
			fail("Power button wake: no press seen within 3 minutes")
		}
	}

	// ---- Final screen ----
	summary := lines
	if failed == 0 {
		summary = append(summary, "", "SELF-TEST PASSED", "Returning to the Kindle home screen in 15 seconds…")
	} else {
		summary = append(summary, "", fmt.Sprintf("SELF-TEST FINISHED WITH %d FAILED CHECK(S)", failed),
			"Returning to the Kindle home screen in 15 seconds…")
	}
	showReport(d.Dev, "Self-test results", summary)
	log.Printf("selftest finished: %d failed", failed)
	time.Sleep(15 * time.Second)
	return failed
}

// testPattern draws a simple grayscale test pattern when the folder has no
// usable photo.
func testPattern(w, h int) *image.Gray {
	c := display.NewCanvas(w, h)
	for y := 0; y < h; y++ {
		v := uint8(y * 255 / h)
		for x := 0; x < w; x++ {
			c.Img.Pix[y*c.Img.Stride+x] = v
		}
	}
	// White panel with text in the middle.
	c.FillRect(image.Rect(60, h/2-100, w-60, h/2+100), display.White)
	c.TextCentered(image.Rect(60, h/2-100, w-60, h/2+100), "Kindle Photo Frame", 44, display.Black)
	return c.Img
}

// showReport draws wrapped report lines full-screen and refreshes. Sizes
// follow the screen width so the report fits both 758×1024 and 1072×1448.
func showReport(dev *display.Device, title string, lines []string) {
	g := dev.Geometry()
	w, h := g.XRes, g.YRes
	s := uiScale(w)
	sz := func(v int) int { return scaledSize(s, v) }
	margin := sz(28)
	contentW := w - 2*margin
	c := display.NewCanvas(w, h)
	y := sz(14)
	titleSize := sz(28)
	c.Text(margin, y, fitText(c, title, titleSize, contentW), titleSize, display.Black)
	y += sz(40)
	size := sz(19)
	lineH := sz(23)
	for _, ln := range lines {
		for _, sub := range wrapForWidth(ln, contentW, size) {
			if y+lineH > h-sz(6) {
				break
			}
			c.Text(margin, y, sub, size, display.Black)
			y += lineH
		}
	}
	dev.Blit(c.Img)
	dev.Refresh(true)
}
