# Kindle Photo Frame

Turn a jailbroken Kindle into an offline, low-power photo frame.

This repository contains three related projects that can be used together or on their
own:

| Project | Where | What it is | Runs on | Needs |
| --- | --- | --- | --- | --- |
| **Kindle Photo Frame app** (standalone) | [`app/`](app/README.md) | One small Go program that downloads images, builds a shuffled photo catalogue, rotates the photos on a timer or at a set start time, sleeps and wakes the Kindle itself, and offers settings on the Kindle screen and in a laptop browser. **No KOReader.** | The Kindle | Jailbroken Kindle; KPM-style library entry or KUAL |
| **KOReader plugins** | [`koreader-plugins/photo_frame.koplugin`](koreader-plugins/photo_frame.koplugin/README.md), [`koreader-plugins/image-downloader.koplugin`](koreader-plugins/image-downloader.koplugin/README.md) | The original approach: a photo-rotation plugin and an image-download plugin that run inside KOReader. | The Kindle (inside KOReader) | Jailbroken Kindle with KOReader |
| **Photo prep server** (`raspi`) | [`raspi/`](raspi/README.md) | A LAN web app: upload a photo, crop/resize/dither it for the Kindle's e-ink screen, then host the result for the Kindle to download. | Raspberry Pi, laptop or any LAN machine | Python 3 or Docker |
| Shared tools | `tools/`, `packaging/`, `tests/`, `3d_frame_files/` | Desktop Photo Prep app and CLI (used by the server), plugin packager, test suites, 3D-printable frames. | Any PC | Python 3 / a 3D printer |

## Releases

See [Releases](https://github.com/asmaurya/kindle-photo-frame/releases) (current: **v1.0**; notes in
[`release-notes/v1.0.md`](release-notes/v1.0.md), history in [`CHANGELOG.md`](CHANGELOG.md)). Each release
carries:

| Asset | What it is |
| --- | --- |
| `kindle-photo-frame-install.zip` | The standalone Kindle Photo Frame app — extract at `/mnt/us/` on the Kindle |
| `Kindle-Photo-Frame-Plugin.zip` | The KOReader Photo frame plugin (`photo_frame.koplugin`) |
| `Kindle-Photo-Prep-Windows-x64.zip` | Optional desktop Photo Prep app for preparing photos |
| `SHA256SUMS.txt` | Checksums of the archives |

The macOS Photo Prep app is not built in CI (GitHub-hosted macOS runners are not allocated for
this fork); build it locally from `packaging/KindlePhotoPrep.spec` if you need it.

Pushing a `v*` tag builds all of these in CI (`.github/workflows/release.yml`) and publishes the
release with the notes from `release-notes/<tag>.md`.

## How the pieces fit together

```text
 photo (laptop)
      │  upload in browser
      ▼
 raspi/ photo prep server  ──►  serves  http://<server>:8765/image/current   (JPEG, Kindle-sized)
   (crop, resize, grayscale,        and    http://<server>:8765/epub/current   (cover EPUB)
    e-ink dithering, optional)
                                       │
                    ┌──────────────────┴───────────────────┐
                    ▼                                      ▼
   Kindle Photo Frame app (app/)               KOReader image-downloader plugin
   Tools: Settings page → Download now          Tools → Image Downloader → Download image now
                    │                                      │
                    ▼                                      ▼
            /mnt/us/pics  ◄──────────── or copy files over USB ────────────┘
                    │
                    ▼
   Slideshow on the sleeping Kindle:
     • app/  → "Start screensaver and sleep"        (no KOReader needed — recommended)
     • photo_frame.koplugin → Tools → Photo frame   (inside KOReader)
```

Pick **one** of the two Kindle-side tools: the standalone app (recommended — nothing else
to install and the Kindle stays a Kindle) **or** the KOReader plugins (if you already use
KOReader). The **raspi** server is optional: any URL that serves a JPEG works with the
app's download feature.

## Repository layout

```text
.
├── app/                               Standalone Kindle Photo Frame app (Go, no KOReader)
│   ├── cmd/kindle-photo-frame/        Program entry point
│   ├── internal/                      app loop, catalogue, schedule, photo, display, input,
│   │                                  power, device, download, settings, web UI
│   ├── kual/kindle-photo-frame/       KUAL extension (config.xml, menu.json, launcher)
│   ├── kpm/Kindle Photo Frame.sh      Library entry (KPM-style scriptlet)
│   ├── tools/build.sh                 Test + cross-compile + install zip
│   └── docs/                          design, implementation plan, on-device test checklist
├── koreader-plugins/
│   ├── photo_frame.koplugin/          KOReader plugin: rotate photos while the Kindle sleeps
│   └── image-downloader.koplugin/     KOReader plugin: download an image URL into a folder
├── raspi/                             LAN photo-processing web server (+ Docker, deploy script)
├── tools/                             Photo Prep desktop app/CLI, plugin packager, tests helper
├── tests/                             Python unit tests for tools + plugins packaging
├── packaging/                         PyInstaller spec for the Photo Prep app
├── docs/                              Preprocessing controls, development and release notes
├── notes/                             Design notes and bench-test plans from the plugin work
├── 3d_frame_files/                    Printable frames for Kindle Paperwhite 3 and Scribe 1
└── .github/workflows/                 CI: Python tests + Lua syntax + Go app tests/build
```

