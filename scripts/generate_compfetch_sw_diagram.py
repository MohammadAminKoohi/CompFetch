#!/usr/bin/env python3
"""Generate an icon-driven Excalidraw v2 architecture board and 2x PNG preview
for CompFetch-SW (Multi-GPU Adaptive Software Compression, Feedback Prefetching
& Compressed HBM Retention), with strict automated geometry verification."""

from __future__ import annotations

import json
import math
import subprocess
import sys
from pathlib import Path
from typing import Any
from xml.sax.saxutils import escape

ROOT = Path(__file__).resolve().parent.parent
OUT_EXCALIDRAW = ROOT / "compfetch_sw_architecture.excalidraw.json"
OUT_SVG = Path("/tmp/compfetch_sw_architecture.svg")
OUT_PNG = ROOT / "compfetch_sw_architecture.png"

BG = "#fbf8f3"
CONTAINER_BG = "#f5f1e8"
TEXT_DARK = "#1e293b"
TEXT_MUTED = "#475569"
TEXT_SUB = "#64748b"
MAROON = "#881337"
HW_STROKE = "#9f1239"
HW_FILL = "#ffe4e6"
SW_STROKE = "#1d4ed8"
SW_FILL = "#dbeafe"
MEM_STROKE = "#0f766e"
MEM_FILL = "#ccfbf1"
CTRL_STROKE = "#6d28d9"
WIRE_DARK = "#334155"


class SceneBuilder:
    def __init__(self, width: int, height: int) -> None:
        self.width = width
        self.height = height
        self.elements: list[dict[str, Any]] = []
        self._id_counter = 1
        self.icon_bboxes: dict[str, tuple[float, float, float, float]] = {}
        self.icon_anchors: dict[str, tuple[float, float, float, float]] = {}
        self.arrow_routes: list[dict[str, Any]] = []
        self.label_bboxes: list[tuple[str, tuple[float, float, float, float]]] = []
        self.reserved_bboxes: list[tuple[str, tuple[float, float, float, float]]] = []

    def next_id(self, prefix: str = "el") -> str:
        val = f"{prefix}_{self._id_counter}"
        self._id_counter += 1
        return val

    def _base(
        self,
        el_type: str,
        x: float,
        y: float,
        w: float,
        h: float,
        stroke: str = TEXT_DARK,
        bg: str = "transparent",
        stroke_width: float = 2,
        stroke_style: str = "solid",
        fill_style: str = "solid",
        roundness: dict[str, Any] | None = None,
        group_ids: list[str] | None = None,
        bound_elements: list[dict[str, str]] | None = None,
        opacity: int = 100,
    ) -> dict[str, Any]:
        return {
            "id": self.next_id(el_type),
            "type": el_type,
            "x": round(x, 2),
            "y": round(y, 2),
            "width": round(w, 2),
            "height": round(h, 2),
            "angle": 0,
            "strokeColor": stroke,
            "backgroundColor": bg,
            "fillStyle": fill_style,
            "strokeWidth": stroke_width,
            "strokeStyle": stroke_style,
            "roughness": 0,
            "opacity": opacity,
            "groupIds": list(group_ids or []),
            "frameId": None,
            "roundness": roundness,
            "seed": (self._id_counter * 977) % 100000,
            "version": 1,
            "versionNonce": (self._id_counter * 131) % 100000,
            "isDeleted": False,
            "boundElements": list(bound_elements or []),
            "updated": 1,
            "link": None,
            "locked": False,
        }

    def rect(self, x: float, y: float, w: float, h: float, **kw: Any) -> dict[str, Any]:
        el = self._base("rectangle", x, y, w, h, **kw)
        self.elements.append(el)
        return el

    def ellipse(self, x: float, y: float, w: float, h: float, **kw: Any) -> dict[str, Any]:
        el = self._base("ellipse", x, y, w, h, **kw)
        self.elements.append(el)
        return el

    def line(
        self,
        points: list[tuple[float, float]],
        closed: bool = False,
        **kw: Any,
    ) -> dict[str, Any]:
        xs = [p[0] for p in points]
        ys = [p[1] for p in points]
        x0, y0 = min(xs), min(ys)
        w = max(xs) - x0
        h = max(ys) - y0
        rel_pts = [[round(px - x0, 2), round(py - y0, 2)] for px, py in points]
        el = self._base("line", x0, y0, w, h, **kw)
        el["points"] = rel_pts
        el["lastCommittedPoint"] = None
        el["startBinding"] = None
        el["endBinding"] = None
        el["startArrowhead"] = None
        el["endArrowhead"] = None
        if closed and len(rel_pts) >= 3 and rel_pts[0] != rel_pts[-1]:
            rel_pts.append(rel_pts[0])
        self.elements.append(el)
        return el

    def text(
        self,
        x: float,
        y: float,
        content: str,
        font_size: int = 14,
        color: str = TEXT_DARK,
        align: str = "left",
        bold: bool = False,
        group_ids: list[str] | None = None,
        width_override: float | None = None,
    ) -> dict[str, Any]:
        lines = content.splitlines() or [""]
        max_len = max(len(ln) for ln in lines)
        est_w = width_override if width_override is not None else max(20.0, max_len * font_size * (0.58 if bold else 0.54))
        est_h = len(lines) * font_size * 1.25
        el = self._base(
            "text",
            x,
            y,
            est_w,
            est_h,
            stroke=color,
            bg="transparent",
            stroke_width=1,
            group_ids=group_ids,
        )
        el["text"] = content
        el["fontSize"] = font_size
        el["fontFamily"] = 2
        el["textAlign"] = align
        el["verticalAlign"] = "top"
        el["baseline"] = int(font_size * 0.9)
        el["containerId"] = None
        el["originalText"] = content
        el["lineHeight"] = 1.25
        el["_bold"] = bold  # stripped before Excalidraw JSON export, used by SVG renderer
        self.elements.append(el)
        return el

    def add_container(self, x: float, y: float, w: float, h: float, title: str, subtitle: str) -> None:
        self.rect(
            x,
            y,
            w,
            h,
            stroke="#94a3b8",
            bg=CONTAINER_BG,
            stroke_width=2,
            stroke_style="dashed",
            roundness={"type": 3},
        )
        self.text(x + 22, y + 14, title, font_size=18, color=MAROON, bold=True)
        self.text(x + 22, y + 40, subtitle, font_size=12, color=TEXT_MUTED)
        self.reserved_bboxes.append((title, (x + 16, y + 10, x + 560, y + 60)))

    def register_icon(
        self,
        key: str,
        anchor_rect: dict[str, Any],
        full_bbox: tuple[float, float, float, float],
    ) -> None:
        self.icon_bboxes[key] = full_bbox
        self.icon_anchors[key] = (
            anchor_rect["x"],
            anchor_rect["y"],
            anchor_rect["x"] + anchor_rect["width"],
            anchor_rect["y"] + anchor_rect["height"],
        )
        self._anchor_ids = getattr(self, "_anchor_ids", {})
        self._anchor_ids[key] = anchor_rect["id"]
        self._anchor_els = getattr(self, "_anchor_els", {})
        self._anchor_els[key] = anchor_rect

    def add_arrow(
        self,
        name: str,
        src_key: str,
        dst_key: str,
        waypoints: list[tuple[float, float]],
        stroke: str = WIRE_DARK,
        stroke_width: float = 2.5,
        stroke_style: str = "solid",
        bidirectional: bool = False,
        label: str | None = None,
        label_pos: tuple[float, float] | None = None,
    ) -> None:
        xs = [p[0] for p in waypoints]
        ys = [p[1] for p in waypoints]
        x0, y0 = min(xs), min(ys)
        w = max(xs) - x0
        h = max(ys) - y0
        rel_pts = [[round(px - x0, 2), round(py - y0, 2)] for px, py in waypoints]
        el = self._base(
            "arrow",
            x0,
            y0,
            w,
            h,
            stroke=stroke,
            stroke_width=stroke_width,
            stroke_style=stroke_style,
            roundness={"type": 2},
        )
        src_id = self._anchor_ids[src_key]
        dst_id = self._anchor_ids[dst_key]
        el["points"] = rel_pts
        el["lastCommittedPoint"] = None
        el["startBinding"] = {"elementId": src_id, "focus": 0, "gap": 4}
        el["endBinding"] = {"elementId": dst_id, "focus": 0, "gap": 4}
        el["startArrowhead"] = "arrow" if bidirectional else None
        el["endArrowhead"] = "arrow"
        self.elements.append(el)
        self._anchor_els[src_key]["boundElements"].append({"id": el["id"], "type": "arrow"})
        self._anchor_els[dst_key]["boundElements"].append({"id": el["id"], "type": "arrow"})
        self.arrow_routes.append({"name": name, "src": src_key, "dst": dst_key, "pts": waypoints})

        if label and label_pos:
            lx, ly = label_pos
            lines = label.splitlines()
            max_len = max(len(ln) for ln in lines)
            pw = max_len * 6.9 + 18
            ph = len(lines) * 16 + 10
            pill_bg = BG if (850 <= lx <= 1130 or ly < 120 or ly > 1135) else CONTAINER_BG
            self.rect(
                lx - pw / 2,
                ly - ph / 2,
                pw,
                ph,
                stroke="transparent",
                bg=pill_bg,
                stroke_width=0,
                roundness={"type": 3},
            )
            self.text(
                lx - pw / 2 + 8,
                ly - ph / 2 + 5,
                label,
                font_size=12,
                color=stroke if stroke != WIRE_DARK else TEXT_DARK,
                align="center",
                bold=True,
                width_override=pw - 16,
            )
            self.label_bboxes.append((name, (lx - pw / 2, ly - ph / 2, lx + pw / 2, ly + ph / 2)))


