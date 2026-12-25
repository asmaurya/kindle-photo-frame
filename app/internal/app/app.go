// Package app is the Kindle Photo Frame application: the menu, the slideshow
// loop, the folder chooser and the actions behind the on-device buttons and
// the web page.
package app

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math/rand"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"kindle-photo-frame/internal/catalogue"
	"kindle-photo-frame/internal/device"
	"kindle-photo-frame/internal/display"
	"kindle-photo-frame/internal/download"
	"kindle-photo-frame/internal/input"
	"kindle-photo-frame/internal/power"
	"kindle-photo-frame/internal/settings"
	"kindle-photo-frame/internal/webui"
)

// Screen is the e-ink screen as the app uses it.
type Screen interface {
	Size() (w, h int)
	Show(img *image.Gray, full bool) error
}

// DeviceScreen drives the real framebuffer.
type DeviceScreen struct {
	Dev *display.Device
}

// NewDeviceScreen wraps an open framebuffer device.
func NewDeviceScreen(d *display.Device) *DeviceScreen { return &DeviceScreen{Dev: d} }

// Size returns the screen dimensions.
func (s *DeviceScreen) Size() (int, int) {
	g := s.Dev.Geometry()
	return g.XRes, g.YRes
}

// Show blits the image and refreshes the panel.
func (s *DeviceScreen) Show(img *image.Gray, full bool) error {
	if err := s.Dev.Blit(img); err != nil {
		return err
	}
	return s.Dev.Refresh(full)
}

// Log is a small rotating log file.
type Log struct {
	mu       sync.Mutex
	Path     string
	maxBytes int64
}

const logMaxBytes = 256 * 1024

// NewLog returns a log writing to path, rotating to path.old at 256 KB.
func NewLog(path string) *Log {
	return &Log{Path: path, maxBytes: logMaxBytes}
}

