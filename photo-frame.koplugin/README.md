# Photo Frame plugin for KOReader

Small user plugin that downloads an image from a configured URL into a chosen
folder on the Kindle, so it can be used by KOReader's sleep-screen wallpaper.

## Install

Copy the whole `photo-frame.koplugin` folder into the KOReader plugins folder
on the Kindle:

```
/mnt/us/koreader/plugins/photo-frame.koplugin/
├── main.lua
└── _meta.lua
```

Then restart KOReader (fully close and reopen). No extra apps needed — the
plugin uses the `curl` binary already present on the Kindle firmware.

## Usage

In KOReader: **Tools → More tools → Photo Frame**

- **Download image now** — runs curl for the configured URL into the folder
- **Set image URL** — edit the URL (e.g. `http://192.168.1.20:8765/image/current`)
- **Choose save folder** — pick a folder via the folder chooser (default `/mnt/us/pics`)
- **Set filename** — optional fixed filename; blank uses the server's
  `Content-Disposition` filename (or the URL basename)

You can also bind the Dispatcher action "Photo Frame: download image" to a
gesture: **Taps and gestures → Gesture manager → General**. That makes
refreshing the image a single swipe/tap.

## Settings keys (G_reader_settings)

- `photoframe_url`
- `photoframe_folder` (default `/mnt/us/pics`)
- `photoframe_filename` (blank = auto)

## Point the sleep screen at the folder

**Top menu → gear → Screen → Sleep screen → Wallpaper → "Show random image
from folder on sleep screen" → Custom images → Choose random image folder**
and select the download folder.