# ---------------------------------------------------------------------------
# Multi-Primitive Grouped Vector Icons (6-20 primitives per component)
# ---------------------------------------------------------------------------

def draw_hbm_stack(sb: SceneBuilder, key: str, cx: float, cy: float, title: str, subtitle: str) -> None:
    gid = sb.next_id("grp")
    g = [gid]
    x, y = cx - 72, cy - 58
    anchor = sb.rect(x - 10, y - 6, 164, 126, stroke="transparent", bg="transparent", stroke_width=0, group_ids=g)
    # 3 stacked 3D HBM silicon dies (ellipse + body + lower rim)
    for tier in range(3):
        ty = y + 66 - tier * 26
        sb.rect(x + 12, ty, 120, 26, stroke=MEM_STROKE, bg=MEM_FILL, stroke_width=2, group_ids=g)
        sb.ellipse(x + 12, ty + 16, 120, 20, stroke=MEM_STROKE, bg=MEM_FILL, stroke_width=2, group_ids=g)
        sb.ellipse(x + 12, ty - 10, 120, 20, stroke=MEM_STROKE, bg="#99f6e4", stroke_width=2, group_ids=g)
        sb.ellipse(x + 114, ty + 6, 6, 6, stroke=MEM_STROKE, bg="#10b981", stroke_width=1, group_ids=g)
    # TSV vertical micro-bump lines
    for dx in (42, 72, 102):
        sb.line([(x + dx, y + 18), (x + dx, y + 96)], stroke=MEM_STROKE, stroke_width=1.5, stroke_style="dashed", group_ids=g)
    sb.text(cx - 105, cy + 72, title, font_size=16, color=TEXT_DARK, align="center", bold=True, width_override=210, group_ids=g)
    sb.text(cx - 110, cy + 94, subtitle, font_size=12, color=TEXT_SUB, align="center", width_override=220, group_ids=g)
    sb.register_icon(key, anchor, (cx - 115, cy - 66, cx + 115, cy + 128))


