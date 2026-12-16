"""Generate simple WebDrop PNG icons using only the Python standard library."""
import math
import pathlib
import struct
import zlib


def distance(px, py, ax, ay, bx, by):
    dx, dy = bx - ax, by - ay
    t = max(0, min(1, ((px - ax) * dx + (py - ay) * dy) / (dx * dx + dy * dy)))
    return math.hypot(px - (ax + t * dx), py - (ay + t * dy))


def chunk(kind, data):
    return struct.pack('>I', len(data)) + kind + data + struct.pack('>I', zlib.crc32(kind + data))


def make(size):
    rows = []
    for y in range(size):
        row = bytearray([0])
        for x in range(size):
            px, py = (x + .5) / size * 512, (y + .5) / size * 512
            edge = max(abs(px - 256), abs(py - 256))
            corner_x = max(abs(px - 256) - 138, 0)
            corner_y = max(abs(py - 256) - 138, 0)
            inside = edge <= 138 or math.hypot(corner_x, corner_y) <= 118
            arrow = min(distance(px, py, 143, 338, 350, 131), distance(px, py, 225, 131, 350, 131), distance(px, py, 350, 131, 350, 256)) <= 22.5
            row.extend((255, 255, 255, 255) if arrow and inside else (37, 108, 81, 255) if inside else (0, 0, 0, 0))
        rows.append(row)
    header = struct.pack('>IIBBBBB', size, size, 8, 6, 0, 0, 0)
    png = b'\x89PNG\r\n\x1a\n' + chunk(b'IHDR', header) + chunk(b'IDAT', zlib.compress(b''.join(rows), 9)) + chunk(b'IEND', b'')
    pathlib.Path(__file__).resolve().parents[1].joinpath('public', 'icons', f'icon-{size}.png').write_bytes(png)


for icon_size in (192, 512):
    make(icon_size)
