# Kindle Photo Frame

<img src="docs/icon.png" alt="Kindle Photo Frame library icon" width="170" align="right">

A small standalone photo-frame / screensaver app for a jailbroken **Kindle Paperwhite
(6th generation, PW2; 758×1024 screen) on firmware 5.12.2.2** — the device it was tested
on. Screen geometry is read from the driver at run time and the interface scales with
the screen width, so a Paperwhite 3 (1072×1448) lays out the same way. One static
program, started from the Kindle library (KPM-style scriptlet) or from KUAL, that needs
no KOReader. It does only this:

- download an image from a URL into a photo folder (same rules as the KOReader
  `image-downloader.koplugin` in this repository);
- build a shuffled catalogue of the JPEG/PNG photos in that folder and show them
  full-screen, putting the Kindle to sleep and waking it after a chosen duration;
- optional start time: photos change at that clock time and every duration after it;
- settings on the Kindle by tapping, and from a laptop browser at the address shown on
  the Kindle screen;
- exit returns to the normal Amazon home screen; a reboot always restores a normal
  Kindle.

Photo folder default: `/mnt/us/pics` (inside `/mnt/us`). Duration: 5–1440 minutes.
Front light: off during the screensaver, adjustable in the menu when awake.

## What you need

- Jailbroken Kindle Paperwhite 6th generation / PW2 (758×1024, firmware 5.12.2.2; tested
  on this). The same build supports the Paperwhite 3 (1072×1448).
- A way to start it: a KPM Kindle (the library scriptlets, as installed here) or KUAL.
  With neither, the app cannot be started from the Kindle.
- Wi-Fi connected when you want the settings page or Download; the screensaver itself
  works offline.
- The Kindle's clock set correctly (Amazon's UI sets it when Wi-Fi is on).

## Install

1. Copy `dist/kindle-photo-frame-install.zip` to the Kindle (USB drive).
2. Extract it at `/mnt/us/` (the zip contains `extensions/…` and `documents/…`), so that
   you have:
   ```
   /mnt/us/extensions/kindle-photo-frame/config.xml
   /mnt/us/extensions/kindle-photo-frame/menu.json
   /mnt/us/extensions/kindle-photo-frame/bin/kindle-photo-frame
   /mnt/us/extensions/kindle-photo-frame/bin/kindle-photo-frame.sh
   /mnt/us/documents/Kindle Photo Frame.sh             library entry: open the menu
   ```
   The `documents/Kindle Photo Frame.sh` file is a KPM-style library scriptlet: it
   appears in the Kindle library and starts the app when tapped. If you use KUAL
   instead, the same folder is also a normal KUAL extension.
3. Unplug the Kindle and tap **Kindle Photo Frame** in the library. (The self-test
   that checks the screen refresh, front light, touch, a 90-second alarm wake and the
   power button is still available by running the launcher with `--selftest`, but no
   longer has its own library entry.)

## Using it

Tap **Kindle Photo Frame** in the library (or KUAL → Kindle Photo Frame → Open Kindle
Photo Frame). Amazon's UI stops, Wi-Fi stays connected, and the menu appears on the
Kindle:

- **Settings page address** at the top — open `http://<kindle-ip>:8080` in a laptop
  browser on the same Wi-Fi. The page has every setting (URL, folder, duration, start
  time, front light, port) plus **Save**, **Download now**,
  **Start screensaver and sleep** and **Reshuffle photos**.
- **Photo folder** — tap to choose a folder inside `/mnt/us`; **Photos in folder** shows
  the count.
- **Front light** — `-` / `+` levels (0–24 on the Paperwhite 2/3). Applies while awake.
- **Change photo every** — hours and minutes steppers (5–1440 minutes), with the cue
  `1 h = 60 min · 3 h = 180 · 6 h = 360 · 12 h = 720 · 18 h = 1080 · 24 h = 1440`.
- **Start time** — tap to toggle. When On: `-`/`+` for hours and minutes. Changes are
  due at that time and every interval after it; if the time has already passed today,
  the next change is the next scheduled time from now. Times less than 2 minutes away
  wait for the following slot. When Off, the first change is one interval after Start.
- **Start screensaver and sleep** — the only control that starts the screensaver. It
  reads the folder, keeps the current catalogue when the folder is unchanged, and
  builds a new shuffled one when photos were added or removed. It shows the next photo
  in the round, turns the light off, and sleeps. Each wake at the due time draws the
  next photo and sleeps again.
- **Reshuffle photos** — gives the photos not yet shown in the round a new random order.
  It does **not** start the screensaver; the new order is used by the next
  **Start screensaver and sleep**.
- **Download now** — downloads the image at the configured URL into the photo folder.
  The name comes from the server, else the URL; only `.jpg`/`.jpeg`/`.png` names are
  used, otherwise `photo-<date-time>.jpg`. The bytes must be a JPEG or PNG.
- **Exit to Kindle** — restores the power-daemon setting, leaves the front light at the
  chosen level, restarts Amazon's UI and quits.

**During the screensaver:** the power button returns to the menu. Pressing it in the
menu does nothing — the screensaver starts only from its button (on the Kindle or on
the web page).

**Leaving at any time:** holding the power button restarts the Kindle, which always
boots normally — nothing is installed as a service and no system file is changed.

## Files on the Kindle

