# Changelog

## v1.0 — 2026-12-25

First release of the standalone **Kindle Photo Frame** app, plus the KOReader plugins and the
raspi photo-prep server in one repository.

### Added
- `app/`: standalone Kindle Photo Frame app (Go, no KOReader): on-device menu and browser settings
  page, image download, shuffled photo catalogue with RTC sleep/wake, 5–1440 minute durations with
  hour cues, optional start time, reshuffle (does not start the screensaver), front-light control,
  Wi-Fi recovery and indicator, firewall rule for the settings port, “Returning to Kindle UI” exit
  notice, KPM-style library entry and KUAL extension, build script and docs.
- Schedule summary in the Kindle menu and the web status, rebuilt from settings on every change.
- `release-notes/v1.0.md`; release workflow now also builds and attaches the app install zip and
  publishes the release with notes.

### Changed
- KOReader plugins moved to `koreader-plugins/` (`photo_frame.koplugin`, `image-downloader.koplugin`);
  packaging script, CI and docs updated.
- Repo README rewritten as a guide to the three projects (`app/`, `koreader-plugins/`, `raspi/`).
- Stepper limits grey out buttons at 5 min / 24 h / light 0 / light max; start-time minutes carry
  like a clock, so no contradictory hours/minutes combination can be selected.

### Fixed
- Front light on Paperwhite 2/3: brightness is set through the power daemon’s `flIntensity`
  property (sysfs only for true off), instead of writing the dim raw sysfs value.
- Time arithmetic across suspend uses wall-clock times, so alarm wakes are recognised correctly.
- Inbound connections to the settings page: the app inserts the needed `iptables` ACCEPT rule while
  running and removes it on exit.
- Wi-Fi re-enabled after Amazon’s UI is stopped (LIPC calls to `wifid`), with a connectivity probe.

## Before v1.0

- KOReader `photo_frame.koplugin` and `image-downloader.koplugin`; `raspi/` photo prep server;
  Photo Prep desktop app; 3D-printable frames (see the git history and README).
