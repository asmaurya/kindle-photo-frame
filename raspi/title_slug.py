"""Turn EPUB title into a safe URL filename stem (Kindle-friendly)."""

from __future__ import annotations

import re
import unicodedata


def title_to_slug(title: str, *, fallback: str = "kindle-cover") -> str:
    text = (title or "").strip()
    if not text:
        return fallback
    text = unicodedata.normalize("NFKD", text)
    text = text.encode("ascii", "ignore").decode("ascii")
    text = text.lower()
    text = re.sub(r"[^a-z0-9]+", "-", text)
    text = text.strip("-")
    if not text:
        return fallback
    return text[:64]