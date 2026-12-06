#!/usr/bin/env python3
"""Deterministic pixel-art UI asset generator for Knight-Client.

Generates 1upx = 2px nearest-neighbor nine-patch frames, 4-tier tactile buttons,
progress bar slices, and game semantic icons under:
  - Knight-Client/Textures/UI/Theme/
  - Knight-Client/Textures/UI/Icons/

Uses pure Python stdlib (zlib + struct) so no third-party packages are required.
"""

from __future__ import annotations

import hashlib
import os
import shutil
import struct
import subprocess
import tempfile
import zlib
from pathlib import Path

SCALE = 2  # 1 UI art pixel (upx) = 2x2 screen pixels
ROOT = Path(__file__).resolve().parent.parent
THEME_DIR = ROOT / "Knight-Client" / "Textures" / "UI" / "Theme"
ICON_DIR = ROOT / "Knight-Client" / "Textures" / "UI" / "Icons"
WEAPON_DIR = ROOT / "Knight-Client" / "Textures" / "UI" / "Weapons"
BATTLE_DIR = ROOT / "Knight-Client" / "Textures" / "UI" / "Battle"

RGBA = tuple[int, int, int, int]
TRANSPARENT: RGBA = (0, 0, 0, 0)


def hex_rgba(h: str) -> RGBA:
    s = h.lstrip("#")
    if len(s) == 6:
        return (int(s[0:2], 16), int(s[2:4], 16), int(s[4:6], 16), 255)
    if len(s) == 8:
        return (int(s[0:2], 16), int(s[2:4], 16), int(s[4:6], 16), int(s[6:8], 16))
    raise ValueError(f"Invalid hex color: {h}")


def write_png(path: Path, grid: list[list[RGBA]], scale: int = SCALE) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    uh = len(grid)
    uw = len(grid[0]) if uh > 0 else 0
    w, h = uw * scale, uh * scale

    raw = bytearray()
    for uy in range(uh):
        row_bytes = bytearray()
        for ux in range(uw):
            r, g, b, a = grid[uy][ux]
            for _ in range(scale):
                row_bytes.extend((r, g, b, a))
        for _ in range(scale):
            raw.append(0)  # PNG filter type 0 (None)
            raw.extend(row_bytes)

    def chunk(tag: bytes, data: bytes) -> bytes:
        crc = zlib.crc32(tag + data) & 0xFFFFFFFF
        return struct.pack(">I", len(data)) + tag + data + struct.pack(">I", crc)

    png = bytearray(b"\x89PNG\r\n\x1a\n")
    png.extend(chunk(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 6, 0, 0, 0)))
    png.extend(chunk(b"IDAT", zlib.compress(bytes(raw), 9)))
    png.extend(chunk(b"IEND", b""))
    path.write_bytes(png)
    emit_godot_import(path, w, h)


def emit_godot_import(png_path: Path, width: int, height: int) -> None:
    """Emit Godot 4 .import and .godot/imported/*.ctex so CLI/runtime loads without waiting for editor scan."""
    cwebp = shutil.which("cwebp")
    if not cwebp:
        return

    rel_to_client = png_path.relative_to(ROOT / "Knight-Client").as_posix()
    res_path = f"res://{rel_to_client}"
    md5_hex = hashlib.md5(res_path.encode("utf-8")).hexdigest()
    ctex_name = f"{png_path.name}-{md5_hex}.ctex"
    ctex_rel = f"res://.godot/imported/{ctex_name}"
    ctex_abs = ROOT / "Knight-Client" / ".godot" / "imported" / ctex_name
    ctex_abs.parent.mkdir(parents=True, exist_ok=True)

    with tempfile.NamedTemporaryFile(suffix=".webp", delete=False) as tmp:
        tmp_webp = Path(tmp.name)
    try:
        subprocess.run(
            [cwebp, "-quiet", "-lossless", "-exact", str(png_path), "-o", str(tmp_webp)],
            check=True,
        )
        webp_bytes = tmp_webp.read_bytes()
    finally:
        tmp_webp.unlink(missing_ok=True)

    # Godot 4 GST2 StreamTexture2D binary container (version=1, flags=0x0d000000, DATA_FORMAT_WEBP=2, RGBA8=5)
    gst2 = bytearray()
    gst2.extend(struct.pack("<4sIIIIIIII", b"GST2", 1, width, height, 0x0D000000, 0xFFFFFFFF, 0, 0, 0))
    gst2.extend(struct.pack("<IHHIII", 2, width, height, 0, 5, len(webp_bytes)))
    gst2.extend(webp_bytes)
    ctex_abs.write_bytes(gst2)

    alphabet = "0123456789abcdefghijklmnopqrstuvwxyz"
    uid_num = int(md5_hex[:13], 16) | (1 << 50)
    uid_chars = []
    while uid_num > 0 and len(uid_chars) < 13:
        uid_num, rem = divmod(uid_num, 36)
        uid_chars.append(alphabet[rem])
    uid_str = "uid://" + "".join(uid_chars)

    import_text = f"""[remap]

importer="texture"
type="CompressedTexture2D"
uid="{uid_str}"
path="{ctex_rel}"
metadata={{
"vram_texture": false
}}

[deps]

source_file="{res_path}"
dest_files=["{ctex_rel}"]

[params]

compress/mode=0
compress/high_quality=false
compress/lossy_quality=0.7
compress/uastc_level=0
compress/rdo_quality_loss=0.0
compress/hdr_compression=1
compress/normal_map=0
compress/channel_pack=0
mipmaps/generate=false
mipmaps/limit=-1
roughness/mode=0
roughness/src_normal=""
process/channel_remap/red=0
process/channel_remap/green=1
process/channel_remap/blue=2
process/channel_remap/alpha=3
process/fix_alpha_border=true
process/premult_alpha=false
process/normal_map_invert_y=false
process/hdr_as_srgb=false
process/hdr_clamp_exposure=false
process/size_limit=0
detect_3d/compress_to=1
"""
    png_path.with_name(png_path.name + ".import").write_text(import_text, encoding="utf-8")


def make_canvas(uw: int, uh: int, fill: RGBA = TRANSPARENT) -> list[list[RGBA]]:
    return [[fill for _ in range(uw)] for _ in range(uh)]


def set_px(g: list[list[RGBA]], x: int, y: int, c: RGBA) -> None:
    if 0 <= y < len(g) and 0 <= x < len(g[0]):
        g[y][x] = c


def fill_rect(g: list[list[RGBA]], x0: int, y0: int, w: int, h: int, c: RGBA) -> None:
    for y in range(y0, y0 + h):
        for x in range(x0, x0 + w):
            set_px(g, x, y, c)


def draw_ascii(path: Path, rows: list[str], palette: dict[str, RGBA]) -> None:
    uh = len(rows)
    uw = max(len(r) for r in rows)
    g = make_canvas(uw, uh)
    for y, row in enumerate(rows):
        for x, ch in enumerate(row):
            if ch != ".":
                g[y][x] = palette[ch]
    write_png(path, g)


