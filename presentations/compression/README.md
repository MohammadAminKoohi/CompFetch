# Compression and decompression tutorial

A 75-slide, 16:9 LaTeX Beamer tutorial. Final PDF, presenter guide and topic coverage are supplied separately.

## Rebuild from this directory

```sh
python3 build_deck.py
pdflatex compression_tutorial.tex
pdflatex compression_tutorial.tex
python3 examples.py
```

Tectonic is an alternative when its TeX package bundle is available. With TeX Live, install Beamer, TikZ, booktabs, tabularx, adjustbox, Helvetica fonts and AMS math.

All tables, diagrams, charts and equations are editable LaTeX/TikZ. `slides.json` and `slide_map.md` document the narrative. `measurements.json` contains only the plotted measured snapshot fields and its original source-file digest. The generator prefers this bundled snapshot, so it does not need the simulator repository to regenerate the deck.

The benchmark snapshot was measured on 30 October 2026; the tutorial was assembled on 1 November 2026. These are simulation microbenchmarks, not full-application or silicon results. `coverage.md` lists the scope and exclusions. Direct source links and algorithm-variant distinctions are in `presenter_guide.md`.