```
/mnt/us/extensions/kindle-photo-frame/   KUAL extension (config, menu, binary, launcher)
/mnt/us/kindle-photo-frame/settings.json settings shared by the menu and the web page
/mnt/us/kindle-photo-frame/kindle-photo-frame.log  app log (rotates at 256 KB)
/mnt/us/kindle-photo-frame/launcher.log  launcher log (UI stop/start events)
/mnt/us/pics/                            default photo folder
```

## How it works (short)

- **Screen:** opens `/dev/fb0`, reads geometry from the driver (758×1024 with line
  length 768 on the PW2; 1072×1448 with line length 1088 on the PW3; 8-bit grayscale),
  writes the canvas and sends the `MXCFB_SEND_UPDATE` ioctl (GC16 waveform; full update
  for photos, partial for menu taps), then waits with `MXCFB_WAIT_FOR_UPDATE_COMPLETE`
  — the same call KOReader makes.
- **Time across sleep:** Go's monotonic clock stops while the Kindle is suspended, so
  every time compared after a wake uses wall-clock time (`time.Now().Round(0)`); the
  alarm target is stored as unix seconds in the RTC as usual.
- **Sleep/wake:** writes the due time to `/sys/class/rtc/rtc0/wakealarm`, then `mem` to
  `/sys/power/state` (the write blocks until the alarm or the power button wakes the
  device). Between changes nothing runs; no polling.
- **Launcher:** copies the binary to `/var/tmp` (FAT has no execute bits), stops
  Amazon's UI (`/sbin/stop lab126_gui`, or `/etc/init.d/framework stop` on old
  firmware), runs the app, and always restarts the UI (`/sbin/start lab126_gui`) in its
  exit path.
- **Power daemon:** `lipc-set-prop com.lab126.powerd preventScreenSaver 1` while the app
  is open (restored on exit).
- **Wi-Fi:** stopping Amazon's UI takes the Wi-Fi association down (the daemon can keep
  reporting `CONNECTED` with the old IP while nothing gets through). While the menu is
  open, the app asks the Wi-Fi daemon to reconnect (`lipc-set-prop -i com.lab126.wifid
  enable 1`, `com.lab126.cmd wirelessEnable 1` — the same calls KOReader makes), probes
  the network (image URL host, else DNS server, else the default gateway) and, if the
  probe fails, cycles Wi-Fi off and on. The menu header shows a Wi-Fi indicator (icon +
  "Wi-Fi: connected / reconnecting… / off"); the settings page is reachable only while
  connected. During the screensaver the Kindle is asleep and offline by design.
- **Front light:** on the Paperwhite 2/3 the real control is the power daemon's
  `flIntensity` property (`lipc-set-prop -i com.lab126.powerd flIntensity N`, 0–24, the
  same call KOReader makes); lipc `0` leaves the light on at its lowest step, so really
  switching it off also writes `0` to `/sys/class/backlight/max77696-bl/brightness`
  (which is kept in sync for non-zero levels too).
- **Inbound connections:** with Amazon's UI stopped its iptables rules block new inbound
  connections (outbound from the Kindle still works). While the app runs it inserts
  `iptables -I INPUT -p tcp --dport 8080 -j ACCEPT` (logging `iptables -S INPUT` before
  and after) and removes it on exit; the launcher removes it too if the app dies.

## Build from source

Needs Go 1.26 or newer.

```sh
./tools/build.sh
```

This runs the host tests, builds the static 32-bit ARM binary
(`CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7`, about 8 MB) into
`kual/kindle-photo-frame/bin/kindle-photo-frame` and writes
`dist/kindle-photo-frame-install.zip` (extract at `/mnt/us/`). The library entry
(scriptlet) lives in `kpm/`.

The library cover icon (`docs/icon.png`, 938×1432 — the Kindle library cover size) is
drawn by `python3 tools/make_icon.py`, which also rewrites the `# Icon:` line in the
scriptlet so the Kindle library shows it as the document's cover.

```sh
go test ./...        # host tests: settings, catalogue, schedule, photo, download, web API, menu layout
go vet ./...
```

## Troubleshooting

- **KUAL shows no Kindle Photo Frame entry:** check the folder layout above (the
  extension folder must be `/mnt/us/extensions/kindle-photo-frame/` with `config.xml` at
  its top), then restart KUAL (or the Kindle).
- **Nothing happens / returns straight to the home screen:** read
  `/mnt/us/kindle-photo-frame/kindle-photo-frame.log` and `launcher.log` over USB.
- **Settings page not reachable:** during the screensaver the Kindle is asleep and the
  page is unreachable — wake with the power button first. In the menu, the app asks the
  Wi-Fi daemon to reconnect when Amazon's UI has been stopped; give it a few seconds and
  check the address shown on the Kindle (and the `wifi:` lines in
  `kindle-photo-frame.log`). The Kindle must be connected to a network before launching
  the app (joining a network still happens in Amazon's UI).
- **No photos:** put JPEG/PNG files in the folder (`/mnt/us/pics` by default) or use
  **Download now**.

## Design and plan

- Design: [docs/design.md](docs/design.md)
- Implementation plan: [docs/implementation-plan.md](docs/implementation-plan.md)
- On-device test checklist: [docs/on-device-test.md](docs/on-device-test.md)

The KOReader plugins in this repository (`koreader-plugins/photo_frame.koplugin`,
`koreader-plugins/image-downloader.koplugin`) are untouched and keep working.