def draw_centered_icon(
    path: Path,
    rows: list[str],
    palette: dict[str, RGBA],
    canvas_uw: int = 12,
    canvas_uh: int = 12,
) -> None:
    """Trim transparent margins of an ASCII sprite and center it on an even-sized canvas."""
    non_empty = [
        (x, y, ch)
        for y, row in enumerate(rows)
        for x, ch in enumerate(row)
        if ch != "."
    ]
    g = make_canvas(canvas_uw, canvas_uh)
    if non_empty:
        min_x = min(x for x, _, _ in non_empty)
        max_x = max(x for x, _, _ in non_empty)
        min_y = min(y for _, y, _ in non_empty)
        max_y = max(y for _, y, _ in non_empty)
        cw = max_x - min_x + 1
        ch = max_y - min_y + 1
        ox = (canvas_uw - cw) // 2 - min_x
        oy = (canvas_uh - ch) // 2 - min_y
        for x, y, symbol in non_empty:
            set_px(g, ox + x, oy + y, palette[symbol])
    write_png(path, g)


def build_panel_stone() -> None:
    """24x24 upx (48x48 px) primary obsidian-iron stone frame with warm gold corner rivets."""
    uw, uh = 24, 24
    out = hex_rgba("#070A10")
    bevel_hi = hex_rgba("#465878")
    bevel_mid = hex_rgba("#324059")
    bevel_lo = hex_rgba("#0E1420")
    groove = hex_rgba("#090D16")
    inner_lip = hex_rgba("#1E293D")
    body = hex_rgba("#141B29")
    gold_hi = hex_rgba("#FFF0A8")
    gold_mid = hex_rgba("#E5A93C")
    gold_lo = hex_rgba("#8C5314")

    g = make_canvas(uw, uh, body)

    # Outer 1-upx chamfer: clear 4 corners
    for cx, cy in ((0, 0), (uw - 1, 0), (0, uh - 1), (uw - 1, uh - 1)):
        set_px(g, cx, cy, TRANSPARENT)

    # Outer black-iron outline following chamfer
    for x in range(1, uw - 1):
        set_px(g, x, 0, out)
        set_px(g, x, uh - 1, out)
    for y in range(1, uh - 1):
        set_px(g, 0, y, out)
        set_px(g, uw - 1, y, out)
    for cx, cy in ((1, 1), (uw - 2, 1), (1, uh - 2), (uw - 2, uh - 2)):
        set_px(g, cx, cy, out)

    # Stone frame band (thickness 2 upx at ring 1..2)
    for x in range(2, uw - 2):
        set_px(g, x, 1, bevel_hi)
        set_px(g, x, 2, bevel_mid)
        set_px(g, x, uh - 3, bevel_mid)
        set_px(g, x, uh - 2, bevel_lo)
    for y in range(2, uh - 2):
        set_px(g, 1, y, bevel_hi if y < uh - 3 else bevel_mid)
        set_px(g, 2, y, bevel_mid)
        set_px(g, uw - 3, y, bevel_mid)
        set_px(g, uw - 2, y, bevel_lo)

    # Recessed groove at ring 3 + subtle inner stone rim at ring 4
    for x in range(3, uw - 3):
        set_px(g, x, 3, groove)
        set_px(g, x, uh - 4, groove)
    for y in range(3, uh - 3):
        set_px(g, 3, y, groove)
        set_px(g, uw - 4, y, groove)

    for x in range(4, uw - 4):
        set_px(g, x, 4, inner_lip)
        set_px(g, x, uh - 5, bevel_lo)
    for y in range(4, uh - 4):
        set_px(g, 4, y, inner_lip)
        set_px(g, uw - 5, y, bevel_lo)

    # Forged corner L-clasps + 2x2 warm-gold rivets at corners for strong readability on large modals
    clasp_hi = hex_rgba("#647899")
    clasp_mid = hex_rgba("#3E4E6B")
    for sx, sy in ((0, 0), (1, 0), (0, 1), (1, 1)):
        ox = 1 if sx == 0 else uw - 2
        oy = 1 if sy == 0 else uh - 2
        dx = 1 if sx == 0 else -1
        dy = 1 if sy == 0 else -1
        for arm in range(1, 7):
            set_px(g, ox + dx * arm, oy, clasp_hi if sy == 0 else clasp_mid)
            set_px(g, ox, oy + dy * arm, clasp_hi if sx == 0 else clasp_mid)
            set_px(g, ox + dx * arm, oy + dy, clasp_mid)
            set_px(g, ox + dx, oy + dy * arm, clasp_mid)

        rx = 2 if sx == 0 else uw - 4
        ry = 2 if sy == 0 else uh - 4
        fill_rect(g, rx - 1, ry - 1, 4, 4, out)
        set_px(g, rx, ry, gold_hi)
        set_px(g, rx + 1, ry, gold_mid)
        set_px(g, rx, ry + 1, gold_mid)
        set_px(g, rx + 1, ry + 1, gold_lo)

    for cx, cy in ((1, 1), (uw - 2, 1), (1, uh - 2), (uw - 2, uh - 2)):
        set_px(g, cx, cy, out)

    write_png(THEME_DIR / "panel_stone.png", g)


def build_panel_card() -> None:
    """16x16 upx (32x32 px) secondary clean chamfered slate card (no rivets)."""
    uw, uh = 16, 16
    out = hex_rgba("#070A10")
    hi = hex_rgba("#384866")
    lo = hex_rgba("#101624")
    groove = hex_rgba("#0D131F")
    body = hex_rgba("#1B2436")

    g = make_canvas(uw, uh, body)
    for cx, cy in ((0, 0), (uw - 1, 0), (0, uh - 1), (uw - 1, uh - 1)):
        set_px(g, cx, cy, TRANSPARENT)
    for x in range(1, uw - 1):
        set_px(g, x, 0, out)
        set_px(g, x, uh - 1, out)
    for y in range(1, uh - 1):
        set_px(g, 0, y, out)
        set_px(g, uw - 1, y, out)
    for cx, cy in ((1, 1), (uw - 2, 1), (1, uh - 2), (uw - 2, uh - 2)):
        set_px(g, cx, cy, out)

    for x in range(2, uw - 2):
        set_px(g, x, 1, hi)
        set_px(g, x, uh - 2, lo)
        set_px(g, x, 2, groove)
    for y in range(2, uh - 2):
        set_px(g, 1, y, hi)
        set_px(g, uw - 2, y, lo)
    write_png(THEME_DIR / "panel_card.png", g)


def build_recessed_panels() -> None:
    """12x12 upx (24x24 px) carved recessed well + amber-focused input well."""
    uw, uh = 12, 12
    for filename, rim_top, rim_bot, inner_top, body_hex in (
        ("panel_recessed.png", "#06080E", "#293752", "#070A12", "#0B0F18"),
        ("panel_recessed_focus.png", "#E59426", "#FFD97D", "#090D16", "#0F1624"),
    ):
        g = make_canvas(uw, uh, hex_rgba(body_hex))
        for cx, cy in ((0, 0), (uw - 1, 0), (0, uh - 1), (uw - 1, uh - 1)):
            set_px(g, cx, cy, TRANSPARENT)
        rt = hex_rgba(rim_top)
        rb = hex_rgba(rim_bot)
        it = hex_rgba(inner_top)
        for x in range(1, uw - 1):
            set_px(g, x, 0, rt)
            set_px(g, x, uh - 1, rb)
            set_px(g, x, 1, it)
        for y in range(1, uh - 1):
            set_px(g, 0, y, rt)
            set_px(g, uw - 1, y, rb)
            set_px(g, 1, y, it)
        write_png(THEME_DIR / filename, g)


