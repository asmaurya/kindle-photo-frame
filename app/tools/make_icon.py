#!/usr/bin/env python3
"""Draw the Kindle Photo Frame library cover icon.

Writes docs/icon.png (938x1432, the Kindle library cover size, 8-bit grayscale)
and rewrites the "# Icon:" header line in kpm/Kindle Photo Frame.sh with the
base64 PNG, so the scriptlet appears in the Kindle library with this cover.

Needs Pillow and a bold sans-serif font (DejaVu Sans Bold or similar).
Run from the app/ directory:  python3 tools/make_icon.py
"""
from __future__ import annotations

import base64
import io
import re
from pathlib import Path

from PIL import Image, ImageDraw, ImageFont

ROOT = Path(__file__).resolve().parents[1]
W, H = 938, 1432  # Kindle library cover size (same as KOReader's library icon)

BLACK = 0
WHITE = 255
SKY = 205
SKY_LOW = 165
SUN = 255
FAR_HILL = 115
NEAR_HILL = 62
FOREGROUND = 28
CARD = 255
SHADOW = 70

FONT_CANDIDATES = [
    "/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf",
    "/usr/share/fonts/truetype/liberation/LiberationSans-Bold.ttf",
    "/usr/share/fonts/truetype/noto/NotoSans-Bold.ttf",
    "/Library/Fonts/Arial Bold.ttf",
    "C:/Windows/Fonts/arialbd.ttf",
]


def font(size: int) -> ImageFont.FreeTypeFont:
    for path in FONT_CANDIDATES:
        if Path(path).exists():
            return ImageFont.truetype(path, size)
    raise SystemExit("no bold sans-serif font found; edit FONT_CANDIDATES")


def rounded(draw: ImageDraw.ImageDraw, box, radius, **kw):
    draw.rounded_rectangle(box, radius=radius, **kw)


def build_icon() -> Image.Image:
    img = Image.new("L", (W, H), BLACK)
    d = ImageDraw.Draw(img)

    # --- White photo card with a soft drop shadow -------------------------
    card = (96, 118, W - 96, 1034)
    rounded(d, (card[0] + 14, card[1] + 18, card[2] + 14, card[3] + 18), 34, fill=SHADOW)
    rounded(d, card, 34, fill=CARD)

    # --- The photo inside the card ----------------------------------------
    pad = 46
    px0, py0, px1, py1 = card[0] + pad, card[1] + pad, card[2] - pad, card[3] - pad - 92
    photo = Image.new("L", (px1 - px0, py1 - py0), SKY)
    pd = ImageDraw.Draw(photo)
    pw, ph = photo.size

    # Sky bands (flat layers look crisp on e-ink and at thumbnail size).
    pd.rectangle((0, int(ph * 0.52), pw, ph), fill=SKY_LOW)

    # Sun with a thin dark halo so it reads at small sizes.
    cx, cy, r = int(pw * 0.70), int(ph * 0.26), int(pw * 0.125)
    pd.ellipse((cx - r - 8, cy - r - 8, cx + r + 8, cy + r + 8), fill=FAR_HILL)
    pd.ellipse((cx - r, cy - r, cx + r, cy + r), fill=SUN)

    # Mountains: far, near, foreground.
    horizon = int(ph * 0.60)
    pd.polygon([(0, horizon), (int(pw * 0.24), int(ph * 0.30)), (int(pw * 0.50), horizon)], fill=FAR_HILL)
    pd.polygon([(int(pw * 0.30), horizon), (int(pw * 0.62), int(ph * 0.24)), (pw, horizon)], fill=FAR_HILL)
    pd.polygon([(0, ph), (0, int(ph * 0.72)), (int(pw * 0.30), int(ph * 0.56)),
                (int(pw * 0.68), int(ph * 0.78)), (pw, int(ph * 0.64)), (pw, ph)], fill=NEAR_HILL)
    pd.polygon([(0, ph), (0, int(ph * 0.86)), (int(pw * 0.42), int(ph * 0.74)),
                (pw, int(ph * 0.90)), (pw, ph)], fill=FOREGROUND)

    # Rounded photo corners by pasting a mask.
    mask = Image.new("L", photo.size, 0)
    ImageDraw.Draw(mask).rounded_rectangle((0, 0, pw - 1, ph - 1), radius=18, fill=255)
    img.paste(photo, (px0, py0), mask)

    # Polaroid-style caption strip: three small dots + a line.
    strip_y = py1 + 22
    dot_r = 12
    for i in range(3):
        x = px0 + 26 + i * (dot_r * 2 + 22)
        d.ellipse((x, strip_y, x + dot_r * 2, strip_y + dot_r * 2), fill=BLACK)
    d.rounded_rectangle((px0 + 150, strip_y + 4, px1 - 10, strip_y + 20), radius=8, fill=SKY_LOW)

    # --- Title under the card --------------------------------------------
    # Shrink each line if needed so it always fits inside the cover.
    def fit(text: str, start: int, max_width: int) -> ImageFont.FreeTypeFont:
        size = start
        while size > 24:
            f = font(size)
            if d.textlength(text, font=f) <= max_width:
                return f
            size -= 4
        return font(24)

    max_text_w = W - 120
    sub_font = fit("KINDLE", 64, max_text_w)
    title_font = fit("PHOTO FRAME", 104, max_text_w)
    for text, f, y in (("KINDLE", sub_font, 1092), ("PHOTO FRAME", title_font, 1178)):
        w = d.textlength(text, font=f)
        d.text(((W - w) / 2, y), text, fill=WHITE, font=f)

    # Thin white rule under the title.
    rule_y = 1332
    d.rounded_rectangle((250, rule_y, W - 250, rule_y + 6), radius=3, fill=WHITE)

    return img


def png_bytes(img: Image.Image) -> bytes:
    buf = io.BytesIO()
    img.save(buf, "PNG", optimize=True)
    return buf.getvalue()


def main() -> None:
    img = build_icon()
    data = png_bytes(img)
    (ROOT / "docs").mkdir(exist_ok=True)
    (ROOT / "docs" / "icon.png").write_bytes(data)

    scriptlet = ROOT / "kpm" / "Kindle Photo Frame.sh"
    text = scriptlet.read_text()
    b64 = base64.b64encode(data).decode()
    new_line = f"# Icon: data:image/png;base64,{b64}"
    if re.search(r"^# Icon:.*$", text, flags=re.M):
        text = re.sub(r"^# Icon:.*$", lambda _: new_line, text, count=1, flags=re.M)
    else:
        text = text.replace("# Author: Kindle Photo Frame", "# Author: Kindle Photo Frame\n" + new_line, 1)
    scriptlet.write_text(text)
    print(f"icon: {len(data)} bytes PNG ({img.size[0]}x{img.size[1]}), scriptlet: {len(text)} bytes")


if __name__ == "__main__":
    main()
