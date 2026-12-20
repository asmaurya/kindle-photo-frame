"""Hold a single latest cover EPUB for LAN download (e.g. Kindle browser)."""

from __future__ import annotations

import json
import os
import threading
from datetime import UTC, datetime
from pathlib import Path

_lock = threading.Lock()
EPUB_HOLD_FILE = Path(os.environ.get("KINDLE_PREP_EPUB_FILE", "/tmp/kindle-prep-latest.epub"))
EPUB_META_FILE = EPUB_HOLD_FILE.with_name(f"{EPUB_HOLD_FILE.stem}.meta.json")


def stash_latest_epub(data: bytes, *, filename: str, title: str, slug: str) -> None:
    EPUB_HOLD_FILE.parent.mkdir(parents=True, exist_ok=True)
    meta = {
        "filename": filename,
        "title": title,
        "slug": slug,
        "updated_at": datetime.now(UTC).isoformat(),
    }
    with _lock:
        EPUB_HOLD_FILE.write_bytes(data)
        EPUB_META_FILE.write_text(json.dumps(meta), encoding="utf-8")


def latest_epub_meta() -> dict | None:
    with _lock:
        if not EPUB_HOLD_FILE.is_file():
            return None
        if EPUB_META_FILE.is_file():
            try:
                return json.loads(EPUB_META_FILE.read_text(encoding="utf-8"))
            except (json.JSONDecodeError, OSError):
                pass
        return {
            "filename": "kindle-cover.epub",
            "title": "Kindle Cover",
            "updated_at": None,
        }


def read_latest_epub() -> tuple[bytes, dict] | None:
    with _lock:
        if not EPUB_HOLD_FILE.is_file():
            return None
        data = EPUB_HOLD_FILE.read_bytes()
    meta = latest_epub_meta() or {"filename": "kindle-cover.epub", "title": "Kindle Cover"}
    return data, meta