def build_tactile_button(
    prefix: str,
    normal_spec: tuple[str, str, str, str],
    hover_spec: tuple[str, str, str, str],
    pressed_spec: tuple[str, str, str, str],
) -> None:
    """18x14 upx (36x28 px) chamfered forged pixel button with 2-upx bottom lip and 1-upx press drop."""
    uw, uh = 18, 14
    out = hex_rgba("#080B12")

    def render_raised(spec: tuple[str, str, str, str]) -> list[list[RGBA]]:
        top_hi, face, crease, lip = (hex_rgba(c) for c in spec)
        g = make_canvas(uw, uh, face)
        for cx, cy in ((0, 0), (uw - 1, 0), (0, uh - 1), (uw - 1, uh - 1)):
            set_px(g, cx, cy, TRANSPARENT)
        for x in range(1, uw - 1):
            set_px(g, x, 0, out)
            set_px(g, x, uh - 1, out)
        for y in range(1, uh - 1):
            set_px(g, 0, y, out)
            set_px(g, uw - 1, y, out)
        for cx, cy in ((1, 1), (uw - 2, 1), (1, uh - 2), (uw - 2, uh - 2)):
            set_px(g, cx, cy, out)

        for x in range(2, uw - 2):
            set_px(g, x, 1, top_hi)
            set_px(g, x, uh - 4, crease)
            set_px(g, x, uh - 3, lip)
            set_px(g, x, uh - 2, lip)
        for y in range(2, uh - 4):
            set_px(g, 1, y, top_hi)
            set_px(g, uw - 2, y, crease)
        for y in (uh - 4, uh - 3):
            set_px(g, 1, y, lip)
            set_px(g, uw - 2, y, lip)
        return g

    def render_pressed(spec: tuple[str, str, str, str]) -> list[list[RGBA]]:
        top_hi, face, crease, lip = (hex_rgba(c) for c in spec)
        g = make_canvas(uw, uh, TRANSPARENT)
        # Top row y=0 is transparent so the cap physically drops 1 upx (2 screen px)
        for y in range(2, uh - 1):
            for x in range(1, uw - 1):
                set_px(g, x, y, face)
        for x in range(1, uw - 1):
            set_px(g, x, 1, out)
            set_px(g, x, uh - 1, out)
        set_px(g, 0, 1, TRANSPARENT)
        set_px(g, uw - 1, 1, TRANSPARENT)
        set_px(g, 0, uh - 1, TRANSPARENT)
        set_px(g, uw - 1, uh - 1, TRANSPARENT)
        for y in range(2, uh - 1):
            set_px(g, 0, y, out)
            set_px(g, uw - 1, y, out)
        for cx, cy in ((1, 2), (uw - 2, 2), (1, uh - 2), (uw - 2, uh - 2)):
            set_px(g, cx, cy, out)

        for x in range(2, uw - 2):
            set_px(g, x, 2, top_hi)
            set_px(g, x, uh - 3, crease)
            set_px(g, x, uh - 2, lip)
        for y in range(3, uh - 3):
            set_px(g, 1, y, top_hi)
            set_px(g, uw - 2, y, crease)
        return g

    write_png(THEME_DIR / f"{prefix}_normal.png", render_raised(normal_spec))
    write_png(THEME_DIR / f"{prefix}_hover.png", render_raised(hover_spec))
    write_png(THEME_DIR / f"{prefix}_pressed.png", render_pressed(pressed_spec))


def build_disabled_ghost_and_tabs() -> None:
    """Shared disabled button, ghost hover/pressed, focus bracket, tabs, and progress bars."""
    # Disabled button (18x14 upx, low-contrast locked stone)
    uw, uh = 18, 14
    out = hex_rgba("#090C12")
    hi = hex_rgba("#2B3447")
    face = hex_rgba("#1D2330")
    lip = hex_rgba("#131822")
    g = make_canvas(uw, uh, face)
    for cx, cy in ((0, 0), (uw - 1, 0), (0, uh - 1), (uw - 1, uh - 1)):
        set_px(g, cx, cy, TRANSPARENT)
    for x in range(1, uw - 1):
        set_px(g, x, 0, out)
        set_px(g, x, uh - 1, out)
        if 2 <= x <= uw - 3:
            set_px(g, x, 1, hi)
            set_px(g, x, uh - 2, lip)
    for y in range(1, uh - 1):
        set_px(g, 0, y, out)
        set_px(g, uw - 1, y, out)
    for cx, cy in ((1, 1), (uw - 2, 1), (1, uh - 2), (uw - 2, uh - 2)):
        set_px(g, cx, cy, out)
    write_png(THEME_DIR / "btn_disabled.png", g)

    # Ghost hover & pressed (12x12 upx chamfered subtle slate)
    for name, bg_hex, rim_hex in (
        ("btn_ghost_hover.png", "#25334BCC", "#516587DD"),
        ("btn_ghost_pressed.png", "#161F30E6", "#33425CDD"),
    ):
        gg = make_canvas(12, 12, hex_rgba(bg_hex))
        for cx, cy in ((0, 0), (11, 0), (0, 11), (11, 11)):
            set_px(gg, cx, cy, TRANSPARENT)
        rim = hex_rgba(rim_hex)
        for x in range(1, 11):
            set_px(gg, x, 0, rim)
            set_px(gg, x, 11, rim)
        for y in range(1, 11):
            set_px(gg, 0, y, rim)
            set_px(gg, 11, y, rim)
        write_png(THEME_DIR / name, gg)

    # Focus targeting bracket (16x16 upx, transparent interior)
    fg = make_canvas(16, 16, TRANSPARENT)
    gold = hex_rgba("#FFD97D")
    amber = hex_rgba("#E59426")
    for sx in (0, 1):
        for sy in (0, 1):
            ox = 0 if sx == 0 else 15
            oy = 0 if sy == 0 else 15
            dx = 1 if sx == 0 else -1
            dy = 1 if sy == 0 else -1
            for i in range(1, 5):
                set_px(fg, ox + dx * i, oy, out)
                set_px(fg, ox, oy + dy * i, out)
                set_px(fg, ox + dx * i, oy + dy, gold if sy == 0 else amber)
                set_px(fg, ox + dx, oy + dy * i, gold if sy == 0 else amber)
    write_png(THEME_DIR / "focus_ring.png", fg)

    # Tabs (16x14 upx)
    ta = make_canvas(16, 14, hex_rgba("#243047"))
    for cx, cy in ((0, 0), (15, 0)):
        set_px(ta, cx, cy, TRANSPARENT)
    for x in range(1, 15):
        set_px(ta, x, 0, out)
        set_px(ta, x, 1, hex_rgba("#4E6182"))
    for y in range(1, 12):
        set_px(ta, 0, y, out)
        set_px(ta, 15, y, out)
    fill_rect(ta, 0, 12, 16, 1, hex_rgba("#FFE082"))
    fill_rect(ta, 0, 13, 16, 1, hex_rgba("#E59426"))
    write_png(THEME_DIR / "tab_active.png", ta)

    ti = make_canvas(16, 14, hex_rgba("#12182699"))
    for cx, cy in ((0, 0), (15, 0)):
        set_px(ti, cx, cy, TRANSPARENT)
    fill_rect(ti, 0, 13, 16, 1, hex_rgba("#293752"))
    write_png(THEME_DIR / "tab_inactive.png", ti)

    # Progress bar track & tintable white fill (12x10 upx)
    tr = make_canvas(12, 10, hex_rgba("#090D16"))
    for cx, cy in ((0, 0), (11, 0), (0, 9), (11, 9)):
        set_px(tr, cx, cy, TRANSPARENT)
    for x in range(1, 11):
        set_px(tr, x, 0, out)
        set_px(tr, x, 1, hex_rgba("#04060A"))
        set_px(tr, x, 8, hex_rgba("#1F2A3E"))
        set_px(tr, x, 9, out)
    for y in range(1, 9):
        set_px(tr, 0, y, out)
        set_px(tr, 11, y, out)
    write_png(THEME_DIR / "bar_track.png", tr)

    bf = make_canvas(10, 10, TRANSPARENT)
    fill_rect(bf, 1, 1, 8, 2, hex_rgba("#FFFFFF"))
    fill_rect(bf, 1, 3, 8, 4, hex_rgba("#E2E8F0"))
    fill_rect(bf, 1, 7, 8, 2, hex_rgba("#A6B5CC"))
    write_png(THEME_DIR / "bar_fill_white.png", bf)