def draw_4simd_chip(sb: SceneBuilder, key: str, cx: float, cy: float, title: str, subtitle: str, badge: str) -> None:
    gid = sb.next_id("grp")
    g = [gid]
    x, y = cx - 64, cy - 58
    anchor = sb.rect(x - 16, y - 10, 160, 134, stroke="transparent", bg="transparent", stroke_width=0, group_ids=g)
    # 4-side IC package pins
    for i in range(4):
        off = 22 + i * 26
        sb.line([(x + off, y - 10), (x + off, y)], stroke=SW_STROKE, stroke_width=2, group_ids=g)
        sb.line([(x + off, y + 112), (x + off, y + 122)], stroke=SW_STROKE, stroke_width=2, group_ids=g)
        sb.line([(x - 10, y + off - 4), (x, y + off - 4)], stroke=SW_STROKE, stroke_width=2, group_ids=g)
        sb.line([(x + 128, y + off - 4), (x + 138, y + off - 4)], stroke=SW_STROKE, stroke_width=2, group_ids=g)
    # Package outer frame
    sb.rect(x, y, 128, 112, stroke=SW_STROKE, bg=SW_FILL, stroke_width=2.5, roundness={"type": 3}, group_ids=g)
    # 2x2 internal 4-SIMD core grid
    for r in range(2):
        for c in range(2):
            sx = x + 12 + c * 54
            sy = y + 12 + r * 40
            sb.rect(sx, sy, 48, 32, stroke=SW_STROKE, bg="#bfdbfe", stroke_width=1.5, roundness={"type": 3}, group_ids=g)
            sb.ellipse(sx + 36, sy + 6, 6, 6, stroke=SW_STROKE, bg="#22c55e", stroke_width=1, group_ids=g)
    sb.text(x + 10, y + 92, badge, font_size=11, color=SW_STROKE, align="center", bold=True, width_override=108, group_ids=g)
    sb.text(cx - 115, cy + 72, title, font_size=16, color=TEXT_DARK, align="center", bold=True, width_override=230, group_ids=g)
    sb.text(cx - 120, cy + 94, subtitle, font_size=12, color=TEXT_SUB, align="center", width_override=240, group_ids=g)
    sb.register_icon(key, anchor, (cx - 122, cy - 70, cx + 122, cy + 128))


def draw_sdma_controller(sb: SceneBuilder, key: str, cx: float, cy: float, title: str, subtitle: str) -> None:
    gid = sb.next_id("grp")
    g = [gid]
    x, y = cx - 70, cy - 56
    anchor = sb.rect(x - 14, y - 8, 168, 128, stroke="transparent", bg="transparent", stroke_width=0, group_ids=g)
    # Top/bottom pins
    for i in range(5):
        px = x + 16 + i * 26
        sb.line([(px, y - 8), (px, y)], stroke=HW_STROKE, stroke_width=2, group_ids=g)
        sb.line([(px, y + 108), (px, y + 116)], stroke=HW_STROKE, stroke_width=2, group_ids=g)
    sb.rect(x, y, 140, 108, stroke=HW_STROKE, bg=HW_FILL, stroke_width=2.5, roundness={"type": 3}, group_ids=g)
    # Dual-queue priority mux glyph
    sb.rect(x + 12, y + 14, 54, 24, stroke=HW_STROKE, bg="#fecdd3", stroke_width=1.5, roundness={"type": 3}, group_ids=g)
    sb.rect(x + 12, y + 44, 54, 24, stroke=HW_STROKE, bg="#fff1f2", stroke_width=1.5, stroke_style="dashed", roundness={"type": 3}, group_ids=g)
    sb.line([(x + 74, y + 26), (x + 122, y + 41), (x + 74, y + 56)], closed=True, stroke=HW_STROKE, bg="#fda4af", stroke_width=1.5, group_ids=g)
    # Tiny SRAM badge inside HW controller
    sb.rect(x + 14, y + 76, 112, 22, stroke=HW_STROKE, bg="#ffffff", stroke_width=1.5, roundness={"type": 3}, group_ids=g)
    sb.text(x + 18, y + 79, "33.1 KB SRAM", font_size=11, color=HW_STROKE, align="center", bold=True, width_override=104, group_ids=g)
    sb.text(cx - 115, cy + 72, title, font_size=16, color=TEXT_DARK, align="center", bold=True, width_override=230, group_ids=g)
    sb.text(cx - 120, cy + 94, subtitle, font_size=12, color=TEXT_SUB, align="center", width_override=240, group_ids=g)
    sb.register_icon(key, anchor, (cx - 122, cy - 68, cx + 122, cy + 128))


def draw_spsc_rings(sb: SceneBuilder, key: str, cx: float, cy: float, title: str, subtitle: str, dual: bool = False) -> None:
    gid = sb.next_id("grp")
    g = [gid]
    x, y = cx - 78, cy - 52
    anchor = sb.rect(x - 8, y - 8, 172, 120, stroke="transparent", bg="transparent", stroke_width=0, group_ids=g)
    count = 2 if dual else 1
    for r in range(count):
        ry = y + (r * 52 if dual else 26)
        sb.rect(x + 8, ry, 140, 36, stroke=MEM_STROKE, bg=MEM_FILL, stroke_width=2, group_ids=g)
        sb.ellipse(x, ry, 16, 36, stroke=MEM_STROKE, bg="#99f6e4", stroke_width=2, group_ids=g)
        sb.ellipse(x + 140, ry, 16, 36, stroke=MEM_STROKE, bg="#99f6e4", stroke_width=2, group_ids=g)
        for seg in range(1, 4):
            sb.line([(x + 12 + seg * 34, ry + 2), (x + 12 + seg * 34, ry + 34)], stroke=MEM_STROKE, stroke_width=1.5, group_ids=g)
        sb.ellipse(x + 124, ry + 14, 7, 7, stroke=MEM_STROKE, bg="#10b981", stroke_width=1, group_ids=g)
    if not dual:
        sb.rect(x + 22, y + 72, 112, 22, stroke=MEM_STROKE, bg="#f0fdfa", stroke_width=1.5, roundness={"type": 3}, group_ids=g)
        sb.text(x + 26, y + 75, "a.encoded + 0xe000", font_size=11, color=MEM_STROKE, align="center", bold=True, width_override=104, group_ids=g)
    sb.text(cx - 115, cy + 72, title, font_size=16, color=TEXT_DARK, align="center", bold=True, width_override=230, group_ids=g)
    sb.text(cx - 120, cy + 94, subtitle, font_size=12, color=TEXT_SUB, align="center", width_override=240, group_ids=g)
    sb.register_icon(key, anchor, (cx - 122, cy - 64, cx + 122, cy + 128))


