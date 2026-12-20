# Raspberry Pi web prep (stateless)

LAN web app: upload a photo from your computer, run the same preprocessing as `tools/preprocess_images.py`, download a Kindle-sized **JPEG** or **cover EPUB** (stock Kindle Display Cover workflow). Nothing is stored on the Pi after the request.

Fork of [kuslota/kindle-photo-frame](https://github.com/kuslota/kindle-photo-frame); processing uses the repo’s `tools/preprocess_images.py` at Docker build time.

## Docker on the Pi

From this directory (`raspi/`):

```bash
# Home LAN (no token field in the UI): leave unset or KINDLE_PREP_TOKEN=
docker compose up -d --build

# Shared / untrusted network: set a secret (UI will ask for it on Preview/Download only)
# export KINDLE_PREP_TOKEN='choose-a-long-random-secret'
```

Open `http://<pi-host>:8765/` on your LAN.

**Generate JPEG** / **Generate cover EPUB** host one file each at **`/image/current`** and **`/epub/current`** (aliases **`/cover.jpg`**, **`/cover.epub`**). On the Kindle browser use the **same hostname** as on your PC (e.g. `http://kindle-photo.home/cover.epub`), or `http://<pi>:8765/cover.epub` — not the bare Pi IP on port 80 (nginx may show another app and `{"detail":"Not Found"}`). Check the prep app with `http://<pi>:8765/api/health`.

## Local dev (no Docker)

```bash
cd raspi
pip install -r requirements.txt
PYTHONPATH=../tools:.. uvicorn app:app --host 0.0.0.0 --port 8765
```

Copy or symlink `tools/preprocess_images.py` into `raspi/` if you prefer `PYTHONPATH=.` only.

## SSH deploy

```bash
export RASPI_HOST=raspberrypi.local
export RASPI_USER=pi
export KINDLE_PREP_TOKEN='your-secret'
chmod +x raspi/scripts/deploy-raspi.sh
./raspi/scripts/deploy-raspi.sh
```

## Stock Kindle lock screen

Use **Download cover EPUB**, send to the Kindle, enable Display Cover (ad-free device), open the document, then sleep. See upstream [README](../README.md) for plugin-based rotation (jailbreak + KOReader).