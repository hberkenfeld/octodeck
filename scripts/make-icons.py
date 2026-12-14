#!/usr/bin/env python3
"""Makes the app icons from build/appicon.svg (octopus at eight monitors) and,
for the small Windows sizes (16-32 px) where that is too detailed,
build/appicon-small.svg (octopus alone). Needs rsvg-convert and Pillow:

  build/appicon.png             1024 px (Linux AppImage/.deb, README)
  build/windows/icon.ico        16-256 px, each size rendered from the SVG
  build/darwin/icons.icns       artwork 824/1024 px with Apple's margin
  build/darwin/dmg-file-icon.*  same icon for the .dmg
  frontend/public/logo.svg      header logo (small variant)
  frontend/public/appicon.svg   start screen / About (full logo)

Run from the repository root:  python3 scripts/make-icons.py
"""
import shutil
import subprocess
import tempfile
from pathlib import Path

from PIL import Image

SRC = Path("build/appicon.svg")
SMALL = Path("build/appicon-small.svg")


def render(size: int, tmp: Path, src: Path = SRC) -> Image.Image:
    out = tmp / f"r{size}-{src.stem}.png"
    subprocess.run(["rsvg-convert", "-w", str(size), "-h", str(size), str(src), "-o", str(out)], check=True)
    return Image.open(out).convert("RGBA")


def main() -> None:
    with tempfile.TemporaryDirectory() as d:
        tmp = Path(d)
        big = render(1024, tmp)
        big.save("build/appicon.png")
        sizes = [16, 24, 32, 48, 64, 128, 256]
        imgs = [render(s, tmp, SMALL if s <= 32 else SRC) for s in sizes]
        imgs[-1].save("build/windows/icon.ico", format="ICO", sizes=[(s, s) for s in sizes], append_images=imgs[:-1])
        mac = Image.new("RGBA", (1024, 1024), (0, 0, 0, 0))
        mac.paste(big.resize((824, 824), Image.LANCZOS), (100, 100))
        mac.save("build/darwin/icons.icns", format="ICNS")
        shutil.copy("build/darwin/icons.icns", "build/darwin/dmg-file-icon.icns")
        mac.save("build/darwin/dmg-file-icon.png")
        shutil.copy(SMALL, "frontend/public/logo.svg")
        shutil.copy(SRC, "frontend/public/appicon.svg")


if __name__ == "__main__":
    main()