def draw_compressed_pool(sb: SceneBuilder, key: str, cx: float, cy: float, title: str, subtitle: str) -> None:
    gid = sb.next_id("grp")
    g = [gid]
    x, y = cx - 78, cy - 56
    anchor = sb.rect(x - 8, y - 6, 172, 124, stroke="transparent", bg="transparent", stroke_width=0, group_ids=g)
    # 2x3 4KiB-extent storage grid inside HBM backing frame
    sb.rect(x, y + 8, 156, 98, stroke=MEM_STROKE, bg=MEM_FILL, stroke_width=2.5, roundness={"type": 3}, group_ids=g)
    sb.ellipse(x, y - 4, 156, 22, stroke=MEM_STROKE, bg="#99f6e4", stroke_width=2, group_ids=g)
    for r in range(2):
        for c in range(3):
            ex = x + 12 + c * 36
            ey = y + 26 + r * 32
            fill = "#5eead4" if (r * 3 + c) < 4 else "#f0fdfa"
            sb.rect(ex, ey, 30, 24, stroke=MEM_STROKE, bg=fill, stroke_width=1.5, roundness={"type": 3}, group_ids=g)
    # CLOCK replacement glyph on right side
    sb.ellipse(x + 118, y + 36, 30, 30, stroke=MEM_STROKE, bg="#ffffff", stroke_width=2, group_ids=g)
    sb.line([(x + 133, y + 51), (x + 133, y + 40)], stroke=MAROON, stroke_width=2, group_ids=g)
    sb.line([(x + 133, y + 51), (x + 142, y + 55)], stroke=MAROON, stroke_width=2, group_ids=g)
    sb.text(cx - 115, cy + 72, title, font_size=16, color=TEXT_DARK, align="center", bold=True, width_override=230, group_ids=g)
    sb.text(cx - 120, cy + 94, subtitle, font_size=12, color=TEXT_SUB, align="center", width_override=240, group_ids=g)
    sb.register_icon(key, anchor, (cx - 122, cy - 66, cx + 122, cy + 128))


def draw_consumer_prefetch(sb: SceneBuilder, key: str, cx: float, cy: float, title: str, subtitle: str) -> None:
    gid = sb.next_id("grp")
    g = [gid]
    x, y = cx - 74, cy - 58
    anchor = sb.rect(x - 10, y - 8, 168, 130, stroke="transparent", bg="transparent", stroke_width=0, group_ids=g)
    sb.rect(x, y, 148, 112, stroke=SW_STROKE, bg=SW_FILL, stroke_width=2.5, roundness={"type": 3}, group_ids=g)
    # 64-lane ballot / lookup bars
    for i in range(4):
        sb.rect(x + 12 + i * 20, y + 16, 14, 34, stroke=SW_STROKE, bg="#93c5fd", stroke_width=1.5, roundness={"type": 3}, group_ids=g)
    # s_memtime clock dial
    sb.ellipse(x + 102, y + 14, 34, 34, stroke=CTRL_STROKE, bg="#f5f3ff", stroke_width=2, group_ids=g)
    sb.line([(x + 119, y + 31), (x + 119, y + 20)], stroke=CTRL_STROKE, stroke_width=2, group_ids=g)
    sb.line([(x + 119, y + 31), (x + 128, y + 35)], stroke=CTRL_STROKE, stroke_width=2, group_ids=g)
    # 2-way stride predictor waveform badge
    sb.rect(x + 12, y + 60, 124, 38, stroke=CTRL_STROKE, bg="#ffffff", stroke_width=1.5, roundness={"type": 3}, group_ids=g)
    sb.line([(x + 22, y + 84), (x + 44, y + 70), (x + 68, y + 84), (x + 92, y + 70), (x + 122, y + 70)], stroke=CTRL_STROKE, stroke_width=2, group_ids=g)
    sb.text(cx - 115, cy + 72, title, font_size=16, color=TEXT_DARK, align="center", bold=True, width_override=230, group_ids=g)
    sb.text(cx - 120, cy + 94, subtitle, font_size=12, color=TEXT_SUB, align="center", width_override=240, group_ids=g)
    sb.register_icon(key, anchor, (cx - 122, cy - 68, cx + 122, cy + 128))


