#!/usr/bin/env python3
"""Makes the home page's pictures (internal/cli/web/home/*.webp) from the
screenshots in docs/img/web, which tests/web-shots.js takes. Run it from the
repository root after retaking the screenshots."""
import sys
from PIL import Image

SHOTS = {
    "terminal": "01-start.png",
    "preview": "05-preview.png",
    "plan": "09-plan-up.png",
    "clan": "21-clan-in-browser.png",
    "phone": "11-phone-form.png",
}

for name, shot in SHOTS.items():
    im = Image.open("docs/img/web/" + shot).convert("RGB")
    w = 640 if im.height > im.width else 1440
    im = im.resize((w, round(im.height * w / im.width)), Image.LANCZOS)
    out = "internal/cli/web/home/" + name + ".webp"
    im.save(out, "WEBP", quality=72, method=6)
    print(out, im.size, file=sys.stderr)