def build_icons() -> None:
    """Crisp 1upx=2px game semantic icons symmetrically centered on 12x12 upx (24x24 px)."""
    k = hex_rgba("#070A10")

    # 1. Meta Currency: Soul Blue Crystal (12x12 upx = 24x24 px)
    draw_centered_icon(
        ICON_DIR / "icon_coin_blue.png",
        [
            "....KKKK....",
            "...KWWWWK...",
            "..KWWLLBBK..",
            ".KWWLLLLBBK.",
            ".KWLLLLBBDK.",
            "KWLLLLBBBBDK",
            "KLLLLBBBBDDK",
            ".KLLBBBBDDK.",
            ".KLBBBBDDDK.",
            "..KBBBBDDK..",
            "...KDDDDK...",
            "....KKKK....",
        ],
        {
            "K": k,
            "W": hex_rgba("#E0F2FE"),
            "L": hex_rgba("#7DD3FC"),
            "B": hex_rgba("#38BDF8"),
            "D": hex_rgba("#0284C7"),
        },
    )

    # 2. Run Currency: Dungeon Gold Coin (12x12 upx = 24x24 px)
    draw_centered_icon(
        ICON_DIR / "icon_coin_gold.png",
        [
            "...KKKKKK...",
            "..KWWWWYYK..",
            ".KWWYYYYGGK.",
            "KWWYYSSYYGGK",
            "KWYYYSWYYYGK",
            "KWYYYSWYYYGK",
            "KWYYYSWYYYGK",
            "KWYYYSWYYYGK",
            "KYYYYSSGGGGK",
            ".KYYYYGGGGK.",
            "..KGGGGDDK..",
            "...KKKKKK...",
        ],
        {
            "K": k,
            "W": hex_rgba("#FEF9C3"),
            "Y": hex_rgba("#FBBF24"),
            "G": hex_rgba("#D97706"),
            "S": hex_rgba("#B45309"),
            "D": hex_rgba("#92400E"),
        },
    )

    # 3. Star Filled & Star Empty (centered on 12x12 upx = 24x24 px)
    star_shape = [
        ".....K.....",
        "....KWK....",
        "...KWYYK...",
        "KKKKWYYKKKK",
        "KWWYYYYYYGK",
        ".KWYYYYYGK.",
        "..KYYYYGK..",
        ".KYYGGGYYK.",
        ".KYGK.KGGK.",
        "KKKK...KKKK",
    ]
    draw_centered_icon(
        ICON_DIR / "icon_star_filled.png",
        star_shape,
        {
            "K": k,
            "W": hex_rgba("#FEF08A"),
            "Y": hex_rgba("#FACC15"),
            "G": hex_rgba("#CA8A04"),
        },
    )
    draw_centered_icon(
        ICON_DIR / "icon_star_empty.png",
        star_shape,
        {
            "K": k,
            "W": hex_rgba("#334155"),
            "Y": hex_rgba("#1E293B"),
            "G": hex_rgba("#0F172A"),
        },
    )

    # 4. Padlock Icon (centered on 12x12 upx = 24x24 px)
    draw_centered_icon(
        ICON_DIR / "icon_lock.png",
        [
            "...KKKKK...",
            "..KSSSSSK..",
            ".KSSKKKSSK.",
            ".KSK...KSK.",
            "KKKKKKKKKKK",
            "KWWWWYYYYGK",
            "KWYYYYYYYGK",
            "KWYYKKKYYGK",
            "KYYYKKKGGGK",
            "KGGGGGGGGGK",
            "KKKKKKKKKKK",
        ],
        {
            "K": k,
            "S": hex_rgba("#94A3B8"),
            "W": hex_rgba("#FDE68A"),
            "Y": hex_rgba("#E5A93C"),
            "G": hex_rgba("#925814"),
        },
    )

    # 5. Close (X) & Refresh Icons (centered on 12x12 upx = 24x24 px)
    draw_centered_icon(
        ICON_DIR / "icon_close.png",
        [
            ".KKK...KKK.",
            "KWWWK.KWWWK",
            "KWWWWKWWWWK",
            ".KWWWWWWWK.",
            "..KWWWWWK..",
            "..KWWSSWK..",
            ".KWWSSSWWK.",
            "KWWSSKSSWWK",
            "KWSSK.KSSWK",
            ".KKK...KKK.",
        ],
        {
            "K": k,
            "W": hex_rgba("#E2E8F0"),
            "S": hex_rgba("#94A3B8"),
        },
    )
    draw_centered_icon(
        ICON_DIR / "icon_refresh.png",
        [
            "...KKKKKK..",
            "..KWWWWWWK.",
            ".KWWKKKKWWK",
            "KWWK...KWWK",
            "KWK...KWWWW",
            "KK.....KKKK",
            "KKKK.....KK",
            "WWWWK...KWK",
            "KSSK...KSSK",
            ".KSSKKKKSSK",
            "..KSSSSSSK.",
        ],
        {
            "K": k,
            "W": hex_rgba("#E2E8F0"),
            "S": hex_rgba("#94A3B8"),
        },
    )

    # 6. Top-bar pixel icons: Account, Settings, Quit (centered on 12x12 upx = 24x24 px)
    draw_centered_icon(
        ICON_DIR / "icon_account.png",
        [
            "...KKKKKK...",
            "..KWWWWWWK..",
            ".KWWLLLLWWK.",
            ".KWKKKKKKWK.",
            ".KWKBBBBKWK.",
            "..KKKKKKKK..",
            "..KLLLLLLK..",
            ".KLLLLLLLLK.",
            "KLLWWLLWWLLK",
            "KLLWWLLWWLLK",
            "KKKKKKKKKKKK",
        ],
        {
            "K": k,
            "W": hex_rgba("#F4EFE6"),
            "L": hex_rgba("#CBD5E1"),
            "B": hex_rgba("#38BDF8"),
        },
    )
    draw_centered_icon(
        ICON_DIR / "icon_settings.png",
        [
            "....KKKK....",
            ".KK.KWWK.KK.",
            "KWWKKWWKKWWK",
            "KWWWWLLWWWWK",
            ".KWWK..KWWK.",
            "KKWLK..KLWKK",
            "KWWLK..KLWWK",
            "KKWSK..KSWKK",
            ".KSSK..KSSK.",
            "KSSSSKKSSSSK",
            ".KK.KSSK.KK.",
            "....KKKK....",
        ],
        {
            "K": k,
            "W": hex_rgba("#F4EFE6"),
            "L": hex_rgba("#CBD5E1"),
            "S": hex_rgba("#64748B"),
        },
    )
    draw_centered_icon(
        ICON_DIR / "icon_quit.png",
        [
            "....KKKK....",
            "....KWWK....",
            ".KK.KWWK.KK.",
            "KRRKKWWKKRRK",
            "KRRWKWWKWRRK",
            "KRK.KWWK.KRK",
            "KRK..KK..KRK",
            "KRRK....KRRK",
            ".KRRKKKKRRK.",
            "..KRRRRRRK..",
            "...KKKKKK...",
        ],
        {
            "K": k,
            "W": hex_rgba("#FECACA"),
            "R": hex_rgba("#F87171"),
        },
    )

    # 7. Stat Icons: HP Heart, Shield, Energy Drop, Attack Sword, Speed Boot (12x12 upx = 24x24 px)
    draw_centered_icon(
        ICON_DIR / "icon_hp.png",
        [
            ".KKK...KKK.",
            "KWWWK.KRRRK",
            "KWWWRKRRRRK",
            "KWRRRRRRRDK",
            "KRRRRRRRRDK",
            ".KRRRRRRDK.",
            "..KRRRRDK..",
            "...KRRDK...",
            "....KDK....",
            ".....K.....",
        ],
        {
            "K": k,
            "W": hex_rgba("#FECACA"),
            "R": hex_rgba("#EF4444"),
            "D": hex_rgba("#991B1B"),
        },
    )
    draw_centered_icon(
        ICON_DIR / "icon_shield.png",
        [
            ".KKKKKKKKK.",
            "KWWWWTTTTTK",
            "KWWTTTTDDDK",
            "KWTTTTTDDDK",
            "KWTTTTTDDDK",
            ".KTTTTTDDK.",
            ".KTTTTDDDK.",
            "..KTTTDDK..",
            "...KTTDK...",
            "....KDK....",
            ".....K.....",
        ],
        {
            "K": k,
            "W": hex_rgba("#CCFBF1"),
            "T": hex_rgba("#2DD4BF"),
            "D": hex_rgba("#0F766E"),
        },
    )
    draw_centered_icon(
        ICON_DIR / "icon_energy.png",
        [
            ".....K.....",
            "....KWK....",
            "...KWWBK...",
            "..KWWBBBK..",
            ".KWWBBBBBK.",
            "KWWBBBBBBBK",
            "KWBBBBBBDDK",
            "KBBBBBBBDDK",
            ".KBBBBBDDK.",
            "..KDDDDDK..",
            "...KKKKK...",
        ],
        {
            "K": k,
            "W": hex_rgba("#DBEAFE"),
            "B": hex_rgba("#3B82F6"),
            "D": hex_rgba("#1D4ED8"),
        },
    )
    draw_centered_icon(
        ICON_DIR / "icon_atk.png",
        [
            ".......KKKK",
            "......KWWOK",
            ".....KWWOK.",
            "....KWWOK..",
            ".KKKWWOK...",
            "KGGGGOK....",
            ".KGGGKKKK..",
            ".KYYGGGGK..",
            "KYYK.KKKK..",
            "KKK........",
        ],
        {
            "K": k,
            "W": hex_rgba("#FFEDD5"),
            "O": hex_rgba("#FB923C"),
            "G": hex_rgba("#F59E0B"),
            "Y": hex_rgba("#B45309"),
        },
    )
    draw_centered_icon(
        ICON_DIR / "icon_spd.png",
        [
            "....KKKK...",
            "...KWWWWK..",
            "...KWLLLK..",
            "..KKLLLLK..",
            "..KLLLLLK..",
            ".KLLLLLLKK.",
            "KWWWWLLLLLK",
            "KLLLLLLLLDK",
            "KDDDDDDDDDK",
            "KKKKKKKKKKK",
        ],
        {
            "K": k,
            "W": hex_rgba("#ECFCCB"),
            "L": hex_rgba("#A3E635"),
            "D": hex_rgba("#4D7C0F"),
        },
    )
    draw_centered_icon(
        ICON_DIR / "icon_swap.png",
        [
            "......KK...",
            "......KWK..",
            ".KKKKKKWWK.",
            "KWWWWWWWWWK",
            ".KKKKKKSSK.",
            "..KK..KSK..",
            ".KWK..KK...",
            "KWWKKKKKK..",
            "KSSSSSSSSK.",
            ".KSKKKKKK..",
            "..KK.......",
        ],
        {
            "K": k,
            "W": hex_rgba("#E2E8F0"),
            "S": hex_rgba("#94A3B8"),
        },
    )