def draw_frames_corun(sb: SceneBuilder, key: str, cx: float, cy: float, title: str, subtitle: str) -> None:
    gid = sb.next_id("grp")
    g = [gid]
    x, y = cx - 74, cy - 56
    anchor = sb.rect(x - 8, y - 6, 164, 124, stroke="transparent", bg="transparent", stroke_width=0, group_ids=g)
    # Left half: Active uncompressed 64 KiB frame table
    sb.rect(x, y, 72, 108, stroke=MEM_STROKE, bg=MEM_FILL, stroke_width=2, roundness={"type": 3}, group_ids=g)
    for row in range(4):
        sb.rect(x + 8, y + 10 + row * 24, 56, 16, stroke=MEM_STROKE, bg="#99f6e4", stroke_width=1.5, roundness={"type": 3}, group_ids=g)
    # Right half: Co-running foreground compute/stream wave blades
    sb.rect(x + 82, y, 66, 108, stroke=SW_STROKE, bg=SW_FILL, stroke_width=2, roundness={"type": 3}, group_ids=g)
    for row in range(3):
        sb.rect(x + 90, y + 12 + row * 30, 50, 20, stroke=SW_STROKE, bg="#bfdbfe", stroke_width=1.5, roundness={"type": 3}, group_ids=g)
        sb.ellipse(x + 128, y + 18 + row * 30, 6, 6, stroke=SW_STROKE, bg="#f59e0b", stroke_width=1, group_ids=g)
    sb.text(cx - 115, cy + 72, title, font_size=16, color=TEXT_DARK, align="center", bold=True, width_override=230, group_ids=g)
    sb.text(cx - 120, cy + 94, subtitle, font_size=12, color=TEXT_SUB, align="center", width_override=240, group_ids=g)
    sb.register_icon(key, anchor, (cx - 122, cy - 66, cx + 122, cy + 128))


# ---------------------------------------------------------------------------
# Automated Geometry Verification (4 Mandatory Checks)
# ---------------------------------------------------------------------------

def _bbox_overlap(a: tuple[float, float, float, float], b: tuple[float, float, float, float], pad: float = 0.0) -> bool:
    return not (a[2] + pad <= b[0] or b[2] + pad <= a[0] or a[3] + pad <= b[1] or b[3] + pad <= a[1])


def _ccw(ax: float, ay: float, bx: float, by: float, cx: float, cy: float) -> float:
    return (bx - ax) * (cy - ay) - (by - ay) * (cx - ax)


def _segments_intersect(
    p1: tuple[float, float], p2: tuple[float, float], p3: tuple[float, float], p4: tuple[float, float]
) -> bool:
    # Check bounding boxes first
    if max(p1[0], p2[0]) < min(p3[0], p4[0]) or max(p3[0], p4[0]) < min(p1[0], p2[0]):
        return False
    if max(p1[1], p2[1]) < min(p3[1], p4[1]) or max(p3[1], p4[1]) < min(p1[1], p2[1]):
        return False
    d1 = _ccw(p3[0], p3[1], p4[0], p4[1], p1[0], p1[1])
    d2 = _ccw(p3[0], p3[1], p4[0], p4[1], p2[0], p2[1])
    d3 = _ccw(p1[0], p1[1], p2[0], p2[1], p3[0], p3[1])
    d4 = _ccw(p1[0], p1[1], p2[0], p2[1], p4[0], p4[1])
    if ((d1 > 0 and d2 < 0) or (d1 < 0 and d2 > 0)) and ((d3 > 0 and d4 < 0) or (d3 < 0 and d4 > 0)):
        return True
    # Collinear overlap check
    def on_seg(a: tuple[float, float], b: tuple[float, float], c: tuple[float, float]) -> bool:
        return min(a[0], b[0]) <= c[0] <= max(a[0], b[0]) and min(a[1], b[1]) <= c[1] <= max(a[1], b[1])
    if d1 == 0 and on_seg(p3, p4, p1):
        return True
    if d2 == 0 and on_seg(p3, p4, p2):
        return True
    if d3 == 0 and on_seg(p1, p2, p3):
        return True
    if d4 == 0 and on_seg(p1, p2, p4):
        return True
    return False


def _seg_intersects_rect(p1: tuple[float, float], p2: tuple[float, float], r: tuple[float, float, float, float]) -> bool:
    x0, y0, x1, y1 = r
    # Interior check: shrink slightly so touching edge is fine
    if max(p1[0], p2[0]) <= x0 + 2 or min(p1[0], p2[0]) >= x1 - 2:
        return False
    if max(p1[1], p2[1]) <= y0 + 2 or min(p1[1], p2[1]) >= y1 - 2:
        return False
    return True


def verify_geometry(sb: SceneBuilder) -> None:
    errors: list[str] = []
    keys = list(sb.icon_bboxes.keys())

    # 1. Zero Icon Overlaps
    for i in range(len(keys)):
        for j in range(i + 1, len(keys)):
            k1, k2 = keys[i], keys[j]
            if _bbox_overlap(sb.icon_bboxes[k1], sb.icon_bboxes[k2], pad=4.0):
                errors.append(f"ICON OVERLAP: {k1} {sb.icon_bboxes[k1]} vs {k2} {sb.icon_bboxes[k2]}")

    # 2. Zero Arrow-Through-Icon Collisions
    for ar in sb.arrow_routes:
        pts = ar["pts"]
        for s_idx in range(len(pts) - 1):
            p1, p2 = pts[s_idx], pts[s_idx + 1]
            for k, box in sb.icon_bboxes.items():
                if k in (ar["src"], ar["dst"]):
                    continue
                if _seg_intersects_rect(p1, p2, box):
                    errors.append(f"ARROW-THROUGH-ICON: {ar['name']} seg {p1}->{p2} hits {k} {box}")

    # 3. Zero Arrow-to-Arrow Crossings
    for i in range(len(sb.arrow_routes)):
        for j in range(i + 1, len(sb.arrow_routes)):
            a1, a2 = sb.arrow_routes[i], sb.arrow_routes[j]
            for s1 in range(len(a1["pts"]) - 1):
                for s2 in range(len(a2["pts"]) - 1):
                    if _segments_intersect(a1["pts"][s1], a1["pts"][s1 + 1], a2["pts"][s2], a2["pts"][s2 + 1]):
                        errors.append(
                            f"ARROW CROSSING: {a1['name']} ({a1['pts'][s1]}->{a1['pts'][s1+1]}) "
                            f"x {a2['name']} ({a2['pts'][s2]}->{a2['pts'][s2+1]})"
                        )

    # 4. Zero Label Collisions
    all_obst = [(k, b) for k, b in sb.icon_bboxes.items()] + sb.reserved_bboxes
    for i, (lname, lbox) in enumerate(sb.label_bboxes):
        for k, ibox in all_obst:
            if _bbox_overlap(lbox, ibox, pad=2.0):
                errors.append(f"LABEL-ICON COLLISION: label '{lname}' {lbox} overlaps '{k}' {ibox}")
        for j in range(i + 1, len(sb.label_bboxes)):
            l2name, l2box = sb.label_bboxes[j]
            if _bbox_overlap(lbox, l2box, pad=2.0):
                errors.append(f"LABEL-LABEL COLLISION: '{lname}' {lbox} overlaps '{l2name}' {l2box}")

    if errors:
        for e in errors:
            print("GEOMETRY ERROR:", e, file=sys.stderr)
        raise SystemExit(f"Geometry verification failed with {len(errors)} error(s)")
    print(
        f"[verify] PASS: {len(keys)} grouped icons, {len(sb.arrow_routes)} orthogonal arrows, "
        f"{len(sb.label_bboxes)} protocol pills — 0 overlaps, 0 collisions, 0 crossings."
    )


