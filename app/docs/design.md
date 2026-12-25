# Kindle Photo Frame — a standalone photo-frame app for a jailbroken Kindle

Date: 2026-12-25
Status: design, written for approval before any implementation plan
Target device: Kindle Paperwhite 3 (PW3, 1072 × 1448, "7th generation"), firmware
5.12.2.2, jailbroken, with KUAL installed

> **Build update (2026-12-25), from the first device test:** the user's Kindle reports
> a **758 × 1024** screen (line length 768), i.e. it is the **Paperwhite 6th generation
> (PW2)** on firmware 5.12.2.2, not a PW3. KUAL is not installed; the Kindle uses KPM
> and starts apps from library scriptlets in `/mnt/us/documents/`, so the app is
> installed as a KUAL extension folder plus two library scriptlets. The app reads screen
> geometry at run time and the interface scales with screen width, so the design holds
> for both 758 × 1024 and 1072 × 1448. All device facts below were confirmed by the
> first self-test on the PW2 (refresh, light, touch, power button); the alarm-wake
> FAIL it reported was a bug in the self-test's time arithmetic (monotonic clock stops
> during suspend), fixed by using wall-clock times across sleeps.

## 1. Intent

Today the user's Kindle rotates photos as a "screensaver" through two KOReader plugins
(`kindle-photo-frame/photo_frame.koplugin` and `image-downloader.koplugin`). KOReader is a
full reader: large to install, slow to start, and it must be open for the plugin to work.

The user wants one small dedicated program instead: the same behaviour, far less to
install and start. Settings are entered from a laptop browser (the Kindle screen shows the
address to open), and Start plus the other settings are also available on the Kindle
itself by tapping.

## 2. Goals, non-goals, anti-goals

### Goals

1. A single self-contained program on the Kindle, launched from KUAL, that needs no
   KOReader, `curl`, `eips`, `fbink` or web server from the device.
2. Download an image from a user-supplied URL into a user-chosen folder, with the same
   rules as the existing download plugin, except for its optional fixed filename
   (section 6.6).
3. "Start screensaver and sleep" builds a catalogue from the images in that folder, shows
   the next photo, puts the Kindle to sleep, wakes after the chosen duration, shows
   the next photo, sleeps again, and repeats.
4. The duration of each photo is a setting, in whole minutes, minimum 5.
5. An optional start time: when set, photos change at that clock time and every
   duration after it; when not set, the duration counts from the start of the
   screensaver.
6. Settings available two ways, backed by one settings file: a web page opened from the
   laptop, and tap-only controls on the Kindle screen.
7. The Kindle screen shows the address of the settings page.
8. Exiting returns the Kindle to its normal Amazon home screen. A reboot always
   restores a normal Kindle.
9. A front-light control in the app, for when the Kindle is awake. It offers every
   level the Kindle itself has. The light is off while the screensaver runs.

### Non-goals (not built in this version)

- Any reading or other KOReader feature.
- Starting automatically when the Kindle boots, or when Amazon's UI goes to sleep on
  its own. The user opens the app from KUAL each time after a reboot.
- Downloading (or any Wi-Fi use) while the screensaver is running. New files are picked
  up by starting again, or automatically once the catalogue has been used up.
- Photo editing, cropping to fill the screen, or preprocessing.
- Landscape orientation and rotation.
- Other Kindle models. Device-specific code is kept in one package so a Scribe port can
  be added later, but it is not part of this version.
- A password on the settings page.
- Changing settings while the screensaver runs (the Kindle is asleep then).

### Anti-goals (this would be a failure even if it technically works)

- Modifying Kindle system files, installing a boot service, or anything else that
  survives a reboot. The program may change runtime state only (stop/start Amazon's UI,
  tell the power daemon not to sleep the device), and must restore it on exit.
- Leaving the Kindle without a usable screen after a crash. If the program dies,
  Amazon's UI must be restarted by the launcher.
- Staying awake between photo changes, or polling in a loop, so the battery drains.
- Drawing a photo over the top of Amazon's UI while both fight for the screen.
- A file downloaded through the settings page being able to write outside the photo
  folder, or being saved under a name it chose for itself without checks.

## 3. What exists today and is reused

| Existing piece | What it does | How this app uses it |
| --- | --- | --- |
| `kindle-photo-frame/photo_frame.koplugin/main.lua` | Shuffles a folder into a playlist, re-scans when used up, skips deleted files, interval 2–1440 minutes, logs to a TSV | Behaviour is copied (catalogue rules, logging style). Not used at runtime. |
| `image-downloader.koplugin/main.lua` | Downloads the configured URL into the configured folder using `curl`; optional fixed filename; default folder `/mnt/us/pics` | Behaviour is copied. The app downloads with its own HTTP client instead of `curl`. |
| `kindle-photo-frame/raspi/app.py` | Laptop web app that serves the current photo as JPEG at `/image/current`, named after the uploaded file | Unchanged. Its address is what the user types into the URL setting. |
| `kindle-photo-frame/notes/design.md` | Bench-test checklist for the plugin | Adapted as the on-device acceptance test (section 10). |

