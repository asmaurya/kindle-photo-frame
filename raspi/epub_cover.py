"""Minimal EPUB with embedded cover for stock Kindle Display Cover workflow."""

from __future__ import annotations

import uuid
from io import BytesIO

from ebooklib import epub
from PIL import Image


def build_cover_epub(
    image: Image.Image,
    *,
    title: str = "Kindle Cover",
    author: str = "Kindle Photo Prep",
    output_format: str = "jpeg",
    jpeg_quality: int = 88,
) -> bytes:
    if image.mode != "L":
        image = image.convert("L")

    buffer = BytesIO()
    cover_name = "cover.jpg" if output_format == "jpeg" else "cover.png"
    if output_format == "jpeg":
        image.save(buffer, format="JPEG", quality=jpeg_quality, optimize=True)
        media_type = "image/jpeg"
    else:
        image.save(buffer, format="PNG", optimize=True)
        media_type = "image/png"
    cover_bytes = buffer.getvalue()

    book = epub.EpubBook()
    book.set_identifier(f"urn:uuid:{uuid.uuid4()}")
    book.set_title(title)
    book.add_author(author)
    book.set_language("en")
    book.set_cover(cover_name, cover_bytes)

    chapter = epub.EpubHtml(title="Cover", file_name="cover.xhtml", lang="en")
    chapter.content = (
        "<html xmlns=\"http://www.w3.org/1999/xhtml\"><body>"
        "<p>Open this document on your Kindle, enable Display Cover, then sleep the device.</p>"
        "</body></html>"
    )
    book.add_item(chapter)
    book.toc = (epub.Link("cover.xhtml", "Cover", "cover"),)
    book.add_item(epub.EpubNcx())
    book.add_item(epub.EpubNav())
    book.spine = ["nav", chapter]

    out = BytesIO()
    epub.write_epub(out, book, {})
    return out.getvalue()