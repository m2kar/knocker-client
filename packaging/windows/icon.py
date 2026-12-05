"""Render supported Windows icon sizes and assemble one PNG-backed ICO."""
import struct
import subprocess
import sys
from pathlib import Path

output = Path(sys.argv[1])
sizes = (16, 24, 32, 48, 64, 128, 256)
header = struct.pack("<HHH", 0, 1, len(sizes))
entries = []
images = []
offset = len(header) + len(sizes) * 16

for size in sizes:
    png = output.with_name(f"icon-{size}.png")
    subprocess.run(["resvg", "--width", str(size), "--height", str(size), "pwa/icon.svg", str(png)], check=True)
    data = png.read_bytes()
    entries.append(struct.pack("<BBBBHHII", size % 256, size % 256, 0, 0, 1, 32, len(data), offset))
    images.append(data)
    offset += len(data)

output.write_bytes(header + b"".join(entries) + b"".join(images))
