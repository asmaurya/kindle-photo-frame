"""Stateless Kindle photo prep over HTTP (processing from kuslota/kindle-photo-frame)."""

from __future__ import annotations

import base64
import io
import json
import os
import tempfile
from pathlib import Path
from typing import Annotated

from fastapi import Depends, FastAPI, File, Form, Header, HTTPException, Request, UploadFile
from fastapi.responses import HTMLResponse, JSONResponse, Response
from fastapi.staticfiles import StaticFiles
from PIL import Image, ImageOps, ImageStat

import preprocess_images
from epub_cover import build_cover_epub
from epub_hold import latest_epub_meta, read_latest_epub, stash_latest_epub
from image_hold import latest_image_meta, read_latest_image, stash_latest_image
from options import options_from_payload, prepare_kwargs
from title_slug import title_to_slug

APP_DIR = Path(__file__).resolve().parent
STATIC_DIR = APP_DIR / "static"
AUTH_TOKEN = os.environ.get("KINDLE_PREP_TOKEN", "").strip()
MAX_UPLOAD_BYTES = int(os.environ.get("KINDLE_PREP_MAX_UPLOAD_MB", "32")) * 1024 * 1024

app = FastAPI(title="Kindle Photo Prep (Pi)", version="1.1.0")

KINDLE_HELP_HTML = """<!doctype html>
<html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Kindle downloads</title></head>
<body style="font-family:system-ui,sans-serif;max-width:36em;margin:1.5em;line-height:1.45">
<h1>Kindle Photo Prep</h1>
<p>Latest files from your Pi (generate on the main page first):</p>
<ul>
<li>Use the links shown on the prep page after Generate (from your EPUB title).</li>
<li>Legacy: <a href="/cover.epub">cover.epub</a>, <a href="/cover.jpg">cover.jpg</a></li>
</ul>
<p><a href="/">Open photo prep</a></p>
</body></html>"""


def require_auth(
    authorization: Annotated[str | None, Header()] = None,
    x_auth_token: Annotated[str | None, Header(alias="X-Auth-Token")] = None,
) -> None:
    if not AUTH_TOKEN:
        return
    header = (x_auth_token or authorization or "").removeprefix("Bearer ").strip()
    if header != AUTH_TOKEN:
        raise HTTPException(status_code=401, detail="unauthorized")


AuthDep = Annotated[None, Depends(require_auth)]

RESERVED_SLUGS = frozenset({"api", "static", "epub", "image", "kindle", "health", "cover", "current"})


def slot_slug(title: str, stem: str) -> str:
    slug = title_to_slug(title, fallback=stem or "kindle-cover")
    if slug in RESERVED_SLUGS:
        slug = f"{slug}-cover"
    return slug


def meta_slug(meta: dict) -> str:
    slug = meta.get("slug")
    if slug:
        return slug
    return slot_slug(str(meta.get("title", "")), "kindle-cover")


def public_path(meta: dict, *, kind: str) -> str:
    ext = "epub" if kind == "epub" else "jpg"
    return f"/{meta_slug(meta)}.{ext}"


def parse_crop(payload: dict, image_size: tuple[int, int]) -> tuple[int, int, int, int] | None:
    if not payload.get("crop_enabled"):
        return None
    crop = payload.get("crop")
    if not isinstance(crop, dict):
        raise HTTPException(status_code=400, detail="crop must be an object when crop is enabled")
    try:
        x = int(crop["x"])
        y = int(crop["y"])
        w = int(crop["w"])
        h = int(crop["h"])
    except (KeyError, TypeError, ValueError) as exc:
        raise HTTPException(status_code=400, detail="crop requires integer x, y, w, h") from exc
    img_w, img_h = image_size
    if w < 8 or h < 8:
        raise HTTPException(status_code=400, detail="crop area is too small")
    if x < 0 or y < 0 or x + w > img_w or y + h > img_h:
        raise HTTPException(status_code=400, detail="crop extends outside the image")
    return x, y, w, h


def parse_settings(settings_json: str) -> dict:
    try:
        payload = json.loads(settings_json or "{}")
    except json.JSONDecodeError as exc:
        raise HTTPException(status_code=400, detail="invalid settings JSON") from exc
    if not isinstance(payload, dict):
        raise HTTPException(status_code=400, detail="settings must be a JSON object")
    try:
        return options_from_payload(payload)
    except ValueError as exc:
        raise HTTPException(status_code=400, detail=str(exc)) from exc