## 1. Kindle Photo Frame app (standalone, `app/`)

**Recommended** if you want a small dedicated photo frame on a jailbroken Kindle without
KOReader.

**Tested on:** Kindle Paperwhite 6th generation (PW2, 758×1024 screen), firmware
5.12.2.2. The screen geometry is read from the driver at run time and the interface
scales with screen width, so a Paperwhite 3 (1072×1448) gets the same interface layout
(the PW3 has not been run end-to-end).

What it does:

- **Menu on the Kindle:** Wi-Fi status indicator, settings-page address, photo folder
  chooser, front-light stepper (0–24), photo duration (5–1440 minutes, with the
  `1 h = 60 · 3 h = 180 · 6 h = 360 · 12 h = 720 · 18 h = 1080 · 24 h = 1440` cue),
  optional start time, **Start screensaver and sleep**, **Reshuffle photos**,
  **Download now**, **Exit to Kindle**.
- **Settings page in a browser** at `http://<kindle-ip>:8080` (the address is shown on
  the Kindle menu): image URL, folder, duration, start time, front light, port, plus
  Save / Download now / Start / Reshuffle.
- **Slideshow:** builds a shuffled catalogue of the JPEG/PNG photos in the folder (up to
  50 megapixels each, EXIF rotation applied), shows the next photo full-screen with a
  clean e-ink refresh, sets the RTC alarm and suspends; each wake shows the next photo
  and sleeps again. When the catalogue is used up it re-reads the folder; adding photos
  and starting again rebuilds it.
- **Start time:** when on, photos change at that clock time and every duration after it;
  when off, counting starts when the screensaver starts.
- **Reshuffle photos:** reorders the photos not yet shown in the current round and does
  **not** start the screensaver. **Start screensaver and sleep** is the only control
  that starts it. The power button returns to the menu during the screensaver and does
  nothing in the menu.
- **Front light:** off while the screensaver runs; the chosen level returns on wake.
- **Download:** fetches the image URL into the photo folder (name from the server, else
  the URL, sanitised to `.jpg/.jpeg/.png`, else `photo-<date-time>.jpg`), verifies the
  bytes decode as JPEG/PNG, saves atomically, and replaces a file of the same name.
- **Wi-Fi:** because stopping Amazon's UI takes Wi-Fi down, the app re-enables it
  through the Kindle's Wi-Fi daemon while the menu is open, checks real reachability, and
  shows **Wi-Fi: connected / reconnecting… / off** in the menu header. The settings page
  is reachable only while the menu is open; during the screensaver the Kindle is asleep
  and offline (by design).
- **Leaving:** **Exit to Kindle** restarts Amazon's UI. Holding the power button
  restarts the Kindle, which always boots normally — nothing is installed as a service.

### Install the app

Download `kindle-photo-frame-install.zip` from the [v1.0 release](https://github.com/asmaurya/kindle-photo-frame/releases),
or build it yourself (needs Go 1.26 or newer):

```bash
cd app
./tools/build.sh          # runs the Go tests, builds the static 32-bit ARM binary, writes dist/kindle-photo-frame-install.zip
```

Copy `app/dist/kindle-photo-frame-install.zip` to the Kindle and extract it at `/mnt/us/`:

```text
/mnt/us/extensions/kindle-photo-frame/config.xml
/mnt/us/extensions/kindle-photo-frame/menu.json
/mnt/us/extensions/kindle-photo-frame/bin/kindle-photo-frame        (static ARM binary, ~8.5 MB)
/mnt/us/extensions/kindle-photo-frame/bin/kindle-photo-frame.sh     (launcher)
/mnt/us/documents/Kindle Photo Frame.sh                             (library entry)
```

Unplug the Kindle and tap **Kindle Photo Frame** in the library (on a KPM Kindle; with
KUAL the same folder appears as a KUAL extension). See
[`app/docs/on-device-test.md`](app/docs/on-device-test.md) for the step-by-step
checklist, [`app/README.md`](app/README.md) for the full manual,
[`app/docs/design.md`](app/docs/design.md) for the design and
[`app/docs/implementation-plan.md`](app/docs/implementation-plan.md) for the plan.

The launcher stops Amazon's UI, runs the app, and always restarts the UI on the way out;
the app adds the inbound firewall rule for port 8080 while it runs (Amazon's firewall
blocks incoming connections once the UI is stopped), removes it on exit, sets the front
light through the power daemon's `flIntensity` property (and sysfs `brightness` for true
"off"), and logs everything to `/mnt/us/kindle-photo-frame/kindle-photo-frame.log`.