# ---------------------------------------------------------------------------
# SVG Export (Exact Same Vector Elements)
# ---------------------------------------------------------------------------

def to_svg(sb: SceneBuilder) -> str:
    parts = [
        f'<svg xmlns="http://www.w3.org/2000/svg" width="{sb.width}" height="{sb.height}" viewBox="0 0 {sb.width} {sb.height}">',
        f'<rect x="0" y="0" width="{sb.width}" height="{sb.height}" fill="{BG}"/>',
        '<defs>',
        f'<marker id="arr-dark" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="6" markerHeight="6" orient="auto-start-reverse"><path d="M 0 1.5 L 8 5 L 0 8.5 z" fill="{WIRE_DARK}"/></marker>',
        f'<marker id="arr-hw" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="6" markerHeight="6" orient="auto-start-reverse"><path d="M 0 1.5 L 8 5 L 0 8.5 z" fill="{HW_STROKE}"/></marker>',
        f'<marker id="arr-sw" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="6" markerHeight="6" orient="auto-start-reverse"><path d="M 0 1.5 L 8 5 L 0 8.5 z" fill="{SW_STROKE}"/></marker>',
        f'<marker id="arr-mem" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="6" markerHeight="6" orient="auto-start-reverse"><path d="M 0 1.5 L 8 5 L 0 8.5 z" fill="{MEM_STROKE}"/></marker>',
        f'<marker id="arr-ctrl" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="6" markerHeight="6" orient="auto-start-reverse"><path d="M 0 1.5 L 8 5 L 0 8.5 z" fill="{CTRL_STROKE}"/></marker>',
        '</defs>',
    ]
    marker_map = {
        WIRE_DARK: "arr-dark",
        HW_STROKE: "arr-hw",
        SW_STROKE: "arr-sw",
        MEM_STROKE: "arr-mem",
        CTRL_STROKE: "arr-ctrl",
    }
    for el in sb.elements:
        t = el["type"]
        stroke = el["strokeColor"]
        fill = el["backgroundColor"] if el["backgroundColor"] != "transparent" else "none"
        sw = el["strokeWidth"]
        dash = ' stroke-dasharray="8 6"' if el["strokeStyle"] == "dashed" else ""
        if t == "rectangle":
            rx = 10 if el.get("roundness") else 0
            if sw == 0 and fill == "none":
                continue
            parts.append(
                f'<rect x="{el["x"]}" y="{el["y"]}" width="{el["width"]}" height="{el["height"]}" '
                f'rx="{rx}" fill="{fill}" stroke="{stroke}" stroke-width="{sw}"{dash}/>'
            )
        elif t == "ellipse":
            cx = el["x"] + el["width"] / 2
            cy = el["y"] + el["height"] / 2
            rx = el["width"] / 2
            ry = el["height"] / 2
            parts.append(
                f'<ellipse cx="{cx}" cy="{cy}" rx="{rx}" ry="{ry}" '
                f'fill="{fill}" stroke="{stroke}" stroke-width="{sw}"{dash}/>'
            )
        elif t in ("line", "arrow"):
            pts = " ".join(f'{el["x"] + p[0]},{el["y"] + p[1]}' for p in el["points"])
            m_attr = ""
            if t == "arrow":
                mid = marker_map.get(stroke, "arr-dark")
                m_attr = f' marker-end="url(#{mid})"'
                if el.get("startArrowhead"):
                    m_attr += f' marker-start="url(#{mid})"'
            parts.append(
                f'<polyline points="{pts}" fill="{fill}" stroke="{stroke}" stroke-width="{sw}" '
                f'stroke-linejoin="round" stroke-linecap="round"{dash}{m_attr}/>'
            )
        elif t == "text":
            fs = el["fontSize"]
            weight = "700" if el.get("_bold") else "500"
            align = el.get("textAlign", "left")
            if align == "center":
                tx = el["x"] + el["width"] / 2
                anchor = "middle"
            else:
                tx = el["x"]
                anchor = "start"
            for idx, ln in enumerate(el["text"].splitlines()):
                ty = el["y"] + fs * 0.95 + idx * fs * 1.25
                parts.append(
                    f'<text x="{tx}" y="{ty}" font-family="Inter, Helvetica Neue, Arial, sans-serif" '
                    f'font-size="{fs}" font-weight="{weight}" fill="{stroke}" text-anchor="{anchor}">{escape(ln)}</text>'
                )
    parts.append("</svg>")
    return "\n".join(parts)