def parse_request_settings(settings_json: str, image_size: tuple[int, int]) -> tuple[dict, tuple[int, int, int, int] | None]:
    try:
        payload = json.loads(settings_json or "{}")
    except json.JSONDecodeError as exc:
        raise HTTPException(status_code=400, detail="invalid settings JSON") from exc
    if not isinstance(payload, dict):
        raise HTTPException(status_code=400, detail="settings must be a JSON object")
    try:
        options = options_from_payload(payload)
    except ValueError as exc:
        raise HTTPException(status_code=400, detail=str(exc)) from exc
    crop_box = parse_crop(payload, image_size)
    if crop_box is not None:
        options = {**options, "fit": "stretch"}
    if crop_box is not None and payload.get("crop_landscape"):
        out_w, out_h = options["size"]
        options = {**options, "size": (out_h, out_w)}
    return options, crop_box


async def read_upload(upload: UploadFile) -> bytes:
    data = await upload.read()
    if len(data) > MAX_UPLOAD_BYTES:
        raise HTTPException(status_code=413, detail="file too large")
    if not data:
        raise HTTPException(status_code=400, detail="empty file")
    return data


def load_source_rgb(data: bytes) -> Image.Image:
    with Image.open(io.BytesIO(data)) as opened:
        opened.seek(0)
        original = ImageOps.exif_transpose(opened)
        if original.mode in {"RGBA", "LA"} or "transparency" in original.info:
            rgba = original.convert("RGBA")
            matte = Image.new("RGBA", rgba.size, "white")
            original = Image.alpha_composite(matte, rgba)
        return original.convert("RGB")


def prepare_from_rgb(
    image: Image.Image,
    options: dict,
    crop_box: tuple[int, int, int, int] | None = None,
) -> Image.Image:
    if crop_box is not None:
        x, y, w, h = crop_box
        image = image.crop((x, y, x + w, y + h))
    with tempfile.NamedTemporaryFile(suffix=".jpg", delete=True) as tmp:
        image.convert("RGB").save(tmp.name, format="JPEG", quality=95)
        return preprocess_images.prepare_image(
            Path(tmp.name),
            **prepare_kwargs(options),
        )


def prepare_from_bytes(
    data: bytes,
    options: dict,
    crop_box: tuple[int, int, int, int] | None = None,
) -> Image.Image:
    return prepare_from_rgb(load_source_rgb(data), options, crop_box)


def encode_preview(image: Image.Image) -> str:
    preview = image.copy()
    preview.thumbnail((536, 724), Image.Resampling.LANCZOS)
    buffer = io.BytesIO()
    preview.save(buffer, format="JPEG", quality=90)
    encoded = base64.b64encode(buffer.getvalue()).decode("ascii")
    return f"data:image/jpeg;base64,{encoded}"


def image_to_bytes(image: Image.Image, options: dict) -> tuple[bytes, str, str]:
    buffer = io.BytesIO()
    if options["output_format"] == "jpeg":
        image.save(
            buffer,
            format="JPEG",
            quality=options["jpeg_quality"],
            optimize=True,
            progressive=False,
        )
        return buffer.getvalue(), "image/jpeg", ".jpg"
    image.save(buffer, format="PNG", optimize=True, compress_level=9)
    return buffer.getvalue(), "image/png", ".png"


@app.get("/api/defaults")
def api_defaults() -> JSONResponse:
    """Public metadata (device list); uploads still require token when configured."""
    return JSONResponse(
        {
            "presets": preprocess_images.TONE_PRESETS,
            "device_profiles": {
                device: {"label": profile["label"], "size": list(profile["size"])}
                for device, profile in preprocess_images.DEVICE_PROFILES.items()
            },
            "auth_required": bool(AUTH_TOKEN),
        }
    )


def preview_payload(original: Image.Image, processed: Image.Image) -> dict:
    stats = ImageStat.Stat(processed)
    histogram = processed.histogram()
    pixel_count = processed.width * processed.height
    clipped_black = sum(histogram[:4]) * 100.0 / pixel_count
    clipped_white = sum(histogram[252:]) * 100.0 / pixel_count
    return {
        "source_image": encode_preview(original),
        "image": encode_preview(processed),
        "mean": round(stats.mean[0], 1),
        "standard_deviation": round(stats.stddev[0], 1),
        "black_clip": round(clipped_black, 2),
        "white_clip": round(clipped_white, 2),
        "width": processed.width,
        "height": processed.height,
    }


@app.post("/api/preview")
async def api_preview(
    _: AuthDep,
    file: UploadFile = File(...),
    settings: str = Form("{}"),
) -> JSONResponse:
    data = await read_upload(file)
    original = load_source_rgb(data)
    options, crop_box = parse_request_settings(settings, original.size)
    processed = prepare_from_rgb(original, options, crop_box)
    return JSONResponse(preview_payload(original, processed))


