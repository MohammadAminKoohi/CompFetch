---
name: update-micro-paper
description: >-
  Use this skill when editing the MICRO 2027 LaTeX manuscript in paper/,
  regenerating figures or the Excalidraw architecture board, updating
  references.bib, or verifying main.pdf formatting and data provenance.
---

# Update & Audit MICRO 2027 Paper

Follow [paper/AGENTS.md](../../../paper/AGENTS.md) strictly.

## Step 1: Verify Data Provenance

Before editing any number, table, or chart, confirm its exact source in:
- Track B: `results/compfetch-sw/` and [COMPFETCH_SW_PAPER_REPORT.md](../../../COMPFETCH_SW_PAPER_REPORT.md)
- Track A: `results/validated-benchmarks/`, [VALIDATED_BENCHMARK_REPORT.md](../../../VALIDATED_BENCHMARK_REPORT.md), `results/config-optimization/`, [OPTIMAL_CONFIG_REPORT.md](../../../OPTIMAL_CONFIG_REPORT.md)

Never mix Track A and Track B metrics, and always label `<0.005%` 7 nm stateless filter area as a *literature estimate (not synthesized RTL)*.

## Step 2: Check Bibliography & LaTeX Rules

1. Ensure zero `et al.` or `and others` in [references.bib](../../../paper/references.bib):
   ```sh
   rg -n 'et al\.|and others' paper/references.bib || echo "OK: complete author lists"
   ```
2. Keep `\documentclass[sigconf,screen,review,anonymous]{acmart}`, minimum `9 pt` font, zero `\vspace{-...}` hacks, and `\FloatBarrier` before `\section{Conclusion}` and `\bibliography{references}`.

## Step 3: Regenerate Architecture Board (If Changed)

If architecture components changed, edit [generate_compfetch_sw_diagram.py](../../../scripts/generate_compfetch_sw_diagram.py) and run:
```sh
python3 scripts/generate_compfetch_sw_diagram.py
```
Requires `/opt/homebrew/bin/rsvg-convert` and must pass all 4 geometry checks (`0` icon overlaps, `0` arrow-through-icon collisions, `0` `ccw` crossings, `0` label collisions).

## Step 4: Rebuild Figures & PDF

```sh
bash paper/build.sh
```
This runs `paper/generate_figures.py` (`fig1..fig6.{pdf,png}`) and compiles `paper/main.tex` with `tectonic`.

## Step 5: Audit Compiled `paper/main.pdf`

1. Inspect `paper/main.pdf` visually (using `read_file` or rendering pages) for:
   - Main technical content ends on **`<= 11` pages** before References.
   - Zero overlapping labels, clipped tables, or single-column equation overflows.
   - No tables/figures floating inside or after `REFERENCES`.
   - Zero undefined references (`??`) or missing citations (`[?]`).