The two KOReader plugins are left untouched and keep working; the new app reads the
same default photo folder (`/mnt/us/pics`) so existing photos are reused.

## 4. Approaches considered

**A. Shell scripts using tools already on the jailbroken Kindle.** Draw with the
Kindle's `eips` or `fbink`, download with `curl`, sleep with the RTC alarm and
`/sys/power/state`. Tiny, no compiler. Rejected: a tap menu on the Kindle is
impractical in shell, the settings web page would be clunky, and drawing a JPEG (what
the laptop app serves) is not confirmed on this firmware.

**B. One self-contained program plus a KUAL launcher (chosen).** A single static
binary of roughly 6–9 MB decodes JPEG/PNG, draws and refreshes the screen, reads taps
and the power button, sleeps and wakes, downloads over HTTP, and serves the settings
page. It is built with one command for 32-bit ARM with no cross-toolchain. The cost is
file size (still about 20 times smaller than KOReader) and one device-specific piece,
the e-ink refresh call, which is a known recipe rather than a discovery (section 7).

**C. A C program built with the Kindle cross-toolchain and the FBInk library.**
Smallest binary (a few hundred KB), with FBInk handling every device quirk. Rejected:
cross-compiler setup, static JPEG/PNG libraries, and a web server and image scaling
written in C are much more work for the same features.

