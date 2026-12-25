# Kindle Photo Frame Implementation Plan

> For the implementing agent: work through the tasks in order. Steps use `- [ ]`.

**Goal:** Build the standalone Kindle Photo Frame app described in the design document — one static Go binary plus a KUAL launcher, for a jailbroken Paperwhite 3 on firmware 5.12.2.2.

**Architecture:** Go binary (`CGO_ENABLED=0 GOARCH=arm GOARM=7`) with pure-logic packages (settings, catalogue, schedule, photo, download), device packages (display, input, power, device), a web page (webui) and the app loop (app). A KUAL shell launcher stops Amazon's UI, runs the binary, and always restarts the UI on exit.

**Tech Stack:** Go 1.27, `golang.org/x/image` (fonts only), standard library for everything else.

**Spec:** `/home/abhi/.opencode/plan/2026-12-25-kindle-photo-frame-design.md`

## Global Constraints

- Project folder: `kindle-photo-frame/` in the current workspace.
- Duration: whole minutes, 5–1440; cue line `1 h = 60 min · 3 h = 180 · 6 h = 360 · 12 h = 720 · 18 h = 1080 · 24 h = 1440`.
- Start time optional; 2-minute guard; forward-only grid from today's start time anchor.
- Photo folder must be inside `/mnt/us`.
- JPEG/PNG only; photos over 50 MP skipped; EXIF orientation applied.
- Screen: 1072 × 1448 portrait, 8 bpp grayscale, padded rows; refresh = `MXCFB_SEND_UPDATE` GC16 full + wait complete.
- Light: off (`brightness` 0) during screensaver; on-device + web stepper 0..max; kept on exit.
- Reshuffle only reorders the photos not yet shown; never starts the screensaver. Start is the only control that starts it. Power button does nothing in the menu; returns to the menu during slideshow.
- Start keeps the catalogue when the folder is unchanged; rebuilds when files were added or removed.
- Amazon UI stopped by the launcher (`stop lab126_gui` on upstart); always restarted in its exit path.
- No user-supplied value ever passed to a shell.

## Tasks

### Task 1: Settings, catalogue, schedule (pure logic + tests)

- [ ] `internal/settings`: `Settings` struct, `Defaults()`, `Validate()`, `Load()`, `Save()` (atomic), `ParseStartTime`, `FormatStartTime`, `ValidFolder`. Tests: defaults; missing file; malformed JSON; out-of-range fields reset individually; folder outside `/mnt/us` rejected; round trip.
- [ ] `internal/catalogue`: `Scan`, `New`, `Catalogue{All, Queue, Pos, LastShown}`, `Next`, `MarkShown`, `Remaining`, `Reshuffle`, `SameFiles`. Tests: recursive scan, mixed extensions, dot files ignored; shuffle is a permutation; no immediate repeat across wrap; reshuffle touches only the remainder and never puts `LastShown` first; exhausted reshuffle starts a new round; SameFiles set equality.
- [ ] `internal/schedule`: `Schedule` with `New(now, interval, startEnabled, h, m)`, `First(now)`, `Next(prevDue, now)`, `Guard = 2m`. Tests: off mode first/next/no-drift; on mode time ahead, passed, exactly on a slot, within guard, before anchor, across midnight.

### Task 2: Photo handling (pure logic + tests)

- [ ] `internal/photo`: `DecodeBytes`, `Decode(path)`, `Fit(dst, src)`, `FitRect`. 50 MP limit, grayscale conversion (YCbCr Y plane fast path), EXIF orientation (1–8), box downscale + linear upscale. Tests: generated JPEG/PNG decode; orientation transforms (all 8 built synthetically over a tagged JPEG header builder); oversize config rejected; FitRect for portrait/landscape/large/small; Fit centres on white.

### Task 3: Download (pure logic + tests)

- [ ] `internal/download`: `Fetch(ctx, url, folder) (Result, error)`. Tests with `httptest`: Content-Disposition name; URL basename; sanitising (`..`, separators, bad extension); fallback `photo-<timestamp>.jpg`; non-image bytes rejected; oversize rejected; timeout; same name replaces; failure leaves nothing; folder created; URL scheme check.

### Task 4: Display canvas and framebuffer

- [ ] `internal/display/canvas.go`: `Canvas` over `*image.Gray`, text via `golang.org/x/image/font/opentype` + `goregular`, `Text`, `TextCentered`, `TextSize`, `FillRect`, `FrameRect`, `Line`, `Fill`. Test: text draws pixels and reports width; rect helpers stay in bounds.
- [ ] `internal/display/fb_linux.go`: `Open(fbPath)`, geometry read (`FBIOGET_FSCREENINFO/VSINFO`), mmap, `Blit`, `Refresh` (GC16 full, temp `TEMP_USE_AUTO`, hist modes, marker, wait complete), `Close`.

### Task 5: Input, power, device

- [ ] `internal/input`: evdev device discovery by name; `PowerWatcher` (presses channel + drain), `TouchWatcher` (tap on tracking-id release with last MT coordinates).
- [ ] `internal/power`: `Manager.SetAlarm(t)`, `Manager.Suspend()` (sync + write `mem`).
- [ ] `internal/device`: `PreventSleep(on)` (save/restore lipc value), `ReadFrontLight`, `SetFrontLight`, `LocalIP`, `LoadTimeZone` (TZ env, `/etc/localtime` TZif, `/etc/timezone`).

### Task 6: Web page (tests with fake controller)

- [ ] `internal/webui`: embedded HTML/JS page; `GET /`, `GET /api/status`, `POST /api/settings`, `POST /api/download`, `POST /api/start`, `POST /api/reshuffle`. Tests: status JSON; settings validation errors 400; actions call controller; bad JSON 400; only POST allowed.

### Task 7: App loop

- [ ] `internal/app`: `App` with menu mode, slideshow loop, folder chooser, selftest; menu layout pure function; light off/restore; catalogue keep/rebuild rules; reshuffle; download; exit; logging with 256 KB rotation; web controller implementation.
- [ ] `internal/app/menu_layout_test.go`: every button inside 1072×1448, no overlaps.

### Task 8: Wiring, KUAL launcher, build

- [ ] `cmd/kindle-photo-frame/main.go`: flags (`--selftest`, `--home`, `--fb`), timezone, settings, display, input, web server, preventSleep, first-run light capture, signal handling, cleanup.
- [ ] `kual/kindle-photo-frame/{config.xml, menu.json, bin/kindle-photo-frame.sh}` launcher (SIGTERM trap, copy binary to `/var/tmp`, stop UI, run, restore + start UI).
- [ ] `tools/build.sh`, `README.md`, `docs/on-device-test.md`.
- [ ] Verify: `go test ./...` passes on host; cross-compile `GOARCH=arm GOARM=7` succeeds; `file` reports static ARM binary.

## Verification

- Host: `go vet ./...`, `go test ./...`, cross-build, `file` output.
- On device (user runs `docs/on-device-test.md`): selftest, launcher, settings page, download, screensaver, start time, reshuffle, recovery.