def build_weapon_icons() -> None:
    """Generate 7 transparent-background pixel firearm sprites (24x12 upx = 48x24 px)."""
    k = hex_rgba("#070A10")
    base_pal = {
        "K": k,
        "D": hex_rgba("#2B3347"),
        "M": hex_rgba("#52607D"),
        "L": hex_rgba("#94A3B8"),
        "H": hex_rgba("#E2E8F0"),
        "W": hex_rgba("#92400E"),
        "w": hex_rgba("#B45309"),
    }

    # 1. Rifle (gold energy core #F7B731)
    draw_centered_icon(
        WEAPON_DIR / "weapon_1.png",
        [
            "................KK......",
            "..KKKKKKKKKKKKKKKKKKKKK.",
            ".KLLLLHHHHLLLLLLMMKKKKK.",
            "KDDMMMMCCCCHHHMMMMLLLLK.",
            "KDKKKKMMMMKKKKKMMKKKKK..",
            "KK..KDDK..KDDK..........",
            "....KKK...KDDK..........",
            "..........KKKK..........",
        ],
        {**base_pal, "C": hex_rgba("#F7B731")},
        canvas_uw=24,
        canvas_uh=12,
    )

    # 2. Shotgun (wooden pump #92400E + coral core #FF7F50)
    draw_centered_icon(
        WEAPON_DIR / "weapon_2.png",
        [
            "....KKKKKKKKKKKKKKKKKK..",
            "..KKLLLLHHHHLLLLLLLLLLK.",
            ".KWWwMMMMCCCCHHHHHHHMMK.",
            "KWWWKKMMKKKKWWWWwKKKKK..",
            "KWWK.KDDK...KKKKK.......",
            "KKK..KKKK...............",
        ],
        {**base_pal, "C": hex_rgba("#FF7F50")},
        canvas_uw=24,
        canvas_uh=12,
    )

    # 3. Burst Rifle (cyan tri-vent #00B4D8 / #74F9FF)
    draw_centered_icon(
        WEAPON_DIR / "weapon_3.png",
        [
            "......KKKKKKKKKKKKK.....",
            "...KKKLLLLHHHHLLLLLKKKK.",
            "..KDDMMCCcMMCCcMMHHHHLLK",
            ".KDDMMMMCCCCMMMMMLLLLKK.",
            "KDDKKKMMMMKKKKKDDKKKK...",
            "KKK..KDDK.....KDDK......",
            ".....KKKK.....KKKK......",
        ],
        {**base_pal, "C": hex_rgba("#00B4D8"), "c": hex_rgba("#74F9FF")},
        canvas_uw=24,
        canvas_uh=12,
    )

    # 4. Grenade Launcher (rotary drum + amber/orange core #FF6B35 / #FFBE0B)
    draw_centered_icon(
        WEAPON_DIR / "weapon_4.png",
        [
            "......KKKKKKKKKKKKKKK...",
            "..KKKKLLLCCccLLLLHHHHKK.",
            ".KDDMMKLLCccCKMMLLLLLLK.",
            "KDDMMMKLLCCCCKMMLLLLLLK.",
            "KDKKKKKLLCCccKKKKKKKKKK.",
            "KK....KDDKKKK...........",
            "......KDDK..............",
            "......KKKK..............",
        ],
        {**base_pal, "C": hex_rgba("#FF6B35"), "c": hex_rgba("#FFBE0B")},
        canvas_uw=24,
        canvas_uh=12,
    )

    # 5. Piercing Sniper (long barrel + top scope + ice-blue core #38BDF8)
    draw_centered_icon(
        WEAPON_DIR / "weapon_5.png",
        [
            ".....KKKKKK.............",
            "....KCCCCCCK............",
            "..KKKKKKKKKKKKKKKKKKKKKK",
            ".KLLLLHHHHLLLLLLMMMMLLLK",
            "KDDMMMCCCCHHHHHHHHHHLLK.",
            "KDKKKKMMMMKKKKKDDKKKKK..",
            "KK...KDDK.....KKKK......",
            ".....KKKK...............",
        ],
        {**base_pal, "C": hex_rgba("#38BDF8")},
        canvas_uw=24,
        canvas_uh=12,
    )

    # 6. High-ROF SMG (compact receiver + extended mag + yellow core #FACC15)
    draw_centered_icon(
        WEAPON_DIR / "weapon_6.png",
        [
            "....KKKKKKKKKKKKKK......",
            "..KKLLLLHHHHLLLLLLKKKK..",
            ".KDDMMMMCCCCHHHHMMLLLLK.",
            "KDDKKKKKMMMMKKKKKKMMKK..",
            "KK..KDDK..KDDK..........",
            "....KKKK..KDDK..........",
            "..........KDDK..........",
            "..........KKKK..........",
        ],
        {**base_pal, "C": hex_rgba("#FACC15")},
        canvas_uw=24,
        canvas_uh=12,
    )

    # 7. Plasma Cannon (split dual rails + glowing magenta-violet core #A855F7 / #F0ABFC)
    draw_centered_icon(
        WEAPON_DIR / "weapon_7.png",
        [
            "....KKKKKKKKKKKKKKKKKK..",
            "..KKLLLLHHHHHHHHHHLLLLK.",
            ".KDDMMCCCCCCCCCCCCcHHHK.",
            "KDDMMMCCcCCCCCCCCccKKKK.",
            ".KDDMMCCCCCCCCCCCCcHHHK.",
            "..KKLLLLHHHHHHHHHHLLLLK.",
            "....KKKKKKKDDKKKKKKKKK..",
            ".........KDDK...........",
            ".........KKKK...........",
        ],
        {**base_pal, "C": hex_rgba("#A855F7"), "c": hex_rgba("#F0ABFC")},
        canvas_uw=24,
        canvas_uh=12,
    )


