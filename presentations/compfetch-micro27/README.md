# Unified CompFetch — MICRO 2027 Interactive Presentation

A self-contained, offline-ready HTML5 presentation deck + companion presenter script explaining our **Unified CompFetch** (`CompFetch-SDMA` + `CompFetch-SW`) paper, verified RTL synthesis, and 312 benchmark runs.

## Files
- [`index.html`](index.html) — 16-slide interactive deck (zero external JS/chart CDN dependencies; opens cleanly via `file://`).
- [`presenter_script.md`](presenter_script.md) — Slide-by-slide conference talking script (~18 min), interactive cues, transitions, and 6 Q&A defenses.

## Keyboard Shortcuts
| Key | Action |
| :--- | :--- |
| `→` / `Space` / `PageDown` | Next slide |
| `←` / `PageUp` | Previous slide |
| `Home` / `End` | Jump to Slide 1 / Slide 16 |
| `G` | Open 16-slide overview grid |
| `N` | Toggle floating speaker notes drawer |
| `T` | Toggle eye-friendly **Dark** / **Light** theme (persists in `localStorage`) |
| `P` | Pause / Play ambient SVG animations |
| `F` | Toggle fullscreen |
| `Esc` | Close overview dialog |

## Interactive Slides to Try
- **Slide 4:** Click any of the 4 architecture pillars to highlight its track and inspect details.
- **Slide 5:** Switch between `Zero-Mask`, `BDI v2`, `FP-Shuffle (SW)`, and `Exp-Plane (0-SRAM)` beat layouts.
- **Slide 7:** Toggle `Light Burst (W4a)` vs `Cross-RC (BF16 KV)` and click `2'b00`/`01`/`10`/`11` PTE hints.
- **Slide 8:** Switch between `Active HBM Hit`, `Compressed Pool Hit`, and `Elastic Reclamation`.
- **Slide 9:** Drag the live PCIe flit-boundary payload slider (`64 B` vs `4,096 B`).
- **Slide 12:** Toggle `8 GB/s`, `16 GB/s`, and `32 GB/s` PCIe links on the `O1` results chart.