Within B, the language is **Go** (author's call, section 11): pure-Go packages exist
for everything needed (image decoding, scaling, fonts, ioctls, HTTP), so the build is
`CGO_ENABLED=0` with no C toolchain, and a static 32-bit ARM Go binary is known to run
on jailbroken Kindles.

How the screen refresh is done: **the program makes the same e-ink refresh call KOReader
makes for itself.** KOReader issues the `MXCFB_SEND_UPDATE` ioctl directly from its own
code (`koreader-base/ffi/framebuffer_mxcfb.lua`, constants in `ffi/mxcfb_kindle_h.lua`);
it uses FBInk only in its launcher script, to clear the screen and print status text.
This is the call the user's Paperwhite 3 already exercises every time the existing
plugin changes a photo.

## 5. What the user sees and does

### 5.1 Opening the app

In KUAL (the standard jailbreak launcher), tap **Kindle Photo Frame**. Amazon's UI is
stopped, Wi-Fi stays connected, and the Kindle shows the menu screen.

```text
┌────────────────────────────────┐
│  Kindle Photo Frame            │
│                                │
│  Settings page — open on your  │
│  laptop's browser:             │
│  http://192.168.1.50:8080      │
│                                │
│  Photo folder: /mnt/us/pics    │
│  Photos in folder: 14          │
│  Front light     ◀ 12 ▶       │
│                                │
│  Change photo every            │
│       ◀  0 h ▶   ◀ 15 min ▶    │
│  1 h = 60 min · 3 h = 180      │
│  6 h = 360 · 12 h = 720        │
│  18 h = 1080 · 24 h = 1440     │
│                                │
│  Start time   [ Off ]          │
│       ◀ 08:00 ▶                │
│                                │
│ ┌────────────────────────────┐ │
│ │ Start screensaver and sleep│ │
│ └────────────────────────────┘ │
│ ┌────────────────────────────┐ │
│ │      Reshuffle photos      │ │
│ └────────────────────────────┘ │
│  ┌────────────┐ ┌───────────┐  │
│  │  Download  │ │   Exit    │  │
│  │  now       │ │ to Kindle │  │
│  └────────────┘ └───────────┘  │
│  Last download: beach-kindle.jpg  │
└────────────────────────────────┘
```

(Exact layout, spacing and wording are the builder's. Everything shown must be
readable at arm's length on the Paperwhite 3 and tappable with a fingertip.)

### 5.2 On the Kindle (taps only)

| Control | What it does |
| --- | --- |
| Address line | Shows where to open the settings page. If Wi-Fi is not connected, says so instead of an address. |
| Photo folder | Tap to open a list of folders on the device to choose from. |
| Front light | A stepper for the Kindle's light level, from 0 (off) to the highest level the Kindle has. On the Paperwhite 3 that is 0 to 24. It applies while the app is awake; the light is off during the screensaver. |
| Duration | Two steppers: hours (0–24) and minutes (0–55 in steps of 5). Valid values are whole minutes from 5 to 1440. The cue line with the hour-to-minute equivalents is always shown. |
| Start time | A switch (Off by default). When On, a stepper sets the time in hours and minutes. |
| Start screensaver and sleep | The only control that starts the screensaver (section 6.2). |
| Reshuffle photos | Gives the photos not yet shown in the current round a new random order. It does not start the screensaver; that order is used the next time the screensaver is started (section 6.3). |
| Download now | Downloads the image at the configured URL into the photo folder and shows the result under the buttons. |
| Exit to Kindle | Stops the app and returns to Amazon's home screen. |

The image URL is shown read-only on the Kindle; it is typed only in the browser.

### 5.3 In the laptop browser

A small page at the address shown on the Kindle, with:

- Image URL (text field).
- Photo folder (text field).
- Change photo every (number field, whole minutes 5–1440) with the same cue line.
- Start time (checkbox to enable, time field).
- Front light (a control with the same levels as on the Kindle).
- Buttons: **Save**, **Download now**, **Start screensaver and sleep**, **Reshuffle
  photos**.
- Status area, refreshed every few seconds: number of photos in the folder, last
  download result or error, whether the screensaver is running.

There is no password: like the existing laptop app, the page is trusted on the home
network (section 9).

### 5.4 Pressing the power button

- In the menu: nothing. The screensaver is started only by its own button, on the
  Kindle or on the web page (user's decision).
- During the screensaver: returns to the menu.

## 6. Behaviour

### 6.1 Menu mode

- The app is awake, the menu is on screen, and the settings page is served.
- The front light is at the level chosen in the app.
- Amazon's power daemon is told not to blank the screen or sleep the device on its own
  while the app runs; this is restored on exit.
- There is no automatic start of the screensaver after idle time in this version
  (author's call, section 11). The user starts it or exits.

### 6.2 Start and the catalogue

**Start screensaver and sleep** is the only control that starts the screensaver.

1. The folder is scanned, including subfolders, for `.jpg`, `.jpeg` and `.png` files
   (case-insensitive); files whose name starts with a dot are ignored.
2. If there are no images, a message says so and the app stays in the menu.
3. If the app already holds a catalogue from an earlier start and the folder holds
   exactly the same image files, that catalogue is kept, in its current order,
   including any reshuffle. Otherwise the scanned files are shuffled and become the
   new catalogue.
   - Starting again after photos were added to or removed from the folder therefore
     builds a new catalogue, as the user asked.
   - Starting again when the folder has not changed continues the current catalogue,
     which is what makes Reshuffle useful.
4. The next photo not yet shown in the current round is shown, the next change time is
   computed (section 6.4), and the Kindle goes to sleep.

The catalogue is kept in memory for as long as the app is open, including when the user
returns to the menu. It is not saved to a file.

### 6.3 The screensaver: draw, sleep, wake

The app runs a loop:

1. Decode the next photo, scale it, draw it to the screen buffer, and do one full
   e-ink refresh (a clean flash, no ghosting).
2. Save the next change time, set the alarm, and suspend the device. The suspend call
   blocks; the program continues only when the device wakes.
3. On wake, decide why:
   - A power-button press is pending: go back to the menu (section 6.1).
   - The current time has reached the saved change time: show the next photo and go
     to step 1.
   - Anything else (for example the charger was plugged in): set the same alarm again
     and go back to sleep.
4. When the catalogue is used up, re-scan the folder and build a new catalogue, so
   photos added during the run appear after one full round.

Rules for the catalogue:

- Shuffled order.
- A photo is never shown twice in a row when the catalogue wraps (if there is more
  than one photo).
- A file that has disappeared since the catalogue was built is skipped.
- A file that fails to decode is skipped and logged; the app moves on to the next one.
  If every file fails, the app shows a message and returns to the menu.

Reshuffling:

- **Reshuffle photos** gives the photos that have not been shown yet in the current
  round a new random order. Photos already shown in this round stay counted as shown.
- It does not start the screensaver. The app stays in the menu. The new order is used
  the next time **Start screensaver and sleep** is used.
- If the app holds no catalogue yet, Reshuffle first reads the folder and builds the
  catalogue, then shuffles it. It still does not start the screensaver.
- Every photo still appears once before the folder is re-read.
- The rule against showing the same photo twice in a row still applies.

How a photo is drawn:

- Portrait, on the Paperwhite 3's 1072 × 1448 screen.
- The whole photo is visible, scaled to fit, centred on a white background. Nothing is
  cropped (author's call, section 11). The laptop app can already crop a photo to the
  screen's shape when the user wants it full-screen.
- Photos are scaled at display time; no preprocessing is needed. A photo larger than
  50 megapixels is skipped and logged, because decoding it could need more memory
  than the Kindle has (author's call, section 11).
- A photo whose file carries an EXIF orientation tag, as phone photos do, is shown
  upright.

The front light is switched fully off when the screensaver starts. When the app returns
to the menu, the light goes back to the level chosen in the app. A stock Kindle and the
existing plugin also go dark when the Kindle sleeps, and a light left on overnight would
use more battery than everything else in this app put together. On the Paperwhite 3,
"off" means writing to the light's own control file: the usual power-daemon setting of
zero does not really switch this model's light off (section 7).

Between changes the Kindle is fully asleep, with Wi-Fi left as it is and no polling.

### 6.4 When the next change happens

The duration is in whole minutes from 5 to 1440.

**Start time Off (default).** The first change happens one duration after Start. Each
later change happens one duration after the previous change was due, so the timing
does not drift by the few seconds each change takes.

**Start time On.** The user sets a clock time, for example 08:00. Changes are due at
08:00, then 08:00 + duration, 08:00 + 2 × duration, and so on. The first photo appears
as soon as Start is pressed; the next change is the next of those times.

- If the start time has already passed today, the next change is simply the next
  scheduled time from now. With 08:00 and 15 minutes, photos always change on the
  quarter-hours.
- If the next scheduled time is less than 2 minutes away, which is too soon for the
  Kindle to have gone to sleep, the change waits for the time after that.
- The start time is interpreted in the Kindle's own local clock (the time the Kindle
  shows).

Changing the duration or start time takes effect the next time the screensaver is
started.

### 6.5 Leaving

- Power button during the screensaver: back to the menu.
- **Exit to Kindle** in the menu: the app restores the power-daemon setting, leaves the
  front light at the level chosen in the app, restarts Amazon's UI, and quits. The home
  screen appears after the usual restart delay.
- A crash of the program: the launcher restarts Amazon's UI (section 8.3).
- A reboot at any time: Amazon's UI starts normally; nothing of the app is installed
  as a service.

### 6.6 Download

Available from the Kindle menu and from the web page, in menu mode only.

1. Download the image at the configured URL (HTTP or HTTPS), with a 60-second limit
   and a 20 MB size limit.
2. Name the file the way the existing plugin does: the name sent by the server, else
   the last part of the URL. Strip any directory part; a name that is empty, or
   contains a path separator or `..`, is replaced by `photo-<date-time>.jpg`. Only
   `.jpg`, `.jpeg` and `.png` names are accepted; anything else is replaced the same
   way.
3. Check that the downloaded bytes decode as a JPEG or PNG before saving. Save to a
   temporary name in the photo folder, then rename to the final name, so an interrupted
   or invalid download never leaves a broken file behind.
4. A file with the same name is replaced (re-downloading the same photo does not
   create duplicates). The result or the error is shown on the Kindle screen and on
   the web page, and logged.

There is no "fixed filename" option as in the existing download plugin (author's call,
section 11): every download keeps its own name, so repeated downloads build a slideshow
in the folder.

Downloading the same photo twice replaces it; downloading a different photo adds a
file. The catalogue includes it at the next Start.

### 6.7 Settings

One file, in JSON, at `/mnt/us/kindle-photo-frame/settings.json`:

| Setting | Default | Notes |
| --- | --- | --- |
| `url` | empty | Image URL |
| `folder` | `/mnt/us/pics` | Download destination and the screensaver's photo folder. Must be inside `/mnt/us`. |
| `interval_minutes` | 15 | Whole minutes, 5–1440 |
| `start_time_enabled` | false | |
| `start_time` | `08:00` | Hours and minutes, local time; used only when enabled |
| `light_level` | the level the light had when the app was first started | 0 is off; 0–24 on the Paperwhite 3. Applies while the app is awake. |
| `web_port` | 8080 | Port of the settings page |

- The photo folder must be inside the Kindle's user storage (`/mnt/us`). Any other
  path is rejected with a message, on the web page and on the Kindle.
- The web page and the on-device controls both edit this file; a change in one place
  shows in the other.
- The file may also be edited by hand over USB, but the web page is the normal way.
- If the file is missing, any value is out of range, or the file cannot be parsed,
  defaults are used for the affected values and the web page's status area says so.
  The app must not fail to start because of a bad settings file.

### 6.8 When something goes wrong

| Situation | What happens |
| --- | --- |
| No URL set and Download pressed | A message says no URL is set. |
| Download fails (no connection, timeout, not an image) | An error message on the Kindle screen and the web page; nothing is saved. |
| No photos in the folder and Start pressed | A message says so; the app stays in the menu. |
| Every photo fails to display | A message says so; the app returns to the menu. |
| Wi-Fi not connected | The menu says Wi-Fi is off instead of showing an address; Start and the screensaver still work. |
| The program crashes | The launcher restarts Amazon's UI. |
| The launcher itself is killed | Holding the power button restarts the Kindle, which boots normally. |

## 7. Device facts the build relies on

All of these are for the Paperwhite 3. The user's device runs firmware 5.12.2.2; the
facts below were verified by others on a Paperwhite 3 with firmware 5.16.2.1.1, which is
the same hardware. Items marked "verify" must be confirmed on the user's device in the
first on-device test (section 10) before the rest is built on them.

| Fact | Source |
| --- | --- |
| Screen buffer: 1072 × 1448, 8 bits per pixel grayscale, row length 1088 bytes (rows are padded), driver `mxc_epdc_fb`, device `/dev/fb0`. Read the geometry from the driver at run time rather than hard-coding. | paperwhite-weather `docs/DEVICE.md`, verified on a PW3; `eips -i` |
| Refresh: write pixels to the buffer, then send the `MXCFB_SEND_UPDATE` ioctl (`0x4048462e`) with a full-screen region, waveform mode GC16 (`2`) and a full update, then wait for completion with `MXCFB_WAIT_FOR_UPDATE_COMPLETE` (`0xc008462f`). The PW3 uses the standard `mxcfb_update_data` layout (not the newer `_zelda`/`_rex` variants). Verify. | KOReader `koreader-base/ffi/framebuffer_mxcfb.lua`, `ffi/mxcfb_kindle_h.lua`; FBInk `eink/mxcfb-kindle.h` |
| Power button and touch are separate input devices (`max77696-onkey` and `cyttsp4_mt` on the PW3). Find them by name at run time; do not assume `/dev/input/event0` and `event1`. Verify the touch coordinates match the portrait screen. | paperwhite-weather `docs/DEVICE.md` |
| Sleep and timed wake: write the wake time (seconds since 1970) to `/sys/class/rtc/rtc0/wakealarm` (write `0` first to clear), then write `mem` to `/sys/power/state`. The write blocks until the device wakes, on the alarm or on the power button. | paperwhite-weather `docs/DEVICE.md` (90-second test); kindle-monitoring; kindle-home-assistant-panel; cgil/Kindle-Photo-Frame |
| `lipc-set-prop com.lab126.powerd preventScreenSaver 1` stops the power daemon from blanking or sleeping the device on its own; it stays set while Amazon's UI is stopped. The power daemon is a separate service and keeps running when the UI is stopped. Verify that it does not change the alarm or react to the power button while the app runs. | paperwhite-weather `docs/DEVICE.md`; kindle4-weather-display |
| Front light on the Paperwhite 3: levels 0–24, where 0 is off. The level is read and written through the Kindle's light control file, `/sys/class/backlight/max77696-bl/brightness`. Setting the power daemon's `flIntensity` to 0 does not really switch the light off on this model, so the app writes the control file, as KOReader does. KOReader turns the light off when the Kindle sleeps and restores it on resume. Verify. | KOReader `frontend/device/kindle/device.lua` (Paperwhite 3 entry), `frontend/device/kindle/powerd.lua` |
| Wi-Fi stays connected while Amazon's UI is stopped, and across sleep and wake. Verify. | paperwhite-weather `docs/DEVICE.md` |
| Stopping Amazon's UI: on the Paperwhite 3's firmware it is the upstart job `lab126_gui`, stopped with `stop lab126_gui` and restarted with `start lab126_gui` (only very old firmware uses `/etc/init.d/framework stop`). The stop sends SIGTERM to the process group, which kills a script launched by KUAL unless it traps the signal. KOReader's script detects which kind of init the device uses; do the same. | KOReader `platform/kindle/koreader.sh` (`--framework_stop` path) |
| Executables on `/mnt/us` have no permission bits; copy the binary to `/var/tmp`, make it executable, and run it from there. | KOReader `platform/kindle/koreader.sh` (does this for `fbink`) |
| KUAL extension format (folder under `/mnt/us/extensions/`, `config.xml`, `menu.json`, scripts in `bin/`). | KUAL documentation; KOReader `platform/kindle/extensions/koreader` as an example |
| A static Go binary built with `CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7` runs on jailbroken Kindles. The PW3's Cortex-A9 is ARMv7 with VFPv3, which `GOARM=7` requires. Verify on the device. | blockhead.consulting "Run Your Own Binaries on a Jailbroken Kindle Scribe"; simsor/go-kindle; lennardollesch/kindle-utils |

## 8. Technical design

### 8.1 Parts

| Part | Responsibility | Go packages |
| --- | --- | --- |
| Settings | Load, validate, save the settings file; defaults | standard library (`encoding/json`) |
| Catalogue | Scan folder, shuffle, iterate, skip missing or broken files, rebuild when used up | standard library |
| Schedule | Compute the next change time from the duration, start time and current time (section 6.4) | standard library |
| Display | Read screen geometry; a grayscale canvas the size of the screen; decode JPEG/PNG; scale to fit; draw text; write to the screen buffer; refresh | `image`, `image/jpeg`, `image/png`, `golang.org/x/image/draw`, `golang.org/x/image/font`, `golang.org/x/image/font/opentype`, `golang.org/x/image/font/gofont`, `golang.org/x/sys/unix` |
| Input | Find the power-button and touch devices; read taps (position, press and release) and power presses | `golang.org/x/sys/unix` |
| Power | Set the RTC alarm, suspend, report why the device woke | `golang.org/x/sys/unix` |
| Device | Stop and restart Amazon's UI, set and restore the power-daemon flag, read and set the front-light level, find the Kindle's own IP address and local time zone | `os/exec` (fixed arguments, never a shell string), standard library |
| Download | Download with limits, choose and check the file name, validate the image, save atomically | `net/http`, `mime`, `image` |
| Web page | Serve the page and a small JSON API (get status, save settings, download, start) | `net/http` |
| App | The two modes (menu, screensaver) and the loop in section 6.3 | — |

All device-specific code lives in the Display, Input, Power and Device parts. Nothing
else may refer to Kindle files, devices or commands.

### 8.2 Install layout on the Kindle

```text
/mnt/us/extensions/kindle-photo-frame/   KUAL extension
├── config.xml
├── menu.json                             one item: "Kindle Photo Frame"
└── bin/
    └── kindle-photo-frame.sh             launcher
/mnt/us/kindle-photo-frame/               copied here by the launcher
├── kindle-photo-frame                    the program
├── settings.json
└── kindle-photo-frame.log
/mnt/us/pics/                             default photo folder (existing)
```

The project is a new top-level folder, `kindle-photo-frame/`, beside the existing
`kindle-photo-frame/` and `image-downloader.koplugin/` folders, with the source, the
KUAL extension files, a build script and an on-device test checklist.

### 8.3 Launcher script

Run by KUAL when the item is tapped. It must:

1. Trap SIGTERM so the framework stop does not kill it (see section 7).
2. Copy the program to `/var/tmp`, make it executable.
3. Stop Amazon's UI and wait for the stop to finish.
4. Run the program.
5. In an exit trap, whatever the reason (normal exit, crash, signal): make sure the
   power-daemon flag is restored, remove the copied program, and restart Amazon's UI,
   which takes over the front light again.

KOReader's launcher does the same steps in its `--framework_stop` mode and is the
reference for the exact commands and wait times.

### 8.4 Build

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 \
  go build -trimpath -ldflags '-s -w' -o kindle-photo-frame ./cmd/kindle-photo-frame
```

Expected result: one static 32-bit ARM executable of about 6–9 MB. A build script
produces a ZIP of the KUAL extension folder to copy to the Kindle over USB.

### 8.5 Logging

`/mnt/us/kindle-photo-frame/kindle-photo-frame.log`, appended, rotated to `.old` at
256 KB (the same limit as the existing plugin). One line per event: app started and
stopped; mode changes; catalogue built (number of photos); each photo shown (file
name, milliseconds); alarm set (time); wake and its reason; each download and its
result; errors and skipped files. Logging is always on; it is a handful of lines per
photo change.

### 8.6 Self-test mode

A command-line flag (`--selftest`) prints, and also draws on the screen, what the
program found: screen geometry, whether a refresh succeeded and how long it took, the
input devices found, the RTC and power-state paths, the time zone, the IP address, and
the settings as loaded. This is the first thing run on the device and the tool for
diagnosing a device that behaves differently.

## 9. Security and safety

- **Settings page.** No password, as with the existing laptop app; it is trusted on
  the home network. Anyone who can reach the Kindle on the network can change the
  settings, start the screensaver, and make the Kindle download a URL. The download
  can only write image files into the configured folder; it cannot run programs or
  write elsewhere. A password can be added later if the Kindle is ever used on an
  untrusted network.
- **Download.** Only `http` and `https` URLs. Time and size limits (section 6.6). The
  file name is sanitized and restricted to image extensions. The bytes must decode as
  an image before being saved. Save via a temporary file and rename.
- **Device commands.** The program runs as root on the Kindle (KUAL runs extensions as
  root). It runs the few device commands it needs (stop and start Amazon's UI, set the
  power-daemon flag) with fixed arguments through `os/exec`; it never builds a shell
  command line, and no user-supplied value (URL, folder) is ever passed to a shell.
- **Folder setting.** The photo folder must be inside `/mnt/us`, the Kindle's user
  storage. Downloads are written only inside it, and the screensaver only reads image
  files from it, so nothing outside user storage is ever written.
- **Nothing persists.** No system file is changed; all changes are runtime state that
  a reboot clears (section 2).

## 10. Testing and acceptance

### 10.1 On the host (no device needed)

Automated tests for every part that does not touch Kindle hardware:

- **Schedule:** start time off (first change one duration after Start; no drift);
  start time on with the time ahead, already passed, and exactly on a slot; the
  2-minute guard; wrap past midnight; the minimum (5) and maximum (1440) durations.
- **Catalogue:** scan with subfolders and mixed-case extensions; dot files ignored;
  shuffle contains every file once; no immediate repeat across the wrap; missing and
  broken files skipped; rebuild when used up; empty folder; reshuffle keeps exactly the
  photos not yet shown, changes their order, never repeats the photo just shown, and
  behaves sensibly with zero or one photo left. Start with an unchanged folder keeps
  the catalogue and its order; Start after a file was added or removed builds a new
  catalogue.
- **Settings:** defaults for a missing file; defaults per value for out-of-range or
  malformed values; save and reload round-trip.
- **Download:** with a local test server — server-provided name, name from the URL,
  names with path separators or `..` replaced, non-image extension replaced, non-image
  bytes rejected, size limit, timeout, same name replaces, nothing saved on failure.
- **Web page:** every action of the API with a local test server; invalid input
  rejected with a message.
- **Display:** the fit calculation (portrait and landscape photos, larger and smaller
  than the screen) and grayscale conversion, checked on the canvas without hardware.
- **Power and Input:** the decision logic for "why did the device wake" given a time
  and a pending button press, with the hardware access isolated behind an interface.

### 10.2 On the Kindle, in order

1. **First contact (the throwaway test):** install the KUAL extension folder and start
   the program's self-test from it, so no SSH access is needed. The self-test must
   show: one JPEG drawn full-screen with one clean flash; the front light going off and
   coming back; a sleep of 90 seconds on the alarm, ended by that alarm; and the device
   waking when the power button is pressed. The alarm is logged before and after the
   sleep, to show that nothing else changed it. Nothing else is built on these pieces
   until this passes. If something fails:
   - Power button does not wake the device (only in that case; it is not expected):
     every alarm is capped at 60 minutes, so that the device wakes briefly at least
     once an hour, finds no change due, and sleeps again. Without this the user could
     be stuck until the next photo change, up to 24 hours.
   - The power daemon changes the alarm or reacts to the power button: the next
     experiment is stopping the `powerd` job while the app runs and restarting it on
     exit. If that breaks charging or the power-button restart, stop and bring the
     options to the user.
2. **Launcher:** the KUAL item opens the app; Amazon's UI is stopped; the menu is
   shown with the right address; Exit returns to the home screen; killing the program
   by hand also returns to the home screen.
3. **Settings page:** open from the laptop; change each setting; see it on the Kindle;
   change it on the Kindle; see it on the page.
4. **Download:** download from the laptop app; the file appears in the folder; wrong
   URL and non-image give an error and save nothing.
5. **Screensaver:** with a 5-minute duration, confirm at least three changes without
   touching the Kindle; each photo fills the width or height, is upright, and has a
   clean refresh; the power button returns to the menu. Pressing the power button in
   the menu does not start the screensaver. Tap Reshuffle photos (the menu stays), then
   tap Start screensaver and sleep: the screensaver continues with a different photo
   than the one that was due next, and every photo still appears once in the round.
6. **Start time:** set a start time a few minutes ahead with a 5-minute duration;
   confirm the first change happens at that time and the next one 5 minutes later.
7. **Recovery:** reboot during the screensaver; the Kindle starts normally.

### 10.3 Acceptance

- The checklist in 10.2 passes on the user's Paperwhite 3.
- From opening the KUAL item to seeing the menu takes a few seconds, and to the first
  photo a few seconds more.
- Battery use is a target, not a release gate; the gate is the checklist in 10.2. The
  target is that a night at a 15-minute duration uses no more battery than the
  existing KOReader plugin, comparing battery percentage lost per hour. No baseline
  measurement for the plugin exists in this repository, so this comparison is an
  optional follow-up and needs three nights on each setup, as described in
  `kindle-photo-frame/notes/design.md`. Both setups are measured with Wi-Fi off (put
  the Kindle in airplane mode before starting the app; the screensaver does not need
  Wi-Fi) and with the front light off during sleep.
- The Kindle returns to its normal home screen after Exit, after a crash, and after a
  reboot.

## 11. Decisions made by the author on the user's behalf

These were not said by the user. Each is a call made while designing, with the reason,
and each can be changed.

| Decision | Reason |
| --- | --- |
| The language is Go | Builds to one static 32-bit ARM binary with no C toolchain; has pure-Go packages for every need; known to run on jailbroken Kindles |
| Amazon's UI is **stopped** while the app runs, not just hidden | The app does its own sleep and wake. With Amazon's UI stopped nothing else draws on the screen, tries to show its own screensaver, or sleeps the device, and about 100 MB of memory is freed. KOReader hides it by default and stops it only with an option because it needs Amazon's power management; this app does not. Cost and risk: returning to the home screen takes the usual restart delay (roughly 10–30 seconds instead of about one), and on some firmware versions Amazon's UI has been known to come back wrong after being stopped, needing a reboot (holding the power button). Nothing is damaged in that case, and the return to the home screen is tested early (10.2, step 2). If the restart proves unreliable on this device, work stops and the choice comes back to the user: accept it (a reboot recovers), or keep Amazon's UI running and hide it as KOReader does by default. The second option breaks the anti-goal about the photo and Amazon's UI fighting for the screen, and needs extra work to stop Amazon's own screensaver from drawing over the photo, so it is not a drop-in fallback. |
| The power button does nothing in the menu | The user said the screensaver starts only from its own button |
| The program sleeps the device itself (RTC alarm + `/sys/power/state`) instead of going through Amazon's power daemon | The standard way for standalone jailbreak apps, verified on the Paperwhite 3. Using Amazon's daemon means depending on the framework the app has just stopped. |
| Photos are shown whole, on a white background, never cropped | Predictable and never cuts off a subject; the laptop app can crop to the screen's shape when a full-screen photo is wanted |
| Catalogue: shuffled, rebuilt at every Start and when used up, JPEG and PNG only, subfolders included | Matches the existing plugin's behaviour and the user's description ("it creates its own catalogue") |
| Duration 5–1440 whole minutes; the Kindle steppers move in steps of 5; the browser accepts any whole number in range | The user set the minimum at 5; 1440 is one day, as in the existing plugin |
| Duration shown as hours and minutes steppers on the Kindle | A single stepper from 5 to 1440 would take too many taps |
| 2-minute guard for the start time | The Kindle must be asleep before the alarm fires |
| Defaults: folder `/mnt/us/pics`, duration 15 minutes, start time off, port 8080, URL empty | Folder and duration match the existing plugin; the user already has photos there |
| Settings file is JSON at `/mnt/us/kindle-photo-frame/settings.json` | One file for both the web page and the on-device controls |
| No password on the settings page | Same trust as the existing laptop app on the home network; can be added later |
| No automatic start at boot, and no automatic start after idle time in the menu | Not asked for; the user starts it explicitly. An idle auto-start can be added later if the menu is ever left open by mistake. |
| No support for other Kindle models in this version | The user named the Paperwhite 3; device code is kept separate so more can be added |
| Download limits: 60 seconds, 20 MB, JPEG/PNG only | A photo for this screen is well under these; they stop a wrong URL from filling the disk or hanging |
| Logging always on, small and rotated | Needed to diagnose device-specific behaviour; a few lines per photo change |
| New top-level folder `kindle-photo-frame/`; the existing plugins are left as they are | The two tools stay independent; the user can keep using either |
| Front light off while the screensaver runs; a light control in the app and on the web page sets the level for when the Kindle is awake, and that level is kept on exit | Off during sleep matches a stock Kindle and the existing plugin, and a light left on overnight would dominate battery use. The awake level is the user's choice, as the user asked. |
| The download plugin's optional fixed filename is not carried over | A fixed name would make every download overwrite one file, so the folder could never grow into a slideshow |
| Photos with an EXIF orientation tag are shown upright | Phone photos are a common source and would otherwise appear sideways. Photos from the laptop app are already upright; photos copied directly may not be |
| Photos larger than 50 megapixels are skipped and logged | Decoding a larger image could exhaust the Kindle's memory and end the screensaver |
| The photo folder must be inside `/mnt/us` | Keeps the promise that nothing outside the Kindle's user storage is ever written, even though the settings page has no password |
| Battery use is a target, not a release gate | No baseline measurement exists, and one night's battery percentage is too coarse to judge |
| Reshuffle applies to the photos not yet shown in the current round and does not start the screensaver (user's decision) | To make that useful, Start keeps the current catalogue and its order when the folder is unchanged, and builds a new catalogue when photos were added or removed |
| The first on-device test runs through the KUAL launcher, in self-test mode | KUAL is a prerequisite anyway; no SSH access is needed |

## 12. Left to the builder

- Package layout inside `kindle-photo-frame/`, names, and how the on-screen widgets
  (buttons, steppers, switch, folder list) are drawn and hit-tested. Any tap-only
  control that reaches every valid duration and start time in a reasonable number of
  taps is acceptable.
- Exact text of messages, the layout of the menu and the web page, and which font to
  embed (the Go fonts from `golang.org/x/image/font/gofont` are one pure-Go option).
- The exact structure layouts and ioctl wrappers for the refresh, taken from KOReader's
  `ffi/mxcfb_kindle_h.lua` and FBInk's `eink/mxcfb-kindle.h`; how the panel temperature
  and update marker are supplied; and how completion is waited for.
- How input devices are found by name, and how touch coordinates are mapped to the
  portrait screen (verify with a diagnostic in `--selftest`).
- How the highest light level is discovered on the device (KOReader uses 24 for the
  Paperwhite 3). The control offers every level from 0 up to that maximum.
- How the Kindle's local time zone is found and loaded so "08:00" matches the clock
  the Kindle shows (a program started outside Amazon's UI may not inherit a time-zone
  setting). If it cannot be determined, fall back to one fixed zone, say which one on
  the settings page, and log it.
- How the wake reason is detected in practice (pending button events, current time
  against the saved change time, or a wakeup counter under `/sys/class/rtc/`).
- The scaler: quality against speed on the Paperwhite 3's processor. Aim for a few
  seconds per photo, not tens.
- The exact launcher commands and wait times, modelled on KOReader's `--framework_stop`
  path, and the KUAL `config.xml` and `menu.json` contents.
- What happens when a USB cable is plugged in while the app is open (the Kindle may or
  may not expose its storage while Amazon's UI is stopped). If storage is not
  available from inside the app, the menu should tell the user to exit first; the user
  must never be left guessing.
- Whether the program can ask the Kindle to join known Wi-Fi when none is connected
  (`lipc-set-prop com.lab126.wifid enable 1` is reported to work). If not, the menu
  says Wi-Fi is off.
- How to run the host tests and the build in one command each, and how the on-device
  checklist is written down.

## 13. Prerequisites on the Kindle

- Jailbroken Paperwhite 3 (already done: the KOReader plugins run on it).
- KUAL installed (the standard jailbreak launcher). The app is started only from
  KUAL, including the first on-device test. If it is not installed yet, it is
  installed with the same package method as the rest of the jailbreak.
- The Kindle's firmware version: 5.12.2.2, as reported by the user.
- Wi-Fi connected when the settings page or Download is to be used; not needed for the
  screensaver itself.
