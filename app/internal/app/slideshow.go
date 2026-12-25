package app

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"time"

	"kindle-photo-frame/internal/catalogue"
	"kindle-photo-frame/internal/display"
	"kindle-photo-frame/internal/photo"
	"kindle-photo-frame/internal/schedule"
	"kindle-photo-frame/internal/settings"
)

// wallNow returns the wall-clock time without Go's monotonic reading. The
// monotonic clock stops while the Kindle is suspended, so every time compared
// across a sleep must be a wall-clock time (a 90-second sleep would otherwise
// look like one second).
func wallNow() time.Time { return time.Now().Round(0) }

func (a *App) setRunning(v bool) {
	a.mu.Lock()
	a.running = v
	a.mu.Unlock()
}

// runSlideshow shows photos, sleeping between changes, until the user presses
// the power button (returns to the menu) or nothing can be shown.
func (a *App) runSlideshow() {
	st := a.snapshot()
	a.touchDrain()
	a.powerDrain()
	a.logf("screensaver starting: folder=%s interval=%d min start_time=%v(%s)",
		st.Folder, st.IntervalMinutes, st.StartTimeEnabled, st.StartTime)

	a.setRunning(true)
	defer a.setRunning(false)

	// Front light off while the screensaver runs; restore on the way back.
	if err := a.sys.SetFrontLight(0); err != nil {
		a.logf("front light off: %v", err)
	}
	defer a.restoreLight(st.LightLevel)

	cat, err := a.ensureCatalogue(st.Folder)
	if err != nil {
		a.logf("screensaver: %v", err)
		a.setMessage(err.Error())
		return
	}

	h, m, _ := settings.ParseStartTime(st.StartTime)
	interval := time.Duration(st.IntervalMinutes) * time.Minute
	started := wallNow()
	sched := schedule.New(started, interval, st.StartTimeEnabled, h, m)
	due := sched.First(started)
	a.logf("first change due at %s", due.Format("2006-01-02 15:04:05"))

	img, name, ok := a.nextPhoto(cat, st.Folder)
	if !ok {
		return
	}
	if err := a.showPhoto(img, name); err != nil {
		a.logf("screensaver: show %s: %v", name, err)
		a.setMessage("Could not draw the photo: " + err.Error())
		return
	}

	for {
		if a.exit.Load() {
			return
		}
		if a.sleepUntil(due) {
			a.logf("user wake: back to menu")
			return
		}
		due = sched.Next(due, wallNow())
		cat = a.currentCatalogue()
		if cat == nil {
			a.setMessage("No photos in " + st.Folder)
			return
		}
		img, name, ok = a.nextPhoto(cat, st.Folder)
		if !ok {
			return
		}
		if err := a.showPhoto(img, name); err != nil {
			a.logf("screensaver: show %s: %v", name, err)
			a.setMessage("Could not draw the photo: " + err.Error())
			return
		}
	}
}

func (a *App) currentCatalogue() *catalogue.Catalogue {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cat
}

// ensureCatalogue scans the folder and either keeps the current catalogue (when
// the folder's files are unchanged and photos remain in the round) or builds a
// new shuffled one.
func (a *App) ensureCatalogue(folder string) (*catalogue.Catalogue, error) {
	files, err := catalogue.Scan(folder)
	if err != nil {
		return nil, fmt.Errorf("cannot read folder %s", folder)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.folderCount = len(files)
	if len(files) == 0 {
		return nil, fmt.Errorf("No photos in %s", folder)
	}
	if a.cat != nil && catalogue.SameFiles(a.cat.All, files) && a.cat.Remaining() > 0 {
		a.logf("catalogue kept: %d photos, %d left in round", len(a.cat.All), a.cat.Remaining())
		return a.cat, nil
	}
	last := ""
	if a.cat != nil {
		last = a.cat.LastShown
	}
	a.cat = catalogue.New(files, a.rng, last)
	a.logf("catalogue built: %d photos", len(files))
	return a.cat, nil
}

// nextPhoto returns the next photo that exists and decodes. Missing and
// unreadable files are skipped and logged. When the round is used up the
// folder is scanned again for a fresh catalogue.
func (a *App) nextPhoto(cat *catalogue.Catalogue, folder string) (*image.Gray, string, bool) {
	rebuilt := false
	for {
		p, ok := cat.Next()
		if !ok {
			if rebuilt {
				a.setMessage("No photo could be displayed.")
				return nil, "", false
			}
			newCat, err := a.ensureCatalogue(folder)
			if err != nil {
				a.setMessage(err.Error())
				return nil, "", false
			}
			if newCat == cat {
				a.setMessage("No photos in " + folder)
				return nil, "", false
			}
			cat = newCat
			rebuilt = true
			continue
		}
		img, err := photo.Decode(p)
		if err != nil {
			if os.IsNotExist(err) {
				a.logf("skipped missing photo: %s", p)
			} else {
				a.logf("skipped unreadable photo: %s: %v", p, err)
			}
			continue
		}
		cat.MarkShown(p)
		return img, p, true
	}
}

func (a *App) showPhoto(img *image.Gray, path string) error {
	w, h := a.screen.Size()
	canvas := display.NewCanvas(w, h)
	photo.Fit(canvas.Img, img)
	started := time.Now()
	if err := a.screen.Show(canvas.Img, true); err != nil {
		return err
	}
	ms := time.Since(started).Milliseconds()
	a.mu.Lock()
	a.lastPhoto = filepath.Base(path)
	a.mu.Unlock()
	a.logf("shown %s (%dx%d) render %d ms", path, img.Rect.Dx(), img.Rect.Dy(), ms)
	return nil
}

// sleepUntil sleeps until due. It returns true if the user woke the device with
// the power button, false when the alarm fired (a photo change is due).
// Early wakes for other reasons (for example a charger) sleep again until the
// same due time.
func (a *App) sleepUntil(due time.Time) bool {
	due = due.Round(0)
	for {
		if a.exit.Load() {
			return true
		}
		if a.powerPending() {
			a.logf("power button pressed before sleep: back to menu")
			return true
		}
		a.logf("alarm set for %s (in %s)", due.Format("2006-01-02 15:04:05"), due.Sub(wallNow()).Round(time.Second))
		if err := a.pw.SetAlarm(due); err != nil {
			a.logf("set alarm: %v", err)
		}
		if err := a.pw.Suspend(); err != nil {
			a.logf("suspend failed: %v", err)
			// Never busy-loop if suspend is unavailable.
			remaining := due.Sub(wallNow())
			if remaining > 30*time.Second {
				remaining = 30 * time.Second
			}
			if remaining > 0 {
				time.Sleep(remaining)
			}
		}
		// Let the input goroutine deliver a power press that woke the device.
		time.Sleep(250 * time.Millisecond)
		if a.powerPending() {
			a.logf("woke: power button")
			return true
		}
		now := wallNow()
		if !now.Before(due.Add(-2 * time.Second)) {
			a.logf("woke: alarm at %s", now.Format("15:04:05"))
			return false
		}
		a.logf("woke early, %.0f s before due; sleeping again", due.Sub(now).Seconds())
	}
}