@app.post("/api/generate/jpeg")
async def api_generate_jpeg(
    _: AuthDep,
    file: UploadFile = File(...),
    settings: str = Form("{}"),
    title: str = Form("Kindle Cover"),
) -> JSONResponse:
    data = await read_upload(file)
    original = load_source_rgb(data)
    options, crop_box = parse_request_settings(settings, original.size)
    processed = prepare_from_rgb(original, options, crop_box)
    body, media_type, suffix = image_to_bytes(processed, options)
    stem = Path(file.filename or "photo").stem
    display_title = title or stem or "Kindle Cover"
    slug = slot_slug(display_title, stem)
    filename = f"{slug}.jpg"
    stash_latest_image(body, filename=filename, media_type=media_type, slug=slug)
    payload = preview_payload(original, processed)
    payload["hosted"] = {
        "path": f"/{slug}.jpg",
        "slug": slug,
        "filename": filename,
        "media_type": media_type,
    }
    return JSONResponse(payload)


@app.post("/api/generate/epub")
async def api_generate_epub(
    _: AuthDep,
    file: UploadFile = File(...),
    settings: str = Form("{}"),
    title: str = Form("Kindle Cover"),
) -> JSONResponse:
    data = await read_upload(file)
    original = load_source_rgb(data)
    options, crop_box = parse_request_settings(settings, original.size)
    processed = prepare_from_rgb(original, options, crop_box)
    stem = Path(file.filename or "photo").stem
    epub_title = title or stem
    epub_bytes = build_cover_epub(
        processed,
        title=epub_title,
        output_format=options["output_format"],
        jpeg_quality=options["jpeg_quality"],
    )
    slug = slot_slug(epub_title, stem)
    epub_filename = f"{slug}.epub"
    stash_latest_epub(
        epub_bytes, filename=epub_filename, title=epub_title, slug=slug
    )
    body, media_type, suffix = image_to_bytes(processed, options)
    image_filename = f"{slug}.jpg"
    stash_latest_image(body, filename=image_filename, media_type=media_type, slug=slug)
    payload = preview_payload(original, processed)
    payload["ok"] = True
    payload["hosted"] = {
        "path": f"/{slug}.epub",
        "slug": slug,
        "filename": epub_filename,
        "title": epub_title,
    }
    payload["hosted_image"] = {
        "path": f"/{slug}.jpg",
        "slug": slug,
        "filename": image_filename,
        "media_type": media_type,
    }
    return JSONResponse(payload)


@app.post("/api/process")
async def api_process(
    _: AuthDep,
    file: UploadFile = File(...),
    settings: str = Form("{}"),
) -> Response:
    data = await read_upload(file)
    original = load_source_rgb(data)
    options, crop_box = parse_request_settings(settings, original.size)
    processed = prepare_from_rgb(original, options, crop_box)
    body, media_type, suffix = image_to_bytes(processed, options)
    stem = Path(file.filename or "photo").stem
    return Response(
        content=body,
        media_type=media_type,
        headers={"Content-Disposition": f'attachment; filename="{stem}-kindle{suffix}"'},
    )


@app.post("/api/process/epub")
async def api_process_epub(
    _: AuthDep,
    file: UploadFile = File(...),
    settings: str = Form("{}"),
    title: str = Form("Kindle Cover"),
) -> Response:
    data = await read_upload(file)
    original = load_source_rgb(data)
    options, crop_box = parse_request_settings(settings, original.size)
    processed = prepare_from_rgb(original, options, crop_box)
    stem = Path(file.filename or "photo").stem
    epub_title = title or stem
    epub_bytes = build_cover_epub(
        processed,
        title=epub_title,
        output_format=options["output_format"],
        jpeg_quality=options["jpeg_quality"],
    )
    slug = slot_slug(epub_title, stem)
    epub_filename = f"{slug}.epub"
    stash_latest_epub(
        epub_bytes, filename=epub_filename, title=epub_title, slug=slug
    )
    return Response(
        content=epub_bytes,
        media_type="application/epub+zip",
        headers={"Content-Disposition": f'attachment; filename="{epub_filename}"'},
    )


def hosted_file_json(
    meta: dict | None,
    *,
    kind: str,
    default_filename: str,
) -> dict:
    if meta is None:
        return {"available": False}
    slug = meta_slug(meta)
    path = public_path(meta, kind=kind)
    out = {
        "available": True,
        "path": path,
        "slug": slug,
        "filename": meta.get("filename", default_filename),
        "updated_at": meta.get("updated_at"),
    }
    if meta.get("media_type"):
        out["media_type"] = meta["media_type"]
    if meta.get("title"):
        out["title"] = meta["title"]
    return out


