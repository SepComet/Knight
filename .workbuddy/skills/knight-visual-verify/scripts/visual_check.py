#!/usr/bin/env python3
"""对一个 visual-verify run 目录做自动体检并生成报告。

输出：
  <run_dir>/report.md       —— 每步截图的指标表 + 异常标记
  <run_dir>/contact_sheet.png —— 全部截图缩略图拼板（每格带 step/label/标记），便于一次看完

需要 Pillow。本机用装了 Pillow 的解释器：
  C:\\Users\\September\\AppData\\Local\\Python\\pythoncore-3.10-64\\python.exe

用法：
  python visual_check.py --run-dir .tmp/visual-verify/run_20261226-204000
  python visual_check.py --run-dir <dir> --skip-sheet
"""
import argparse
import json
import sys
from pathlib import Path

try:
    from PIL import Image, ImageDraw, ImageFont
except ImportError:
    print("需要 Pillow：请用 C:\\Users\\September\\AppData\\Local\\Python\\pythoncore-3.10-64\\python.exe 运行", file=sys.stderr)
    raise SystemExit(2)

THUMB_W = 384
FLAG_CODES = {"黑屏": "BLACK", "近似纯色": "FLAT", "与上一帧几乎相同": "SAME", "截图缺失": "MISSING"}


def load_manifest(run_dir: Path):
    manifest = run_dir / "manifest.jsonl"
    items = []
    if manifest.exists():
        for line in manifest.read_text(encoding="utf-8").splitlines():
            line = line.strip()
            if not line:
                continue
            try:
                items.append(json.loads(line))
            except json.JSONDecodeError:
                continue
    if items:
        return items
    # 没有 manifest 时，按 shots/ 文件名回退
    shots = sorted((run_dir / "shots").glob("*.png"))
    return [{"step": i + 1, "label": p.stem, "shot": f"shots/{p.name}", "action": "", "note": ""} for i, p in enumerate(shots)]


def gray_small(img: Image.Image, size=(192, 108)) -> Image.Image:
    return img.convert("L").resize(size)


def analyze(img: Image.Image, prev_gray: Image.Image | None):
    w, h = img.size
    gray = gray_small(img)
    px = list(gray.tobytes())
    total = max(1, len(px))
    dark = sum(1 for v in px if v < 8) / total
    mean = sum(px) / total

    rgb = img.convert("RGB").resize((128, 72))
    unique_colors = len(rgb.getcolors(maxcolors=1 << 20) or [])

    diff = None
    if prev_gray is not None:
        prev_px = list(prev_gray.tobytes())
        cur_px = px
        diff = sum(abs(a - b) for a, b in zip(prev_px, cur_px)) / total

    flags = []
    if mean < 6 or dark > 0.98:
        flags.append("黑屏")
    if unique_colors <= 4:
        flags.append("近似纯色")
    if diff is not None and diff < 0.2:
        flags.append("与上一帧几乎相同")
    return {
        "width": w,
        "height": h,
        "mean_luma": round(mean, 1),
        "dark_ratio": round(dark, 3),
        "unique_colors": unique_colors,
        "diff_prev": None if diff is None else round(diff, 2),
        "flags": flags,
    }


def make_sheet(run_dir: Path, records, out_path: Path, cols: int = 3):
    if not records:
        return None
    cell_w, cell_h = THUMB_W, int(THUMB_W * 9 / 16) + 28
    rows = (len(records) + cols - 1) // cols
    sheet = Image.new("RGB", (cols * cell_w, rows * cell_h), (24, 24, 28))
    draw = ImageDraw.Draw(sheet)
    try:
        font = ImageFont.truetype("arial.ttf", 14)
    except Exception:
        font = ImageFont.load_default()

    for idx, rec in enumerate(records):
        cx, cy = (idx % cols) * cell_w, (idx // cols) * cell_h
        shot = run_dir / rec["shot"]
        try:
            img = Image.open(shot).convert("RGB")
            img = img.resize((cell_w, int(cell_w * 9 / 16)))
            sheet.paste(img, (cx, cy))
        except Exception:
            draw.rectangle([cx, cy, cx + cell_w, cy + cell_h - 28], fill=(80, 20, 20))
        flags = ",".join(FLAG_CODES.get(fl, fl) for fl in (rec.get("flags") or []))
        caption = f"#{rec['step']} {rec.get('label', '')}"
        if flags:
            caption += f"  [!{flags}]"
        draw.text((cx + 6, cy + cell_h - 24), caption[:52], fill=(255, 220, 120) if flags else (220, 220, 220), font=font)

    sheet.save(out_path)
    return out_path


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--run-dir", required=True)
    ap.add_argument("--skip-sheet", action="store_true")
    ap.add_argument("--cols", type=int, default=3)
    args = ap.parse_args()

    run_dir = Path(args.run_dir)
    if not run_dir.is_absolute():
        run_dir = (Path.cwd() / run_dir).resolve()
    if not run_dir.is_dir():
        print(f"run 目录不存在: {run_dir}", file=sys.stderr)
        return 2

    raw = load_manifest(run_dir)
    records = []
    prev_gray = None
    for item in raw:
        shot = run_dir / item["shot"]
        if not shot.exists():
            records.append({**item, "missing": True, "flags": ["截图缺失"]})
            continue
        with Image.open(shot) as img:
            stats = analyze(img, prev_gray)
            prev_gray = gray_small(img)
        records.append({**item, **stats})

    # report.md
    lines = ["# 视觉体检报告", "", f"- run: `{run_dir}`", f"- 步数: {len(records)}", ""]
    lines += ["| # | label | 尺寸 | 平均亮度 | 黑像素占比 | 颜色数 | 与上帧diff | 标记 | 动作/备注 |", "| --- | --- | --- | --- | --- | --- | --- | --- | --- |"]
    flagged = 0
    for r in records:
        flags = r.get("flags") or []
        if flags:
            flagged += 1
        lines.append(
            "| {step} | {label} | {wh} | {luma} | {dark} | {colors} | {diff} | {flags} | {note} |".format(
                step=r.get("step", ""),
                label=r.get("label", ""),
                wh=f"{r.get('width', '?')}x{r.get('height', '?')}",
                luma=r.get("mean_luma", "-"),
                dark=r.get("dark_ratio", "-"),
                colors=r.get("unique_colors", "-"),
                diff=r.get("diff_prev", "-"),
                flags=", ".join(flags) if flags else "",
                note=(r.get("action") or r.get("note") or "").replace("|", "/"),
            )
        )
    lines += ["", f"- 有标记的步骤: {flagged}/{len(records)}"]
    (run_dir / "report.md").write_text("\n".join(lines), encoding="utf-8")

    sheet_path = None
    if not args.skip_sheet:
        sheet_path = make_sheet(run_dir, records, run_dir / "contact_sheet.png", cols=args.cols)

    summary = {
        "ok": True,
        "steps": len(records),
        "flagged": [{"step": r.get("step"), "label": r.get("label"), "flags": r.get("flags")} for r in records if r.get("flags")],
        "report": str(run_dir / "report.md"),
        "contact_sheet": str(sheet_path) if sheet_path else None,
    }
    print(json.dumps(summary, ensure_ascii=False, indent=2))
    return 0


if __name__ == "__main__":
    sys.exit(main())
