"""Hold a single latest processed image for LAN download."""

from __future__ import annotations

import json
import os
import threading
from datetime import UTC, datetime
from pathlib import Path

_lock = threading.Lock()
IMAGE_HOLD_FILE = Path(os.environ.get("KINDLE_PREP_IMAGE_FILE", "/tmp/kindle-prep-latest.jpg"))
IMAGE_META_FILE = IMAGE_HOLD_FILE.with_name(f"{IMAGE_HOLD_FILE.stem}.meta.json")


def stash_latest_image(
    data: bytes,
    *,
    filename: str,
    media_type: str,
    slug: str,
) -> None:
    IMAGE_HOLD_FILE.parent.mkdir(parents=True, exist_ok=True)
    meta = {
        "filename": filename,
        "media_type": media_type,
        "slug": slug,
        "updated_at": datetime.now(UTC).isoformat(),
    }
    with _lock:
        IMAGE_HOLD_FILE.write_bytes(data)
        IMAGE_META_FILE.write_text(json.dumps(meta), encoding="utf-8")


def latest_image_meta() -> dict | None:
    with _lock:
        if not IMAGE_HOLD_FILE.is_file():
            return None
        if IMAGE_META_FILE.is_file():
            try:
                return json.loads(IMAGE_META_FILE.read_text(encoding="utf-8"))
            except (json.JSONDecodeError, OSError):
                pass
        return {
            "filename": "kindle.jpg",
            "media_type": "image/jpeg",
            "updated_at": None,
        }


def read_latest_image() -> tuple[bytes, dict] | None:
    with _lock:
        if not IMAGE_HOLD_FILE.is_file():
            return None
        data = IMAGE_HOLD_FILE.read_bytes()
    meta = latest_image_meta() or {"filename": "kindle.jpg", "media_type": "image/jpeg"}
    return data, meta