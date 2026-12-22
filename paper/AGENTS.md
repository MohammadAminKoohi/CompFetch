# `paper/` — MICRO 2027 Manuscript Rules

Read root [../AGENTS.md](../AGENTS.md) for overall project constraints. This directory contains the ACM `acmart` manuscript targeting **MICRO 2027**.

## Format & Submission Constraints

- Document class: `\documentclass[sigconf,screen,review,anonymous]{acmart}` in [main.tex](main.tex) (double-blind anonymous review).
- **Page limit**: `<= 11` pages of main technical content **before** References (References are unlimited).
- **Minimum font size**: `9 pt` body text. No margin overrides and **no space-squeezing hacks** (no `\vspace{-...}` to cheat page limits).
- **Complete bibliography**: [references.bib](references.bib) must list **all authors** for every entry — **zero `et al.` or `and others`**.
- **Float hygiene**: keep `\FloatBarrier` before `\section{Conclusion}` and `\bibliography{references}` so no table or figure floats into or after References.

## Scientific Honesty & Provenance

- **Separate tracks cleanly**: Track B (`CompFetch-SW`, 100% instruction-executed `gfx803`) vs Track A (`CompFetch-SDMA`, inline `15 ns / >= Link_BW` hardware-timed model). Never conflate `T0 -> T1` RDMA replay-storm elimination with `T2 -> T3` compression/prefetch gains.
- **Area disclosures**: always mark the `<0.005%` 7 nm stateless filter area as a *literature estimate (not synthesized RTL)*.
- **Every number must trace to verified artifacts**:
  - Track B: [../results/compfetch-sw/](../results/compfetch-sw/) and [../COMPFETCH_SW_PAPER_REPORT.md](../COMPFETCH_SW_PAPER_REPORT.md)
  - Track A: [../results/validated-benchmarks/](../results/validated-benchmarks/), [../VALIDATED_BENCHMARK_REPORT.md](../VALIDATED_BENCHMARK_REPORT.md), [../results/config-optimization/](../results/config-optimization/), [../OPTIMAL_CONFIG_REPORT.md](../OPTIMAL_CONFIG_REPORT.md)

## Files & Build Loop

| File | Role |
| :--- | :--- |
| [main.tex](main.tex) | Document preamble, section `\input`s, `\FloatBarrier`, `\balance`, bibliography |
| [sections/](sections/) | 7 modular `.tex` files (`01_abstract_intro.tex` .. `07_related_work_conclusion.tex`) |
| [generate_figures.py](generate_figures.py) | Generates all 6 vector PDF + PNG figures in `figures/` |
| [references.bib](references.bib) | Complete-author BibTeX bibliography |
| [build.sh](build.sh) | Runs `python3 generate_figures.py && tectonic main.tex` |

```sh
# Rebuild figures + PDF
bash paper/build.sh
# Check bibliography for forbidden et al. / and others
rg -n 'et al\.|and others' paper/references.bib
```

After every build, visually inspect modified figures and rendered pages in [main.pdf](main.pdf) for overlaps, clipped text, wide equations, or misplaced floats. See [../.agents/skills/update-micro-paper/SKILL.md](../.agents/skills/update-micro-paper/SKILL.md).
