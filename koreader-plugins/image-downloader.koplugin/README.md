# Image Downloader plugin for KOReader

Small user plugin that downloads an image from a configured URL into a chosen
folder on the Kindle, so it can be used by KOReader's sleep-screen wallpaper or
picked up by the Photo frame photo-rotation plugin.

## Install

Copy the whole `image-downloader.koplugin` folder into the KOReader plugins
folder on the Kindle:

```
/mnt/us/koreader/plugins/image-downloader.koplugin/
├── main.lua
└── _meta.lua
```

Then restart KOReader (fully close and reopen). No extra apps needed — the
plugin uses the `curl` binary already present on the Kindle firmware.

## Usage

In KOReader: **Tools → Image Downloader**

- **Download image now** — runs curl for the configured URL into the folder
- **Set image URL** — edit the URL (e.g. `http://192.168.1.20:8765/image/current`)
- **Choose save folder** — pick a folder via the folder chooser (default `/mnt/us/pics`)
- **Set filename** — optional fixed filename; blank uses the server's
  `Content-Disposition` filename (or the URL basename)

You can also bind the Dispatcher action "Image Downloader: download image" to a
gesture: **Taps and gestures → Gesture manager → General**. That makes
refreshing the image a single swipe/tap.

## Settings keys (G_reader_settings)

- `photoframe_url`
- `photoframe_folder` (default `/mnt/us/pics`)
- `photoframe_filename` (blank = auto)

(The `photoframe_*` key names are kept for compatibility with existing installs.)

## Point the sleep screen at the folder

**Top menu → gear → Screen → Sleep screen → Wallpaper → "Show random image
from folder on sleep screen" → Custom images → Choose random image folder**
and select the download folder.

## Photo frame plugin

To rotate images while the Kindle sleeps, install the separate
`photo_frame.koplugin` (Tools → Photo frame) and set its **Photo folder** to
the same folder (e.g. `/mnt/us/pics`).