// Printf appends one timestamped line.
func (l *Log) Printf(format string, args ...any) {
	if l == nil {
		return
	}
	line := fmt.Sprintf("%s %s\n", time.Now().Format("2006-01-02 15:04:05"), fmt.Sprintf(format, args...))
	l.mu.Lock()
	defer l.mu.Unlock()
	if st, err := os.Stat(l.Path); err == nil && st.Size() >= l.maxBytes {
		os.Remove(l.Path + ".old")
		os.Rename(l.Path, l.Path+".old")
	}
	f, err := os.OpenFile(l.Path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	f.WriteString(line)
	f.Close()
}

// Options wires an App to its hardware and files.
type Options struct {
	Home   string
	Screen Screen
	Sys    *device.System
	Power  *power.Manager
	PowerW *input.PowerWatcher
	TouchW *input.TouchWatcher
	Log    *Log
}

// App is the running application.
type App struct {
	home         string
	settingsPath string
	screen       Screen
	sys          *device.System
	pw           *power.Manager
	powerW       *input.PowerWatcher
	touchW       *input.TouchWatcher
	log          *Log

	mu           sync.Mutex
	st           settings.Settings
	warnings     []string
	cat          *catalogue.Catalogue
	lastDownload string
	lastPhoto    string
	folderCount  int
	running      bool
	message      string
	maxLight     int
	tzName       string
	tzWarn       string

	rng      *rand.Rand
	layout   menuLayout
	redrawCh chan struct{}
	startCh  chan struct{}
	quitCh   chan struct{}
	exit     atomic.Bool

	// Wi-Fi watchdog state (menu mode only).
	inMenu    atomic.Bool
	wifiView  atomic.Int32 // wifiOff / wifiReconnecting / wifiConnected
	wifiState atomic.Value // string: last wifid cmState

	// iptables command used to open the web port while the app runs.
	inboundCmd string
}

// New loads the time zone, settings and light state and returns the app.
func New(o Options) (*App, error) {
	a := &App{
		home:         o.Home,
		settingsPath: filepath.Join(o.Home, "settings.json"),
		screen:       o.Screen,
		sys:          o.Sys,
		pw:           o.Power,
		powerW:       o.PowerW,
		touchW:       o.TouchW,
		log:          o.Log,
		rng:          rand.New(rand.NewSource(time.Now().UnixNano())),
		redrawCh:     make(chan struct{}, 1),
		startCh:      make(chan struct{}, 1),
		quitCh:       make(chan struct{}, 1),
		maxLight:     settings.DefaultMaxLight,
	}

	// Local time zone for the start-time clock.
	if loc, name, err := o.Sys.LoadTimeZone(); err == nil && loc != nil {
		time.Local = loc
		a.tzName = tzDisplayName(loc, name)
	} else {
		a.tzWarn = "Time zone not found; clock times use UTC."
		a.log.Printf("time zone: %v", err)
	}

	// Front light.
	lightLevel := settings.LightUnset
	if info, err := o.Sys.ReadFrontLight(); err == nil {
		a.maxLight = info.Max
		lightLevel = info.Level
	} else {
		a.log.Printf("front light unavailable: %v", err)
	}

	// Settings.
	st, warns := settings.Load(a.settingsPath, a.maxLight)
	if st.LightLevel == settings.LightUnset && lightLevel != settings.LightUnset {
		st.LightLevel = lightLevel
		if err := settings.Save(a.settingsPath, st); err != nil {
			a.log.Printf("save initial light level: %v", err)
		}
	}
	a.st = st
	a.warnings = warns
	a.log.Printf("startup: max light %d, light %d, settings %+v, warnings %v", a.maxLight, st.LightLevel, st, warns)
	return a, nil
}

// tzDisplayName is the time zone name shown on the settings page. The Kindle's
// /etc/localtime usually has no zone name ("Local"), so show the UTC offset.
func tzDisplayName(loc *time.Location, name string) string {
	if name != "" && name != "Local" {
		return name
	}
	_, off := time.Now().In(loc).Zone()
	sign := "+"
	if off < 0 {
		sign = "-"
		off = -off
	}
	return fmt.Sprintf("UTC%s%02d:%02d (Kindle local time)", sign, off/3600, (off%3600)/60)
}

// Logf writes one line to the app log.
func (a *App) Logf(format string, args ...any) { a.log.Printf(format, args...) }

func (a *App) logf(format string, args ...any) { a.log.Printf(format, args...) }

// RequestExit asks the main loop to stop (used for signals).
func (a *App) RequestExit() {
	a.exit.Store(true)
	select {
	case a.quitCh <- struct{}{}:
	default:
	}
}

// signalRedraw asks the menu loop to redraw when it can.
func (a *App) signalRedraw() {
	select {
	case a.redrawCh <- struct{}{}:
	default:
	}
}

// setMessage stores a status message and asks for a redraw.
func (a *App) setMessage(msg string) {
	a.mu.Lock()
	a.message = msg
	a.mu.Unlock()
	a.signalRedraw()
}

func (a *App) snapshot() settings.Settings {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.st
}

// saveSettings persists st and updates memory.
func (a *App) saveSettings(st settings.Settings) error {
	if err := settings.Save(a.settingsPath, st); err != nil {
		return err
	}
	a.mu.Lock()
	a.st = st
	a.mu.Unlock()
	return nil
}

func (a *App) applyLight() {
	st := a.snapshot()
	level := st.LightLevel
	if level < 0 {
		level = 0
	}
	if err := a.sys.SetFrontLight(level); err != nil {
		a.logf("front light on: %v", err)
	}
}

func (a *App) restoreLight(level int) {
	if level < 0 {
		level = 0
	}
	if err := a.sys.SetFrontLight(level); err != nil {
		a.logf("restore front light: %v", err)
	}
}

func (a *App) refreshFolderCount() {
	st := a.snapshot()
	files, err := catalogue.Scan(st.Folder)
	if err != nil {
		return // a missing folder simply shows a count of 0; Start reports it
	}
	a.mu.Lock()
	a.folderCount = len(files)
	a.mu.Unlock()
}

// ---- Menu loop ----

// Run is the main loop: menu, slideshow, menu, ... until Exit.
func (a *App) Run() error {
	if err := a.sys.PreventSleep(true); err != nil {
		a.logf("preventScreenSaver on: %v", err)
	}
	defer func() {
		if err := a.sys.PreventSleep(false); err != nil {
			a.logf("restore preventScreenSaver: %v", err)
		}
	}()
	a.applyLight()
	a.logf("app started; wifi ip=%q state=%q", a.sys.LocalIP(), a.sys.WifiState())
	a.setupFirewall()
	defer a.cleanupFirewall()
	a.wifiView.Store(wifiReconnecting)
	go a.wifiKeeper()
	for !a.exit.Load() {
		if a.runMenu() {
			a.runSlideshow()
		}
	}
	a.logf("app exiting")
	return nil
}

// setupFirewall opens the web port for incoming connections. With Amazon's UI
// stopped its firewall rules block new inbound connections (the Kindle itself
// can still reach out), so the app adds an ACCEPT rule for the settings page
// port while it runs and removes it on exit.
func (a *App) setupFirewall() {
	port := a.snapshot().WebPort
	if rules := a.sys.InputFirewallRules(); rules == "" {
		a.logf("firewall: iptables not found; INPUT rules unknown")
	} else {
		a.logf("firewall: iptables INPUT before: %s", rules)
	}
	if cmd := a.sys.AllowInboundTCP(port); cmd != "" {
		a.inboundCmd = cmd
		a.logf("firewall: added ACCEPT for tcp/%d via %s; INPUT now: %s", port, cmd, a.sys.InputFirewallRules())
	} else {
		a.logf("firewall: could NOT add an ACCEPT rule for tcp/%d; INPUT: %s", port, a.sys.InputFirewallRules())
	}
	a.logf("web: listening on tcp/%d: %v (%s)", port, a.sys.ListeningTCP(port), a.address())
}

func (a *App) cleanupFirewall() {
	if a.inboundCmd == "" {
		return
	}
	port := a.snapshot().WebPort
	a.sys.RemoveInboundTCP(a.inboundCmd, port)
	a.inboundCmd = ""
	a.logf("firewall: removed ACCEPT for tcp/%d", port)
}

// runMenu draws the menu and waits for a tap, a web action or an exit. It
// returns true when the screensaver should start.
func (a *App) runMenu() bool {
	full := true
	a.inMenu.Store(true)
	defer a.inMenu.Store(false)
	for {
		if a.exit.Load() {
			return false
		}
		a.refreshFolderCount()
		a.layout = a.buildCurrentMenu()
		a.drawLayout(full)
		full = false
		select {
		case <-a.quitCh:
			return false
		case <-a.redrawCh:
		case <-a.startCh:
			return true
		case tap := <-a.touchTaps():
			start, exit := a.handleMenuTap(tap)
			if exit {
				a.exit.Store(true)
				return false
			}
			if start {
				return true
			}
		case <-a.powerPresses():
			// The screensaver starts only from its own button; a press in the
			// menu does nothing.
			a.logf("power button pressed in menu (ignored)")
		}
	}
}

func (a *App) touchTaps() <-chan input.Tap {
	if a.touchW == nil {
		return nil
	}
	return a.touchW.Taps()
}

func (a *App) powerPresses() <-chan struct{} {
	if a.powerW == nil {
		return nil
	}
	return a.powerW.Presses()
}

func (a *App) powerPending() bool {
	return a.powerW != nil && a.powerW.Pending()
}

func (a *App) powerDrain() {
	if a.powerW != nil {
		a.powerW.Drain()
	}
}

func (a *App) touchDrain() {
	if a.touchW != nil {
		a.touchW.Drain()
	}
}

func (a *App) address() string {
	ip := a.sys.LocalIP()
	if ip == "" {
		return ""
	}
	st := a.snapshot()
	return fmt.Sprintf("http://%s:%d", ip, st.WebPort)
}

func (a *App) buildCurrentMenu() menuLayout {
	w, h := a.screen.Size()
	addr := a.address()
	a.mu.Lock()
	st := a.st
	status := a.message
	if status == "" {
		status = a.lastDownload
	}
	light := st.LightLevel
	if light < 0 {
		light = 0
	}
	m := menuModel{
		Width:            w,
		Height:           h,
		Address:          addr,
		Folder:           st.Folder,
		PhotoCount:       a.folderCount,
		LightLevel:       light,
		LightMax:         a.maxLight,
		IntervalMinutes:  st.IntervalMinutes,
		StartTimeEnabled: st.StartTimeEnabled,
		StartTime:        st.StartTime,
		Status:           status,
		Summary:          scheduleSummary(st),
		Wifi:             int(a.wifiView.Load()),
	}
	a.mu.Unlock()
	return buildMenu(m, w, h)
}

func (a *App) drawLayout(full bool) {
	w, h := a.screen.Size()
	c := display.NewCanvas(w, h)
	a.layout.Draw(c)
	if err := a.screen.Show(c.Img, full); err != nil {
		a.logf("menu draw failed: %v", err)
	}
}

func (a *App) handleMenuTap(tap input.Tap) (start, exit bool) {
	id := a.layout.Hit(image.Pt(tap.X, tap.Y))
	switch id {
	case wLightDown:
		a.adjustLight(-1)
	case wLightUp:
		a.adjustLight(1)
	case wHoursDown:
		a.adjustDuration(-60)
	case wHoursUp:
		a.adjustDuration(60)
	case wMinutesDown:
		a.adjustDuration(-5)
	case wMinutesUp:
		a.adjustDuration(5)
	case wStartTimeToggle:
		a.toggleStartTime()
	case wStartHourDown:
		a.adjustStartHour(-1)
	case wStartHourUp:
		a.adjustStartHour(1)
	case wStartMinDown:
		a.adjustStartMinute(-5)
	case wStartMinUp:
		a.adjustStartMinute(5)
	case wFolder:
		a.chooseFolder()
	case wStart:
		return true, false
	case wReshuffle:
		if err := a.Reshuffle(); err != nil {
			a.setMessage(err.Error())
		}
	case wDownload:
		a.mu.Lock()
		a.message = "Downloading…"
		a.mu.Unlock()
		a.layout = a.buildCurrentMenu()
		a.drawLayout(false)
		if _, err := a.DownloadNow(); err != nil {
			a.logf("download: %v", err)
		}
	case wExit:
		a.showExitNotice()
		return false, true
	}
	return false, false
}

// showExitNotice draws the black "Returning to Kindle UI" box before the app
// exits, so the screen explains what is happening while Amazon's UI restarts.
func (a *App) showExitNotice() {
	w, h := a.screen.Size()
	c := display.NewCanvas(w, h)
	buildExitNotice(w, h).Draw(c)
	if err := a.screen.Show(c.Img, true); err != nil {
		a.logf("exit notice draw failed: %v", err)
	}
	a.logf("exit notice shown; returning to Kindle UI")
}

// ---- Settings edits from the Kindle menu ----

func (a *App) adjustLight(delta int) {
	st := a.snapshot()
	level := st.LightLevel
	if level < 0 {
		level = 0
	}
	level += delta
	if level < 0 {
		level = 0
	}
	if level > a.maxLight {
		level = a.maxLight
	}
	if level == st.LightLevel {
		return
	}
	st.LightLevel = level
	if err := a.saveSettings(st); err != nil {
		a.setMessage("Could not save settings: " + err.Error())
		return
	}
	a.logf("menu: front light -> %d", level)
	if err := a.sys.SetFrontLight(level); err != nil {
		a.setMessage("Could not set the front light.")
		a.logf("set front light %d: %v", level, err)
	}
}

func (a *App) adjustDuration(delta int) {
	st := a.snapshot()
	n := st.IntervalMinutes + delta
	if n < settings.MinIntervalMinutes {
		n = settings.MinIntervalMinutes
	}
	if n > settings.MaxIntervalMinutes {
		n = settings.MaxIntervalMinutes
	}
	if n == st.IntervalMinutes {
		return
	}
	st.IntervalMinutes = n
	if err := a.saveSettings(st); err != nil {
		a.setMessage("Could not save settings: " + err.Error())
		return
	}
	a.logf("menu: interval -> %d min", n)
}

func (a *App) toggleStartTime() {
	st := a.snapshot()
	st.StartTimeEnabled = !st.StartTimeEnabled
	if err := a.saveSettings(st); err != nil {
		a.setMessage("Could not save settings: " + err.Error())
		return
	}
	a.logf("menu: start time enabled -> %v", st.StartTimeEnabled)
}

// adjustStartHour changes the start time's hour, wrapping around midnight.
func (a *App) adjustStartHour(delta int) {
	st := a.snapshot()
	h, m, ok := settings.ParseStartTime(st.StartTime)
	if !ok {
		h, m = 8, 0
	}
	h = ((h+delta)%24 + 24) % 24
	st.StartTime = settings.FormatStartTime(h, m)
	if err := a.saveSettings(st); err != nil {
		a.setMessage("Could not save settings: " + err.Error())
		return
	}
	a.logf("menu: start time -> %s", st.StartTime)
}

// adjustStartMinute changes the start time's minutes by delta. Like a clock it
// carries into the hour (08:55 + 5 → 09:00) and wraps around midnight (00:00 − 5
// → 23:55), so every HH:MM the steppers can produce is a valid time.
func (a *App) adjustStartMinute(delta int) {
	st := a.snapshot()
	h, m, ok := settings.ParseStartTime(st.StartTime)
	if !ok {
		h, m = 8, 0
	}
	const day = 24 * 60
	total := ((h*60+m+delta)%day + day) % day
	st.StartTime = settings.FormatStartTime(total/60, total%60)
	if err := a.saveSettings(st); err != nil {
		a.setMessage("Could not save settings: " + err.Error())
		return
	}
	a.logf("menu: start time -> %s", st.StartTime)
}

// ---- webui.Controller ----

// Status returns the state shown on the web page.
func (a *App) Status() webui.Status {
	ip := a.sys.LocalIP()
	addr := ""
	a.mu.Lock()
	defer a.mu.Unlock()
	if ip != "" {
		addr = fmt.Sprintf("http://%s:%d", ip, a.st.WebPort)
	}
	warns := append([]string{}, a.warnings...)
	if a.tzWarn != "" {
		warns = append(warns, a.tzWarn)
	}
	wifi := "OFF"
	switch a.wifiView.Load() {
	case wifiConnected:
		wifi = "CONNECTED"
	case wifiReconnecting:
		wifi = "RECONNECTING"
	}
	return webui.Status{
		Settings:     a.st,
		Warnings:     warns,
		MaxLight:     a.maxLight,
		PhotoCount:   a.folderCount,
		Running:      a.running,
		LastDownload: a.lastDownload,
		LastPhoto:    a.lastPhoto,
		TimeZone:     a.tzName,
		IP:           ip,
		Wifi:         wifi,
		Address:      addr,
		Message:      a.message,
		Summary:      scheduleSummary(a.st),
	}
}

// SaveSettings validates and stores settings coming from the web page.
func (a *App) SaveSettings(in settings.Settings) (webui.Status, error) {
	in.Folder = strings.TrimSpace(in.Folder)
	in.Folder = path.Clean(in.Folder)
	if !settings.ValidFolder(in.Folder) {
		return webui.Status{}, errors.New("the photo folder must be inside /mnt/us")
	}
	in.URL = strings.TrimSpace(in.URL)
	st, warns := settings.Validate(in, a.maxLight)
	if err := settings.Save(a.settingsPath, st); err != nil {
		return webui.Status{}, fmt.Errorf("could not save settings: %v", err)
	}
	a.mu.Lock()
	oldLight := a.st.LightLevel
	a.st = st
	a.warnings = warns
	a.mu.Unlock()
	if st.LightLevel != oldLight && st.LightLevel >= 0 {
		if err := a.sys.SetFrontLight(st.LightLevel); err != nil {
			a.logf("set front light %d: %v", st.LightLevel, err)
		}
	}
	a.refreshFolderCount()
	a.logf("settings saved from web page: %+v warnings %v", st, warns)
	a.signalRedraw()
	return a.Status(), nil
}

// DownloadNow downloads the image at the configured URL into the folder.
func (a *App) DownloadNow() (string, error) {
	st := a.snapshot()
	if strings.TrimSpace(st.URL) == "" {
		msg := "No image URL is set. Set it on the settings page."
		a.finishDownload(msg)
		return "", errors.New(msg)
	}
	res, err := download.Fetch(context.Background(), st.URL, st.Folder)
	if err != nil {
		msg := err.Error()
		a.finishDownload("Download failed: " + msg)
		return "", errors.New(msg)
	}
	msg := "Downloaded: " + res.Filename
	a.finishDownload(msg)
	return msg, nil
}

func (a *App) finishDownload(msg string) {
	a.mu.Lock()
	a.lastDownload = msg
	a.message = msg
	a.mu.Unlock()
	a.logf("%s", msg)
	a.refreshFolderCount()
	a.signalRedraw()
}

// Start asks the menu loop to start the screensaver.
func (a *App) Start() error {
	st := a.snapshot()
	files, err := catalogue.Scan(st.Folder)
	if err != nil {
		return fmt.Errorf("cannot read folder %s", st.Folder)
	}
	if len(files) == 0 {
		return fmt.Errorf("no photos in %s", st.Folder)
	}
	select {
	case a.startCh <- struct{}{}:
	default:
	}
	return nil
}

// Reshuffle reorders the photos not yet shown in the current round. It never
// starts the screensaver.
func (a *App) Reshuffle() error {
	st := a.snapshot()
	files, err := catalogue.Scan(st.Folder)
	if err != nil {
		return fmt.Errorf("cannot read folder %s", st.Folder)
	}
	if len(files) == 0 {
		return fmt.Errorf("no photos in %s", st.Folder)
	}
	a.mu.Lock()
	a.folderCount = len(files)
	if a.cat == nil || !catalogue.SameFiles(a.cat.All, files) {
		last := ""
		if a.cat != nil {
			last = a.cat.LastShown
		}
		a.cat = catalogue.New(files, a.rng, last)
	} else {
		a.cat.Reshuffle(a.rng)
	}
	next := ""
	if a.cat.Remaining() > 0 {
		next = filepath.Base(a.cat.Queue[a.cat.Pos])
	}
	a.mu.Unlock()
	msg := "Photos reshuffled."
	if next != "" {
		msg = "Photos reshuffled. Next: " + next
	}
	a.mu.Lock()
	a.message = msg
	a.mu.Unlock()
	a.logf("reshuffled: %s", msg)
	a.signalRedraw()
	return nil
}
