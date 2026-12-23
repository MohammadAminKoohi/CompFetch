# Unified CompFetch — MICRO 2027 Interactive Presentation

A self-contained, offline-ready **18-slide** HTML5 presentation deck + companion presenter script clearly explaining **dynamic codec selection**, **prefetch / LIBRA latency hiding**, **local HBM compressed retention**, **Yosys 0.72 hardware cost**, and **312 verified benchmark runs**.

## Files
- [`index.html`](index.html) — 18-slide interactive deck (zero external JS/chart CDN dependencies; opens cleanly via `file://`).
- [`presenter_script.md`](presenter_script.md) — Slide-by-slide conference talking script (~20 min), interactive cues, transitions, and 6 Q&A defenses.

## Keyboard Shortcuts
| Key | Action |
| :--- | :--- |
| `→` / `Space` / `PageDown` | Next slide |
| `←` / `PageUp` | Previous slide |
| `Home` / `End` | Jump to Slide 1 / Slide 18 |
| `G` | Open 18-slide overview grid |
| `N` | Toggle floating speaker notes drawer |
| `T` | Toggle eye-friendly **Dark** / **Light** theme (persists in `localStorage`) |
| `P` | Pause / Play ambient SVG animations |
| `F` | Toggle fullscreen |
| `Esc` | Close overview dialog |

## Interactive Slides to Try
- **Slide 4:** Click any of the 4 architecture pillars to highlight its track and inspect details.
- **Slide 5 (NEW):** **Dynamic Codec Selection** — race all 5 parallel hardware engines per beat (`Sparse CSR`, `Int Stencil`, `BF16 KV`, `Random`) and step through Track B's 4-stage `adaptive_update()` probe ladder (`Stage 0 → 3`).
- **Slide 6:** Switch between `Zero-Mask`, `BDI v2`, `FP-Shuffle (SW)`, and `Exp-Plane (0-SRAM)` 32-byte beat layouts.
- **Slide 7 (NEW):** **Latency-Hiding Timelines** — toggle Track B `No Prefetch` (`comp-demand`) vs. `With Prefetch` (`StreamWindow=4`) alongside Track A's inline SDMA + LIBRA proactive migration flow.
- **Slide 9:** Toggle `Light Burst (W4a)` vs `Cross-RC (BF16 KV)` and click `2'b00`/`01`/`10`/`11` PTE hints.
- **Slide 10:** Switch between `Active HBM Hit`, `Compressed Pool Hit`, and `Elastic Reclamation`.
- **Slide 11:** Drag the live PCIe flit-boundary payload slider (`64 B` vs `4,096 B`).
- **Slide 14:** Toggle `8 GB/s`, `16 GB/s`, and `32 GB/s` PCIe links on the `O1` results chart.