def build_board() -> SceneBuilder:
    sb = SceneBuilder(2480, 1220)

    # Header & Legend
    sb.text(44, 24, "CompFetch-SW: Multi-GPU Compression, Feedback Prefetching & Compressed HBM Retention", font_size=26, color=MAROON, bold=True)
    sb.text(44, 60, "Dual AMD gfx803 GPUs (16 CUs/GPU, 4 GiB HBM) | 4-SIMD GPU Software Codecs (wg=256) + Minimal Indirect-Length SDMA (33.1 KB SRAM, 0 Codec ASIC)", font_size=14, color=TEXT_MUTED)

    # Legend Pill (top right)
    sb.rect(1620, 22, 820, 62, stroke="#cbd5e1", bg=CONTAINER_BG, stroke_width=1.5, roundness={"type": 3})
    sb.rect(1642, 38, 18, 18, stroke=HW_STROKE, bg=HW_FILL, stroke_width=2, roundness={"type": 3})
    sb.text(1668, 38, "Minimal HW (SDMA)", font_size=12, color=HW_STROKE, bold=True)
    sb.rect(1820, 38, 18, 18, stroke=SW_STROKE, bg=SW_FILL, stroke_width=2, roundness={"type": 3})
    sb.text(1846, 38, "GPU SW (gfx803)", font_size=12, color=SW_STROKE, bold=True)
    sb.rect(1985, 38, 18, 18, stroke=MEM_STROKE, bg=MEM_FILL, stroke_width=2, roundness={"type": 3})
    sb.text(2011, 38, "HBM / VRAM Rings", font_size=12, color=MEM_STROKE, bold=True)
    sb.line([(2155, 47), (2195, 47)], stroke=WIRE_DARK, stroke_width=2.5)
    sb.text(2202, 38, "Data", font_size=12, color=TEXT_DARK, bold=True)
    sb.line([(2255, 47), (2295, 47)], stroke=CTRL_STROKE, stroke_width=2, stroke_style="dashed")
    sb.text(2302, 38, "Ctrl / Feedback", font_size=12, color=CTRL_STROKE, bold=True)
    sb.reserved_bboxes.append(("Legend", (1620, 22, 2440, 84)))

    # Physical Die Containers
    sb.add_container(40, 110, 810, 1060, "GPU 1 — Source Die (gfx803)", "16 CUs, 4 GiB HBM, 2 MiB L2 | Shared-CU SW Encode")
    sb.add_container(1130, 110, 1310, 1060, "GPU 2 — Destination Die (gfx803)", "Equal-Total-VRAM Budget | Async Local Decode & Retention")

    # Central PCIe Corridor Banner
    sb.line([(990, 120), (990, 1160)], stroke="#cbd5e1", stroke_width=2, stroke_style="dashed")
    sb.rect(878, 118, 224, 48, stroke="#94a3b8", bg=BG, stroke_width=1.5, roundness={"type": 3})
    sb.text(886, 124, "PCIe Gen3/Gen4 x16", font_size=14, color=TEXT_DARK, align="center", bold=True, width_override=208)
    sb.text(886, 144, "4-32 GB/s | CDM1 64B Beats", font_size=12, color=TEXT_MUTED, align="center", width_override=208)
    sb.reserved_bboxes.append(("PCIeBanner", (878, 118, 1102, 166)))

    # Row 1 Icons (cy = 360)
    draw_hbm_stack(sb, "src_hbm", 220, 360, "Source HBM Backing", "64 KiB Immutable Pages\n(CSR SpMV, Stencil, LLM-KV)")
    draw_4simd_chip(sb, "src_codec", 640, 360, "Source 4-SIMD Codecs", "persistent_codec wg=256 (Base-Imp.)\nZero 15.2us | BDI 34.0us | FP 38.8us", "4x Wave64/CU")
    draw_spsc_rings(sb, "dst_rings", 1320, 360, "Dest Dual SPSC Rings", "IDQ (SDMA PCIe Ingress)\nOCQ (Race-Free Local Decode)", dual=True)
    draw_4simd_chip(sb, "dst_codec", 1780, 360, "Dest 4-SIMD Codecs", "Shared-CU (1.1-3.9% vs Ded)\nZero 9.6us | BDI 16.8us | FP 19.9us", "SkipCRC + Local")
    draw_consumer_prefetch(sb, "consumer", 2240, 360, "paged_consumer (LDS)", "64-Lane Lookup | Elastic Reclaim\n2-Way Stride (d=0..4)", )

    # Row 2 Icons (cy = 820)
    draw_spsc_rings(sb, "src_rings", 220, 820, "Source OCQ & Staging", "4x16x128B SPSC Descriptors\nStreamWindow=4 (a.encoded)", dual=False)
    draw_sdma_controller(sb, "src_sdma", 640, 820, "Source Indirect SDMA", "physical.Controller (No ASIC)\nHighPrio > Speculative Mux")
    draw_sdma_controller(sb, "dst_sdma", 1320, 820, "Dest Indirect SDMA", "Writes Header + b.encoded\nSlotReady 0xe010 + Cong 0xe008")
    draw_compressed_pool(sb, "comp_pool", 1780, 820, "Compressed HBM Pool", "poolBuffer (4 KiB Extents)\nBimodal CLOCK + Elastic Reclaim")
    draw_frames_corun(sb, "frames_corun", 2240, 820, "Frame Table & Co-Run", "Active 64 KiB Frames + HBM\npressure_stream / compute")

    # Orthogonal Routes (0 crossings, 0 collisions)
    # 1. Source HBM -> Source 4-SIMD Codecs
    sb.add_arrow(
        "src_hbm_to_codec", "src_hbm", "src_codec",
        [(304, 355), (546, 355)],
        stroke=MEM_STROKE, stroke_width=2.5,
        label="64 KiB Page Read", label_pos=(425, 330),
    )

    # 2. Source 4-SIMD Codecs -> Source SDMA (vertical down)
    sb.add_arrow(
        "src_codec_to_sdma", "src_codec", "src_sdma",
        [(640, 495), (640, 752)],
        stroke=SW_STROKE, stroke_width=2.5,
        label="Encoded Size + >=256B Gate", label_pos=(640, 624),
    )

    # 3. Source SPSC Ring -> Source SDMA (horizontal right)
    sb.add_arrow(
        "src_ring_to_sdma", "src_rings", "src_sdma",
        [(306, 820), (556, 820)],
        stroke=MEM_STROKE, stroke_width=2.0, stroke_style="dashed",
        label="128B Desc + Tail", label_pos=(431, 796),
    )

    # 4. Source SDMA -> Dest SDMA across PCIe Corridor (thick solid)
    sb.add_arrow(
        "pcie_trunk", "src_sdma", "dst_sdma",
        [(724, 820), (1236, 820)],
        stroke=HW_STROKE, stroke_width=4.0, bidirectional=True,
        label="CDM1 64B Beats (-88.8% to -97.0% wire)\nHighPrio Demand > Prefetch + ACKs", label_pos=(990, 774),
    )

    # 5. Dest SDMA -> Dest Dual SPSC Rings (vertical up)
    sb.add_arrow(
        "dst_sdma_to_ring", "dst_sdma", "dst_rings",
        [(1320, 752), (1320, 495)],
        stroke=HW_STROKE, stroke_width=2.5,
        label="Publish IDQ + b.encoded", label_pos=(1320, 624),
    )

    # 6. Dest Dual SPSC Rings -> Dest 4-SIMD Codecs (horizontal right)
    sb.add_arrow(
        "dst_ring_to_codec", "dst_rings", "dst_codec",
        [(1406, 355), (1686, 355)],
        stroke=SW_STROKE, stroke_width=2.5,
        label="IDQ Remote / OCQ Local", label_pos=(1546, 330),
    )

    # 7. Dest 4-SIMD Codecs -> Frame Table & Co-Run (right then down into top-left of Frame Table)
    sb.add_arrow(
        "dst_codec_to_frames", "dst_codec", "frames_corun",
        [(1874, 355), (2010, 355), (2010, 820), (2158, 820)],
        stroke=SW_STROKE, stroke_width=2.5,
        label="64 KiB Frame Write", label_pos=(2010, 588),
    )

    # 8. Frame Table & Co-Run -> paged_consumer (vertical up)
    sb.add_arrow(
        "frames_to_consumer", "frames_corun", "consumer",
        [(2240, 754), (2240, 495)],
        stroke=MEM_STROKE, stroke_width=2.5, bidirectional=True,
        label="Direct Hit + Co-Run CUs", label_pos=(2240, 624),
    )

    # 9. Dest SDMA -> Compressed HBM Pool (horizontal right)
    sb.add_arrow(
        "dst_sdma_to_pool", "dst_sdma", "comp_pool",
        [(1404, 820), (1694, 820)],
        stroke=MEM_STROKE, stroke_width=2.0, stroke_style="dashed",
        label="Retain 4 KiB Extents", label_pos=(1549, 796),
    )

    # 10. Compressed HBM Pool -> Dest 4-SIMD Codecs (vertical up)
    sb.add_arrow(
        "pool_to_dst_codec", "comp_pool", "dst_codec",
        [(1780, 754), (1780, 495)],
        stroke=MEM_STROKE, stroke_width=2.5,
        label="Local HBM Read (0 PCIe B)", label_pos=(1780, 624),
    )

    # 11. paged_consumer -> Dest Dual SPSC Rings (top channel y=208, async OCQ local decode + adaptive probe)
    sb.add_arrow(
        "consumer_to_ocq", "consumer", "dst_rings",
        [(2240, 290), (2240, 212), (1320, 212), (1320, 292)],
        stroke=CTRL_STROKE, stroke_width=2.0, stroke_style="dashed",
        label="OCQ Async Local Decode (FLAG_LOCAL_DECODE) + s_memtime Adaptive Probe", label_pos=(1780, 212),
    )

    # 12. Dest SDMA -> paged_consumer (bottom channel y=1040 -> outer right x=2395 -> up to y=360)
    sb.add_arrow(
        "sdma_feedback_to_consumer", "dst_sdma", "consumer",
        [(1320, 956), (1320, 1068), (2396, 1068), (2396, 360), (2334, 360)],
        stroke=CTRL_STROKE, stroke_width=2.0, stroke_style="dashed",
        label="SlotReady 0xe010 + CONGESTION 0xe008 Feedback (d=0..4)", label_pos=(1858, 1068),
    )

    # 13. paged_consumer -> Source OCQ Ring (outer top channel y=162 -> far left x=68 -> y=820)
    sb.add_arrow(
        "consumer_to_src_ring", "consumer", "src_rings",
        [(2276, 290), (2276, 174), (68, 174), (68, 820), (134, 820)],
        stroke=CTRL_STROKE, stroke_width=2.0, stroke_style="dashed",
        label="Remote DEMAND 0xe000 Doorbell + Desc (HighPrio / Prefetch)", label_pos=(1960, 174),
    )

    return sb


def main() -> int:
    sb = build_board()
    verify_geometry(sb)

    # Write SVG and render 2x PNG via rsvg-convert
    OUT_SVG.write_text(to_svg(sb), encoding="utf-8")
    subprocess.run(
        ["rsvg-convert", "-z", "2", "-o", str(OUT_PNG), str(OUT_SVG)],
        check=True,
    )

    # Strip internal _bold helper before writing Excalidraw v2 JSON
    clean_elements = []
    for el in sb.elements:
        copy_el = {k: v for k, v in el.items() if not k.startswith("_")}
        clean_elements.append(copy_el)

    scene = {
        "type": "excalidraw",
        "version": 2,
        "source": "https://excalidraw.com",
        "elements": clean_elements,
        "appState": {
            "gridSize": None,
            "viewBackgroundColor": BG,
        },
        "files": {},
    }
    OUT_EXCALIDRAW.write_text(json.dumps(scene, indent=2), encoding="utf-8")
    print(f"[write] Saved {OUT_EXCALIDRAW} ({len(clean_elements)} elements)")
    print(f"[write] Rendered 2x PNG {OUT_PNG}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