def build_battle_controls() -> None:
    """Generate 1upx=2px nearest-neighbor joystick, circular action rings, and transparent battle icons."""
    import math

    k = hex_rgba("#070A10")

    def build_joystick_base() -> None:
        uw = 96
        c = (uw - 1) / 2.0
        g = make_canvas(uw, uw, TRANSPARENT)
        out = hex_rgba("#070A10CC")
        bevel_hi = hex_rgba("#465878D8")
        bevel_mid = hex_rgba("#293752D0")
        bevel_lo = hex_rgba("#131A26D8")
        groove = hex_rgba("#090D16B0")
        guide_ring = hex_rgba("#223047AA")
        interior = hex_rgba("#0B0F1888")

        for y in range(uw):
            dy = y - c
            for x in range(uw):
                dx = x - c
                d = math.hypot(dx, dy)
                if d > 47.0:
                    continue
                if d >= 45.8:
                    set_px(g, x, y, out)
                elif d >= 43.6:
                    ang = dx + dy
                    if ang < -18.0:
                        set_px(g, x, y, bevel_hi)
                    elif ang > 18.0:
                        set_px(g, x, y, bevel_lo)
                    else:
                        set_px(g, x, y, bevel_mid)
                elif d >= 42.4:
                    set_px(g, x, y, groove)
                elif 27.2 <= d <= 28.8:
                    set_px(g, x, y, guide_ring)
                else:
                    set_px(g, x, y, interior)

        # Cardinal directional chevron ticks (N, S, E, W)
        tick_hi = hex_rgba("#94A3B8E8")
        tick_dark = hex_rgba("#070A10E0")
        for direction_x, direction_y in ((0, -1), (0, 1), (1, 0), (-1, 0)):
            px_x = -direction_y
            px_y = direction_x
            for step in range(4):
                dist = 37 + step
                half_w = max(0, 3 - step)
                cx = round(c + direction_x * dist)
                cy = round(c + direction_y * dist)
                for w in range(-half_w - 1, half_w + 2):
                    tx = cx + px_x * w
                    ty = cy + px_y * w
                    if abs(w) <= half_w:
                        set_px(g, tx, ty, tick_hi)
                    else:
                        set_px(g, tx, ty, tick_dark)
            tip_x = round(c + direction_x * 41)
            tip_y = round(c + direction_y * 41)
            set_px(g, tip_x, tip_y, tick_dark)

        write_png(BATTLE_DIR / "joystick_base.png", g)

    def build_joystick_knob() -> None:
        uw = 38
        c = (uw - 1) / 2.0
        g = make_canvas(uw, uw, TRANSPARENT)
        out = hex_rgba("#070A10")
        rim_hi = hex_rgba("#647899")
        rim_mid = hex_rgba("#28344A")
        rim_lo = hex_rgba("#131A26")
        groove = hex_rgba("#090D16")
        gold_hi = hex_rgba("#FFE082")
        gold_mid = hex_rgba("#E59426")
        gold_lo = hex_rgba("#8C4B10")
        grip = hex_rgba("#1B2436")
        grip_hi = hex_rgba("#384866")

        for y in range(uw):
            dy = y - c
            for x in range(uw):
                dx = x - c
                d = math.hypot(dx, dy)
                if d > 18.4:
                    continue
                if d >= 17.2:
                    set_px(g, x, y, out)
                elif d >= 11.2:
                    ang = dx + dy
                    if dy < -4.0 and ang < 6.0:
                        set_px(g, x, y, rim_hi)
                    elif dy > 5.0 and ang > -4.0:
                        set_px(g, x, y, rim_lo)
                    else:
                        set_px(g, x, y, rim_mid)
                elif d >= 10.0:
                    set_px(g, x, y, groove)
                elif d >= 6.0:
                    if dy < -1.0:
                        set_px(g, x, y, gold_hi)
                    elif dy > 2.5:
                        set_px(g, x, y, gold_lo)
                    else:
                        set_px(g, x, y, gold_mid)
                elif d >= 4.8:
                    set_px(g, x, y, groove)
                else:
                    set_px(g, x, y, grip_hi if d < 2.2 and dy <= 0 else grip)

        write_png(BATTLE_DIR / "joystick_knob.png", g)

    def build_circle_ring(
        filename: str,
        uw: int,
        ring_hi: str,
        ring_mid: str,
        ring_lo: str,
        fill_hex: str,
        pressed: bool = False,
    ) -> None:
        c = (uw - 1) / 2.0
        r_max = uw * 0.5 - 0.6
        g = make_canvas(uw, uw, TRANSPARENT)
        out = hex_rgba("#070A10")
        bevel_hi = hex_rgba("#293752" if pressed else "#586D8F")
        bevel_mid = hex_rgba("#1D2638" if pressed else "#28344A")
        bevel_lo = hex_rgba("#0D121C" if pressed else "#131A26")
        groove = hex_rgba("#090D16")
        r_hi = hex_rgba(ring_mid if pressed else ring_hi)
        r_mid = hex_rgba(ring_lo if pressed else ring_mid)
        r_lo = hex_rgba(ring_lo)
        interior = hex_rgba(fill_hex)

        for y in range(uw):
            dy = y - c
            for x in range(uw):
                dx = x - c
                d = math.hypot(dx, dy)
                if d > r_max:
                    continue
                shift_dy = dy - (1.0 if pressed else 0.0)
                if d >= r_max - 1.2:
                    set_px(g, x, y, out)
                elif d >= r_max - 4.2:
                    ang = dx + shift_dy
                    if ang < -uw * 0.14:
                        set_px(g, x, y, bevel_hi)
                    elif ang > uw * 0.14:
                        set_px(g, x, y, bevel_lo)
                    else:
                        set_px(g, x, y, bevel_mid)
                elif d >= r_max - 5.2:
                    set_px(g, x, y, groove)
                elif d >= r_max - 7.3:
                    ang = dx + shift_dy
                    if ang < -uw * 0.10:
                        set_px(g, x, y, r_hi)
                    elif ang > uw * 0.12:
                        set_px(g, x, y, r_lo)
                    else:
                        set_px(g, x, y, r_mid)
                elif d >= r_max - 8.3:
                    set_px(g, x, y, groove)
                else:
                    set_px(g, x, y, interior)

        write_png(BATTLE_DIR / filename, g)

    def build_minimap_circle_bg() -> None:
        uw = 74  # 148x148 px
        c = (uw - 1) / 2.0
        r_outer = uw * 0.5 - 0.6
        g = make_canvas(uw, uw, TRANSPARENT)
        out = hex_rgba("#070A10CC")
        rim_hi = hex_rgba("#3B4D6BB8")
        rim_lo = hex_rgba("#1A2436B8")
        rim_mid = hex_rgba("#293752B8")
        interior = hex_rgba("#0B0F1894")

        for y in range(uw):
            dy = y - c
            for x in range(uw):
                dx = x - c
                d = math.hypot(dx, dy)
                if d > r_outer:
                    continue
                if d >= r_outer - 1.1:
                    set_px(g, x, y, out)
                elif d >= r_outer - 2.3:
                    ang = dx + dy
                    if ang < -12.0:
                        set_px(g, x, y, rim_hi)
                    elif ang > 12.0:
                        set_px(g, x, y, rim_lo)
                    else:
                        set_px(g, x, y, rim_mid)
                else:
                    set_px(g, x, y, interior)

        # Tiny cardinal compass ticks (North highlighted in warm gold, E/S/W in slate)
        north_tick = hex_rgba("#F8C662E0")
        card_tick = hex_rgba("#94A3B8CC")
        cx_i = round(c)
        for dy in (2, 3, 4):
            set_px(g, cx_i, dy, north_tick)
            set_px(g, cx_i + 1, dy, north_tick)
            set_px(g, cx_i, uw - 1 - dy, card_tick)
            set_px(g, cx_i + 1, uw - 1 - dy, card_tick)
        for dx in (2, 3, 4):
            set_px(g, dx, cx_i, card_tick)
            set_px(g, dx, cx_i + 1, card_tick)
            set_px(g, uw - 1 - dx, cx_i, card_tick)
            set_px(g, uw - 1 - dx, cx_i + 1, card_tick)

        write_png(BATTLE_DIR / "minimap_circle_bg.png", g)

    build_joystick_base()
    build_joystick_knob()
    build_minimap_circle_bg()

    # Primary action circular rings (66x66 upx = 132x132 px)
    build_circle_ring(
        "btn_circle_attack_normal.png", 66,
        "#FFE082", "#E59426", "#8C4B10", "#121928EB", pressed=False,
    )
    build_circle_ring(
        "btn_circle_attack_pressed.png", 66,
        "#FFE082", "#CC7E1B", "#733B0A", "#0D1320F2", pressed=True,
    )
    build_circle_ring(
        "btn_circle_pickup_normal.png", 66,
        "#A7F3D0", "#10B981", "#065F46", "#102022EB", pressed=False,
    )
    build_circle_ring(
        "btn_circle_pickup_pressed.png", 66,
        "#A7F3D0", "#059669", "#064E3B", "#0B181AF2", pressed=True,
    )
    build_circle_ring(
        "btn_circle_buy_normal.png", 66,
        "#FEF08A", "#FBBF24", "#B45309", "#1E1914EB", pressed=False,
    )
    build_circle_ring(
        "btn_circle_buy_pressed.png", 66,
        "#FEF08A", "#D97706", "#92400E", "#16120DF2", pressed=True,
    )

    # Skill circular rings (46x46 upx = 92x92 px)
    build_circle_ring(
        "btn_circle_skill_normal.png", 46,
        "#BAE6FD", "#38BDF8", "#0369A1", "#101B2CEB", pressed=False,
    )
    build_circle_ring(
        "btn_circle_skill_pressed.png", 46,
        "#BAE6FD", "#0284C7", "#075985", "#0B1422F2", pressed=True,
    )

    # Weapon switch circular rings (44x44 upx = 88x88 px)
    build_circle_ring(
        "btn_circle_switch_normal.png", 44,
        "#F1F5F9", "#94A3B8", "#475569", "#121928EB", pressed=False,
    )
    build_circle_ring(
        "btn_circle_switch_pressed.png", 44,
        "#CBD5E1", "#64748B", "#334155", "#0D1320F2", pressed=True,
    )

    # Transparent-background action emblems
    # 1. Crossed twin pixel swords + golden reticle spark (24x24 upx = 48x48 px)
    draw_centered_icon(
        BATTLE_DIR / "icon_action_attack.png",
        [
            "..KKKK............KKKK..",
            ".KWWWWK..........KWWWWK.",
            ".KWLLWWK........KWWLLWK.",
            "..KLLWWWK......KWWWLLK..",
            "...KLLWWWK....KWWWLLK...",
            "....KLLWWWK..KWWWLLK....",
            ".....KLLWWKKKKWWLLK.....",
            "......KLLWGGGGWLLK......",
            ".......KLWGYYGWLK.......",
            "......KKGGGYYGGGKK......",
            ".....KWWGGYYYYGGWWK.....",
            ".....KYYG.KKKK.GYYK.....",
            "....KGGK.KWWWWK.KGGK....",
            "...KGGK..KLLLLK..KGGK...",
            "..KGGK..KWWLLWWK..KGGK..",
            "..KKKK.KGGK..KGGK.KKKK..",
            "......KGGK....KGGK......",
            ".....KYYK......KYYK.....",
            ".....KKKK......KKKK.....",
        ],
        {
            "K": k,
            "W": hex_rgba("#FFFBEB"),
            "L": hex_rgba("#CBD5E1"),
            "G": hex_rgba("#F8C662"),
            "Y": hex_rgba("#E59426"),
        },
        canvas_uw=24,
        canvas_uh=24,
    )

    # 2. Emerald treasure chest / pickup spark (24x24 upx = 48x48 px)
    draw_centered_icon(
        BATTLE_DIR / "icon_action_pickup.png",
        [
            ".........KKKKKK.........",
            "........KWWWWWWK........",
            ".......KWWGGGGWWK.......",
            "........KKWWWWKK........",
            "...KKKKKKKKKKKKKKKKKK...",
            "..KWWWWGGGGGGGGGGWWWWK..",
            ".KWGGYYYYYYYYYYYYYYGGWK.",
            ".KGYKKKKKKKKKKKKKKKKYGK.",
            ".KGKKGGGGGGWWGGGGGGKKGK.",
            ".KGGGGGGGGWYYWGGGGGGGGK.",
            ".KGGGGGGGGWYYWGGGGGGGGK.",
            ".KTTTTTTTTKGGKTTTTTTTTK.",
            ".KTTTTTTTTTTTTTTDDDDDDK.",
            ".KTTTTGGGGTTTTTTDDDDDDK.",
            ".KTTTGGGGGGTTTTTDDDDDDK.",
            ".KDDDDDDDDDDDDDDDDDDDDK.",
            "..KKKKKKKKKKKKKKKKKKKK..",
        ],
        {
            "K": k,
            "W": hex_rgba("#ECFDF5"),
            "G": hex_rgba("#4ADE80"),
            "Y": hex_rgba("#FACC15"),
            "T": hex_rgba("#10B981"),
            "D": hex_rgba("#047857"),
        },
        canvas_uw=24,
        canvas_uh=24,
    )

    # 3. Gold coin + sparkle emblem for Shop Buy (24x24 upx = 48x48 px)
    draw_centered_icon(
        BATTLE_DIR / "icon_action_buy.png",
        [
            "...............KK.......",
            "..............KWWK......",
            ".....KKKKKKK.KWWWWK.....",
            "...KKWWWWYYYKKWWWWK.....",
            "..KWWYYYYYYYYKKWWK......",
            ".KWWYYSSSSSSYYK.KK......",
            "KWYYYSWWYYYYYYGK........",
            "KWYYYSWYYYYYYGGK........",
            "KWYYYSWYYYYYYGGK........",
            "KWYYYSWYYYYYYGGK........",
            "KWYYYSWYYYYYYGGK........",
            "KWYYYYSSSSSSGGGK........",
            ".KWYYYYYYYYGGGGK........",
            "..KWYYYYYYGGGGK.........",
            "...KKGGGGDDDDK..........",
            ".....KKKKKKKK...........",
        ],
        {
            "K": k,
            "W": hex_rgba("#FFFBEB"),
            "Y": hex_rgba("#FBBF24"),
            "G": hex_rgba("#D97706"),
            "S": hex_rgba("#92400E"),
            "D": hex_rgba("#78350F"),
        },
        canvas_uw=24,
        canvas_uh=24,
    )

    # 4. Arcane dash lightning-star skill emblem (18x18 upx = 36x36 px)
    draw_centered_icon(
        BATTLE_DIR / "icon_action_skill.png",
        [
            ".......KKKKK....",
            "......KWWWWWK...",
            ".....KWWLLLLK...",
            "....KWWLLLLK....",
            "...KWWLLLLKKKK..",
            "..KWWBBBBBBLLWK.",
            ".KWWBBBBBBBBWWK.",
            ".KKKKKKWBBBBBK..",
            "......KWWBBBK...",
            ".....KWWBBBK....",
            "....KWWBBBK.....",
            "...KWWDDDK......",
            "..KWWDDDK.......",
            ".KWWDDDK........",
            ".KDDDDK.........",
            "..KKKK..........",
        ],
        {
            "K": k,
            "W": hex_rgba("#E0F2FE"),
            "L": hex_rgba("#7DD3FC"),
            "B": hex_rgba("#38BDF8"),
            "D": hex_rgba("#0284C7"),
        },
        canvas_uw=18,
        canvas_uh=18,
    )

    # 5. Circular twin-arrow cycle swap emblem (18x18 upx = 36x36 px)
    draw_centered_icon(
        BATTLE_DIR / "icon_action_switch.png",
        [
            ".....KKKKKK.......",
            "...KKWWWWWWKK.....",
            "..KWWLLLLLLWWK.KK.",
            ".KWWKKKKKKLLWWKWWK",
            ".KWK.....KLLWWWWWK",
            "KWK.......KKWWWWWK",
            "KK.........KLLLLWK",
            "...........KKKKKK.",
            ".KKKKKK...........",
            "KLLLLWWK........KK",
            "KYYYYYLKK......KWK",
            "KYYYYLLK.....KKWWK",
            "KWWKKKKK..KKKWWLLK",
            ".KK..KWWWWWWLLLLK.",
            "......KKYYYYYYKK..",
            "........KKKKKK....",
        ],
        {
            "K": k,
            "W": hex_rgba("#F8FAFC"),
            "L": hex_rgba("#CBD5E1"),
            "Y": hex_rgba("#F8C662"),
        },
        canvas_uw=18,
        canvas_uh=18,
    )


