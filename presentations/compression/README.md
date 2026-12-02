# Compression and decompression tutorial

The 75-slide tutorial is available as a [standalone HTML presentation](compression_tutorial.html) and a [16:9 PDF](compression_tutorial.pdf). Open the HTML locally in a browser. The [presenter guide](presenter_guide.md) is a concept-first study text: an opening summary followed by explanations and worked examples for all 75 slides.

Rebuild the HTML from the shared slide data with `python3 build_html.py`. Editing the browser styling or controls starts in `deck.html.template`.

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

The study guide is hand-written prose. Edit `presenter_guide.md` directly; `build_deck.py` validates its slide headings and preserves its contents during rebuilds.
