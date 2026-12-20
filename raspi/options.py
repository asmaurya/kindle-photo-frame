"""Map API JSON to preprocess_images kwargs (adapted from kindle-photo-frame preprocess_gui)."""

from __future__ import annotations

from typing import Any

import preprocess_images


def number(payload: dict[str, Any], key: str, default: float) -> float:
    value = payload.get(key, default)
    try:
        return float(value)
    except (TypeError, ValueError) as exc:
        raise ValueError(f"{key} must be a number") from exc


def integer(payload: dict[str, Any], key: str, default: int) -> int:
    value = payload.get(key, default)
    try:
        return int(value)
    except (TypeError, ValueError) as exc:
        raise ValueError(f"{key} must be an integer") from exc


def custom_dimension(payload: dict[str, Any], key: str) -> int:
    value = integer(payload, key, 1072)
    if not 1 <= value <= 10000:
        raise ValueError(f"{key} must be from 1 through 10000 pixels")
    return value


def options_from_payload(payload: dict[str, Any]) -> dict[str, Any]:
    device = str(payload.get("device", "pw3"))
    preset = str(payload.get("preset", "medium"))
    if preset not in preprocess_images.TONE_PRESETS:
        raise ValueError("unknown contrast preset")
    payload = {**preprocess_images.TONE_PRESETS[preset], **payload}
    fit = str(payload.get("fit", "cover"))
    output_format = str(payload.get("output_format", "jpeg"))
    dither = str(payload.get("dither", "none"))
    if device not in preprocess_images.DEVICE_PROFILES and device != "custom":
        raise ValueError("unknown Kindle device profile")
    if fit not in {"cover", "contain", "stretch"}:
        raise ValueError("unknown fit mode")
    if output_format not in {"jpeg", "png"}:
        raise ValueError("unknown output format")
    if dither not in {"none", "floyd-steinberg"}:
        raise ValueError("unknown dither mode")

    custom_width = custom_dimension(payload, "custom_width")
    custom_height = custom_dimension(payload, "custom_height")
    options = {
        "device": device,
        "size": (
            (custom_width, custom_height)
            if device == "custom"
            else preprocess_images.DEVICE_PROFILES[device]["size"]
        ),
        "fit": fit,
        "background": integer(payload, "background", 255),
        "preset": preset,
        "autocontrast_cutoff": number(payload, "autocontrast_cutoff", 1.5),
        "sigmoid": number(payload, "sigmoid", 3.0),
        "sigmoid_midpoint": number(payload, "sigmoid_midpoint", 0.5),
        "gamma": number(payload, "gamma", 1.0),
        "brightness": number(payload, "brightness", 1.0),
        "contrast": number(payload, "contrast", 1.0),
        "sharpness": number(payload, "sharpness", 1.0),
        "dither": dither,
        "levels": integer(payload, "levels", 16),
        "output_format": output_format,
        "jpeg_quality": integer(payload, "jpeg_quality", 88),
    }
    if not 0 <= options["background"] <= 255:
        raise ValueError("background must be from 0 through 255")
    if not 2 <= options["levels"] <= 256:
        raise ValueError("levels must be from 2 through 256")
    if not 1 <= options["jpeg_quality"] <= 95:
        raise ValueError("JPEG quality must be from 1 through 95")
    if output_format == "jpeg" and dither != "none":
        raise ValueError("dithered output must use PNG")
    return options


def prepare_kwargs(options: dict[str, Any]) -> dict[str, Any]:
    return {
        key: options[key]
        for key in (
            "size",
            "fit",
            "background",
            "preset",
            "autocontrast_cutoff",
            "sigmoid",
            "sigmoid_midpoint",
            "gamma",
            "brightness",
            "contrast",
            "sharpness",
            "dither",
            "levels",
        )
    }