#!/usr/bin/env python3
"""响应式插图生成：为各 cover.webp 生成 480w / 960w 两档 webp。

源图：
    web/public/illustrations/NN/cover.webp        （15 张，941×1672）

输出（与源图同目录）：
    cover-480.webp / cover-960.webp

规格：保持宽高比，webp quality=82、method=6；story-*.webp 不处理。
不删除源图；脚本幂等，可重复执行。

用法：
    python scripts/gen_responsive_images.py
"""

from __future__ import annotations

from pathlib import Path

from PIL import Image

ROOT = Path(__file__).resolve().parents[1]
ILLUSTRATIONS = ROOT / "web" / "public" / "illustrations"

WIDTHS = (480, 960)
QUALITY = 82
METHOD = 6


# 卡背单独一档：它在今天页是 LCP 候选元素，源图 96 KB 太重。
# 显示宽度约 264 CSS px（DPR2 → 528 设备像素），640w 足够且只有 ~15 KB。
CARD_BACK_WIDTHS = (640,)


def sources() -> list[Path]:
    """只取真正的源图，避免把生成物再当输入。"""
    return sorted(ILLUSTRATIONS.glob("*/cover.webp"))


def render(src: Path, width: int) -> tuple[Path, int, int, int]:
    """生成单张响应式图片，返回（路径、宽、高、字节数）。"""
    dst = src.with_name(f"{src.stem}-{width}.webp")
    with Image.open(src) as image:
        image = image.convert("RGB")
        height = round(image.height * width / image.width)
        resized = image.resize((width, height), Image.Resampling.LANCZOS)
        resized.save(dst, "WEBP", quality=QUALITY, method=METHOD)
    return dst, width, height, dst.stat().st_size


def kb(size: int) -> str:
    return f"{size / 1024:.1f} KB"


def human(path: Path) -> str:
    return path.relative_to(ROOT).as_posix()


def main() -> int:
    items = sources()
    if not items:
        raise SystemExit(f"未找到源图：{ILLUSTRATIONS}")

    rows: list[tuple[str, str, int, int]] = []  # 文件名、尺寸、体积、源图体积
    total_before = 0
    total_after = 0
    upscaled: list[str] = []

    card_back = ILLUSTRATIONS / "card-back.webp"
    if card_back.exists():
        for width in CARD_BACK_WIDTHS:
            dst, out_w, out_h, size = render(card_back, width)
            total_after += size
            rows.append((human(dst), f"{out_w}×{out_h}", size, card_back.stat().st_size))

    for src in items:
        before = src.stat().st_size
        total_before += before
        for width in WIDTHS:
            with Image.open(src) as probe:
                if probe.width < width:
                    upscaled.append(f"{human(src)} → {width}w（源宽 {probe.width}）")
            dst, out_w, out_h, size = render(src, width)
            total_after += size
            rows.append((human(dst), f"{out_w}×{out_h}", size, before))

    print(f"处理源图 {len(items)} 张，生成 {len(rows)} 个文件\n")
    print(f"{'输出文件':<46}{'尺寸':>12}{'体积':>10}")
    for name, dims, size, _ in rows:
        print(f"{name:<46}{dims:>12}{kb(size):>10}")

    per_tier = {width: sum(size for name, _, size, _ in rows if f"-{width}.webp" in name) for width in WIDTHS}
    print(f"\n480w 档合计 {kb(per_tier[480])}，960w 档合计 {kb(per_tier[960])}")
    print(f"新增图片体积合计 {kb(total_after)}（{len(rows)} 个文件）")
    print(f"源图体积合计 {kb(total_before)}，生成物为源图体积的 {total_after / total_before * 100:.0f}%")
    if upscaled:
        print("\n注意：以下源图宽度小于目标档位，按规范向上采样：")
        for line in upscaled:
            print(f"  - {line}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