def main() -> None:
    build_panel_stone()
    build_panel_card()
    build_recessed_panels()
    build_tactile_button(
        "btn_primary",
        normal_spec=("#FFE082", "#E59426", "#C47616", "#8C4B10"),
        hover_spec=("#FFF3B0", "#F5A638", "#D9861E", "#9E5614"),
        pressed_spec=("#F5C45E", "#CC7E1B", "#A86210", "#733B0A"),
    )
    build_tactile_button(
        "btn_secondary",
        normal_spec=("#516485", "#28344A", "#1E2738", "#131A26"),
        hover_spec=("#677EA6", "#33425E", "#263247", "#182130"),
        pressed_spec=("#435473", "#1E283A", "#171F2E", "#0F141F"),
    )
    build_tactile_button(
        "btn_danger",
        normal_spec=("#E86B72", "#A6343C", "#85252C", "#59161D"),
        hover_spec=("#F5878D", "#BD3E47", "#992D35", "#6B1B23"),
        pressed_spec=("#D15A61", "#8C2A31", "#701E24", "#471016"),
    )
    build_disabled_ghost_and_tabs()
    build_icons()
    build_weapon_icons()
    build_battle_controls()

    total = (
        len(list(THEME_DIR.glob("*.png")))
        + len(list(ICON_DIR.glob("*.png")))
        + len(list(WEAPON_DIR.glob("*.png")))
        + len(list(BATTLE_DIR.glob("*.png")))
    )
    print(f"Generated {total} pixel UI PNG assets in {THEME_DIR}, {ICON_DIR}, {WEAPON_DIR}, and {BATTLE_DIR}")


if __name__ == "__main__":
    main()
