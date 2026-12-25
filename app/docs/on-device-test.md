# On-device test checklist (Paperwhite 6th generation / PW2, firmware 5.12.2.2)

Do these in order. The self-test is the "first contact" test: the rest builds on it.
Keep the Kindle on Wi-Fi for steps 3–4, and note the results.

Install first: copy `dist/kindle-photo-frame-install.zip` to the Kindle, extract it at
`/mnt/us/` (it creates `extensions/kindle-photo-frame/` and two library entries in
`documents/`), then unplug USB. On a KPM Kindle (no KUAL) the entries appear in the
library next to KOReader; with KUAL the same folder also appears under Kindle
Screensaver.

## 1. First contact: self-test

(The self-test library entry has been removed. To run it, call the launcher with
`--selftest`, e.g. `sh /mnt/us/extensions/kindle-photo-frame/bin/kindle-photo-frame.sh --selftest`,
or temporarily add `--selftest` to the library scriptlet.)

What you should see, in order:

1. A report screen with the facts the app found: time and time zone, Wi-Fi address,
   screen geometry (758×1024 on the PW2, 8 bits per pixel, line length 768),
   power-button and touch device names, alarm/suspend paths, front light level and max,
   settings.
   - **Pass:** every line is readable and plausible. Note any `FAIL` line.
2. A photo from your photo folder (or a generated test pattern) drawn full-screen with
   one clean flash.
   - **Pass:** the photo is upright, fills the height or the width, and the flash leaves
     no ghosting.
3. The front light goes off for a second and comes back.
   - **Pass:** the light visibly goes dark and returns to its old level.
4. "Tap the centre of the screen": tap the box in the middle.
   - **Pass:** a cross appears where you tapped, inside the box. If the cross is in the
     wrong place (mirrored or swapped axes), note the tap position and where the cross
     appeared — touch mapping needs fixing.
5. "Next: the Kindle sleeps for 90 seconds and must wake by itself. Do not touch the
   device."
   - **Pass:** it sleeps at the alarm and wakes by itself about 90 seconds later.
6. "Next: press the POWER BUTTON to wake it (within 3 minutes)."
   - **Pass:** pressing the power button wakes the screen and the self-test finishes
     with **SELF-TEST PASSED**.
7. After 15 seconds the Kindle returns to the home screen on its own.

If anything fails, the screen shows `FAIL …` lines and the log has the details:
`/mnt/us/kindle-photo-frame/kindle-photo-frame.log` (copy it off over USB).

Known fallbacks, only if step 6 fails (power button does not wake):
- every alarm is capped at 60 minutes so the device wakes briefly at least hourly;
- if the power daemon interferes with the alarm, stopping `powerd` while the app runs is
  the next experiment.

## 2. Launcher and menu

1. Tap **Kindle Photo Frame** in the Kindle library (or KUAL → Kindle Photo Frame →
   Open Kindle Photo Frame).
   - **Pass:** Amazon's UI is gone and the menu appears within a few seconds, with the
     settings page address (`http://<ip>:8080`), photo folder, photo count, front light
     `12 / 24`, duration `0 h` / `15 min` with the cue lines, Start time Off, and the four
     buttons: **Start screensaver and sleep**, **Reshuffle photos**, **Download now**,
     **Exit to Kindle**.
2. Tap the light `-` and `+`.
   - **Pass:** the light changes and the value updates. No ghosting builds up.
3. Tap the duration steppers (hours and minutes).
   - **Pass:** value changes in steps of 1 hour / 5 minutes and stops at 5 min and at 24 h (1440).
4. Tap **Start time** to toggle it On.
   - **Pass:** the On state shows hour and minute steppers; toggling Off hides them.
5. Tap **Photo folder**, choose a folder, **Use this folder**.
   - **Pass:** the folder screen lists subfolders, `Up one level` stops at `/mnt/us`,
     **Use this folder** returns to the menu with the new folder.
6. Tap **Exit to Kindle**.
   - **Pass:** after the framework restart (10–30 seconds) the Amazon home screen appears.

## 3. Settings page

1. Open the app again and type the address shown on the Kindle into a laptop browser.
   - **Pass:** the page loads and shows status (photo count, address, time zone,
     screensaver state, last photo, last download).
2. Change the URL, duration (e.g. 60), start time (On, 08:15), light (e.g. 10) and press
   **Save**.
   - **Pass:** the Kindle menu shows the same values, the light changes to 10, and the
     page says "Settings saved."
3. Change a value on the Kindle (e.g. minutes `+`), then reload the page.
   - **Pass:** the page shows the Kindle's value.
4. Try to save folder `/etc`.
   - **Pass:** an error message appears; the folder is unchanged.

## 4. Download

1. On the laptop, generate a photo in the existing photo web app (the `raspi/` app
   serving `/image/current`), and enter that URL on the settings page (e.g.
   `http://192.168.1.20:8765/image/current`). **Save**.
2. Press **Download now**.
   - **Pass:** "Downloaded: <name>.jpg" appears on the Kindle and on the page; the file
     is in the photo folder; the photo count goes up.
3. Generate a second, different photo on the laptop and **Download now** again.
   - **Pass:** a second file with a different name appears (the folder now has both).
4. Enter a wrong URL (e.g. `http://192.168.1.20:8765/nope.jpg`) and **Download now**.
   - **Pass:** an error is shown on the Kindle and the page; no file is added.

## 5. Screensaver and reshuffle

1. Set duration to 5 minutes, start time Off, then **Start screensaver and sleep**.
   - **Pass:** the first photo is shown, the light goes off, and the Kindle sleeps.
2. Wait ~15 minutes without touching it.
   - **Pass:** at least three photos have appeared, each changed about 5 minutes apart;
     each photo is upright and fills the width or height; each change is one clean flash.
3. Press the power button.
   - **Pass:** the menu appears and the light returns to its chosen level.
4. Press the power button again while in the menu.
   - **Pass:** nothing happens (the screensaver does not start from the power button).
5. Tap **Reshuffle photos**.
   - **Pass:** the menu stays; the status line shows "Photos reshuffled. Next: <name>".
6. Tap **Start screensaver and sleep**.
   - **Pass:** the next photo is a different one than was due before the reshuffle, and
     the round still shows every photo once.
7. Wake with the power button, add a photo to the folder (copy over USB or Download),
   and **Start screensaver and sleep**.
   - **Pass:** the new photo appears within one round; the catalogue was rebuilt.

## 6. Start time

1. Set duration 5 minutes, start time On, time = 6–10 minutes from now.
   **Start screensaver and sleep**.
2. Watch the clock:
   - **Pass:** the first change happens at the set time (not 5 minutes after Start), and
     the following change 5 minutes after that.

## 7. Recovery

1. Start the screensaver, then reboot the Kindle (hold power → Restart, or power off/on).
   - **Pass:** the Kindle starts normally to the Amazon home screen.
2. While the app is open in the menu, reboot: same pass condition.
3. Optional: unplug/replug USB in the menu — note whether USB storage works; if not,
   the app should tell you to exit first (record what happens).

## What to send back if something fails

- `/mnt/us/kindle-photo-frame/kindle-photo-frame.log`
- `/mnt/us/kindle-photo-frame/launcher.log`
- `/mnt/us/kindle-photo-frame/settings.json`
- Which step failed and what the screen showed.