@app.get("/api/outputs/current")
def api_outputs_current() -> JSONResponse:
    """Latest hosted JPEG and EPUB for LAN download links (no auth)."""
    return JSONResponse(
        {
            "jpeg": hosted_file_json(
                latest_image_meta(),
                kind="jpeg",
                default_filename="kindle.jpg",
            ),
            "epub": hosted_file_json(
                latest_epub_meta(),
                kind="epub",
                default_filename="kindle-cover.epub",
            ),
        }
    )


@app.get("/api/epub/current")
def api_epub_current() -> JSONResponse:
    """Legacy: EPUB slot info only."""
    return JSONResponse(
        hosted_file_json(
            latest_epub_meta(),
            kind="epub",
            default_filename="kindle-cover.epub",
        )
    )


def _missing_slot_response(request: Request, *, kind: str) -> None:
    message = (
        f"Kindle photo prep: no {kind} on the Pi yet. "
        "On your computer open the prep page, click Generate, then try this link again."
    )
    if "text/html" in (request.headers.get("accept") or "").lower():
        raise HTTPException(
            status_code=404,
            detail=message,
        )
    raise HTTPException(status_code=404, detail=message)


def build_image_download_response(packed: tuple[bytes, dict]) -> Response:
    body, meta = packed
    filename = meta.get("filename", "kindle.jpg")
    media_type = meta.get("media_type", "image/jpeg")
    return Response(
        content=body,
        media_type=media_type,
        headers={
            "Content-Disposition": f'attachment; filename="{filename}"',
            "Cache-Control": "no-store",
        },
    )


def build_epub_download_response(packed: tuple[bytes, dict]) -> Response:
    epub_bytes, meta = packed
    filename = meta.get("filename", "kindle-cover.epub")
    return Response(
        content=epub_bytes,
        media_type="application/epub+zip",
        headers={
            "Content-Disposition": f'attachment; filename="{filename}"',
            "Cache-Control": "no-store",
        },
    )


@app.get("/api/health")
def api_health() -> JSONResponse:
    return JSONResponse(
        {
            "ok": True,
            "service": "kindle-photo-prep",
            "epub_paths": "Use /{title-slug}.epub from /api/outputs/current",
            "image_paths": "Use /{title-slug}.jpg from /api/outputs/current",
        }
    )


def _slug_serves_legacy(slug: str) -> bool:
    return slug in {"cover", "current"}


@app.get("/image/current")
@app.get("/cover.jpg")
def download_current_image_legacy(request: Request) -> Response:
    packed = read_latest_image()
    if packed is None:
        _missing_slot_response(request, kind="JPEG")
    return build_image_download_response(packed)


@app.get("/epub/current")
@app.get("/cover.epub")
def download_current_epub_legacy(request: Request) -> Response:
    packed = read_latest_epub()
    if packed is None:
        _missing_slot_response(request, kind="EPUB")
    return build_epub_download_response(packed)


@app.get("/{slug}.jpg")
def download_image_by_slug(slug: str, request: Request) -> Response:
    packed = read_latest_image()
    if packed is None:
        _missing_slot_response(request, kind="JPEG")
    _, meta = packed
    if not _slug_serves_legacy(slug) and meta_slug(meta) != slug:
        current = meta_slug(meta)
        raise HTTPException(
            status_code=404,
            detail=f"no JPEG at /{slug}.jpg; latest is /{current}.jpg (regenerate if needed)",
        )
    return build_image_download_response(packed)


@app.get("/{slug}.epub")
def download_epub_by_slug(slug: str, request: Request) -> Response:
    packed = read_latest_epub()
    if packed is None:
        _missing_slot_response(request, kind="EPUB")
    _, meta = packed
    if not _slug_serves_legacy(slug) and meta_slug(meta) != slug:
        current = meta_slug(meta)
        raise HTTPException(
            status_code=404,
            detail=f"no EPUB at /{slug}.epub; latest is /{current}.epub (regenerate if needed)",
        )
    return build_epub_download_response(packed)


@app.get("/kindle")
def kindle_download_page() -> HTMLResponse:
    return HTMLResponse(KINDLE_HELP_HTML)


@app.get("/")
def index() -> HTMLResponse:
    index_path = STATIC_DIR / "index.html"
    return HTMLResponse(index_path.read_text(encoding="utf-8"))


app.mount("/static", StaticFiles(directory=STATIC_DIR), name="static")