## 2. KOReader plugins (`koreader-plugins/`)

The original approach. Both plugins are copied into `koreader/plugins/` on the Kindle and
appear under **Tools** in KOReader.

- **`photo_frame.koplugin` — Photo frame.** Rotates photos from a folder while the Kindle
  is suspended, using KOReader's scheduled-wakeup support (`WakeupMgr`). Settings:
  photo folder, change interval (2–1440 minutes), **Start photo frame and sleep now**,
  automatic change toggle, diagnostic TSV log. Builds a shuffled playlist and re-scans
  when it is used up. Tested on Kindle Paperwhite 3 and Scribe 1st generation. See
  [`koreader-plugins/photo_frame.koplugin/README.md`](koreader-plugins/photo_frame.koplugin/README.md).
- **`image-downloader.koplugin` — Image Downloader.** Downloads an image from a
  configured URL (using the Kindle's `curl`) into a chosen folder (default
  `/mnt/us/pics`), with an optional fixed filename. Use it with the sleep-screen
  wallpaper or the Photo frame plugin. See
  [`koreader-plugins/image-downloader.koplugin/README.md`](koreader-plugins/image-downloader.koplugin/README.md).

Quick install: copy both folders into `koreader/plugins/` on the Kindle:

```text
Kindle drive/koreader/plugins/photo_frame.koplugin
Kindle drive/koreader/plugins/image-downloader.koplugin
```

(A release ZIP containing the Photo frame plugin is produced by
`python tools/package_plugin.py` → `dist/Kindle-Photo-Frame-Plugin.zip`.)

## 3. Photo prep server (`raspi/`)

A LAN web app that crops, resizes, converts to grayscale and dithers a photo for the
Kindle's e-ink screen and hosts the result — nothing is stored after the request.

```bash
cd raspi
docker compose up -d --build        # on a Raspberry Pi or any machine with Docker
# or without Docker:
pip install -r requirements.txt
PYTHONPATH=../tools:.. uvicorn app:app --host 0.0.0.0 --port 8765
```

Open `http://<host>:8765/`, upload and adjust the photo, press **Generate JPEG**, and the
Kindle app's **Download now** can fetch `http://<host>:8765/image/current` (aliases
`/cover.jpg`); **Download cover EPUB** is served at `/epub/current` (`/cover.epub`) for
stock Kindles' Display Cover. Health check: `/api/health`. SSH deploy script:
`raspi/scripts/deploy-raspi.sh`. Full details in [`raspi/README.md`](raspi/README.md).

Without the server, photos can also be prepared with the desktop **Photo Prep** app
(`tools/preprocess_gui.py`) or the CLI (`tools/preprocess_images.py`) and copied into the
photo folder; see [`docs/preprocessing.md`](docs/preprocessing.md) and
[`docs/development.md`](docs/development.md).

## Development and tests

```bash
# Python side: preprocessing tools, raspi server, plugin packaging (32 tests, includes the plugin zip check)
python -m pip install -r tools/requirements.txt
python -m unittest discover -s tests
python tools/package_plugin.py          # writes dist/Kindle-Photo-Frame-Plugin.zip
luac5.1 -p koreader-plugins/photo_frame.koplugin/main.lua koreader-plugins/photo_frame.koplugin/_meta.lua

# Standalone app (Go 1.26+)
cd app
go vet ./...
go test ./...
./tools/build.sh                        # ARM cross-build + dist/kindle-photo-frame-install.zip
```

CI (`.github/workflows/ci.yml`) runs the Python tests, the plugin packaging, the Lua
syntax check, and — in a separate job — `go vet`, `go test` and the ARM cross-build of
the app on every push and pull request.

## 3D-printed frames (optional)

[`3d_frame_files/`](3d_frame_files/) holds printable frames for the **Kindle Paperwhite
3** and **Kindle Scribe (1st gen)** (STL/F3D/STEP plus parameter CSVs). Suggested print
settings: 0.4 mm nozzle, 0.28 mm layer height, supports recommended for the inner part.

## Which project should I use?

- **Just want a photo frame without KOReader** → build and install `app/`.
- **Already use KOReader** → install the two plugins from `koreader-plugins/`.
- **Need photos processed for e-ink / a hosted image URL** → run `raspi/`, then point the
  app's or plugin's download URL at `http://<server>:8765/image/current`.
- **Stock Kindle (no jailbreak)** → use `raspi/`'s **cover EPUB** with the Kindle Display
  Cover feature (see `raspi/README.md`).

## Credits and license

Based on [kuslota/kindle-photo-frame](https://github.com/kuslota/kindle-photo-frame)
(KOReader plugins, preprocessing tools, Photo Prep, 3D frames); this fork adds the raspi
photo server, the KOReader image-downloader plugin and the standalone Kindle Photo Frame
app.

The project code is available under the [MIT License](LICENSE). Documentation photographs
are not covered by this code license.
