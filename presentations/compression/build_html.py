"""Build the offline browser deck from the tutorial's shared slide data."""
import json
from html import escape
from pathlib import Path

ROOT = Path(__file__).resolve().parent
SLIDES = json.loads((ROOT / "slides.json").read_text())


def esc(value):
    return escape(str(value))


def stage(title, content, caption="", reveal=True):
    attr = ' data-step=""' if reveal else ""
    note = f"<p>{esc(caption)}</p>" if caption else ""
    return f'<div class="stage"{attr}><h2>{esc(title)}</h2>{content}{note}</div>'


def cells(values, marked=(), warm=()):
    boxes = []
    for i, value in enumerate(values):
        style = " hot" if i in marked else " warm" if i in warm else ""
        boxes.append(f'<span class="cell{style}">{esc(value)}</span>')
    return '<div class="cells">' + "".join(boxes) + "</div>"


SOURCE_URLS = {
    'Shannon': 'https://onlinelibrary.wiley.com/doi/10.1002/j.1538-7305.1948.tb01338.x',
    'MIT': 'https://ocw.mit.edu/courses/6-441-information-theory-spring-2010/pages/lecture-notes/',
    'BDI': 'https://www.cs.toronto.edu/~pekhimenko/Papers/pact12_pekhimenko.pdf',
    'BPC': 'https://www.mbsullivan.info/attachments/papers/kim2016bpc.pdf',
    'LZ4': 'https://github.com/lz4/lz4/blob/dev/doc/lz4_Block_format.md',
    'RFC': 'https://www.rfc-editor.org/rfc/rfc1951',
    'GDeflate': 'https://github.com/microsoft/DirectStorage/tree/main/GDeflate',
    'Results': 'measurements.json',
}


def table(head, rows, reveal=False, link_sources=False):
    def row(values, header=False):
        tag = "th" if header else "td"
        rendered = [esc(value) for value in values]
        if link_sources and not header:
            rendered[1] = f'<a href="{esc(SOURCE_URLS[values[0]])}">{rendered[1]}</a>'
        attr = ' data-step=""' if reveal and not header else ''
        scope = ' scope="col"' if header else ''
        return f'<tr{attr}>' + ''.join(f'<{tag}{scope}>{value}</{tag}>' for value in rendered) + '</tr>'

    return '<div class="tablescroll"><table><thead>' + row(head, True) + (
        '</thead><tbody>' + ''.join(row(r) for r in rows) + '</tbody></table></div>'
    )


def flow(labels):
    arrow = '<span class="arrow" aria-hidden="true">→</span>'
    return '<div class="flow">' + arrow.join(f'<span class="node">{esc(v)}</span>' for v in labels) + '</div>'


def tree():
    nodes = [(300, 32, '16'), (127, 110, 'A · 8'), (382, 110, '8'),
             (250, 188, 'B · 4'), (465, 188, '4'), (392, 266, 'C · 2'), (530, 266, 'D · 2')]
    edges = [(0, 1, '0'), (0, 2, '1'), (2, 3, '0'), (2, 4, '1'), (4, 5, '0'), (4, 6, '1')]
    draw = []
    for a, b, bit in edges:
        x, y, _ = nodes[a]
        u, v, _ = nodes[b]
        draw.append(f'<line x1="{x}" y1="{y}" x2="{u}" y2="{v}"/><text class="branch" x="{(x+u)//2+10}" y="{(y+v)//2-8}">{bit}</text>')
    for x, y, label in nodes:
        draw.append(f'<circle cx="{x}" cy="{y}" r="28"/><text x="{x}" y="{y}">{label}</text>')
    return ('<svg class="tree" viewBox="70 0 510 299" role="img" aria-label="Huffman tree. A is 0, B is 10, C is 110 and D is 111.">'
            + ''.join(draw) + '</svg>')


def bars(rows):
    # A shared zero-based scale makes the four measured slides comparable.
    return '<div class="bars">' + ''.join(
        f'<div class="bar-row"><span>{esc(label)}</span><div class="bar-value">'
        f'<span class="bar" style="--width:{value / 47 * 100:.4f}%" aria-hidden="true"></span>'
        f'<span>{value:.3f}</span></div></div>' for label, value in rows
    ) + '</div><p class="axis">Consumer completion time in ms · common zero baseline · lower is faster<br>MGPUSim simulation snapshot · 30 October 2026</p>'


FORMULAS = {
    3: 'D(E(x)) = x <small>for every supported x</small>',
    4: 'I(x) = −log₂ p(x) &emsp; I(1/8) = 3 bits',
    5: 'H(X) = −Σ<sub>x</sub> p(x) log₂ p(x)',
    7: 'H(X) ≤ L &lt; H(X) + 1',
    9: 'Σ<sub>k=0</sub><sup>n−1</sup> 2<sup>k</sup> = 2<sup>n</sup> − 1',
    11: 'R = U/C &emsp; s = 1 − C/U',
    36: 'C<sub>block</sub> = 8 + 4k &emsp; C<sub>block</sub> &lt; 256 ⇔ k &lt; 62',
    44: 'r = (w ≪ 1) | (w ≫ 31)<br>w = (r ≫ 1) | (r ≪ 31)',
    46: 'P<sub>b</sub> = ⨁<sub>j=b</sub><sup>31</sup> Q<sub>j</sub> &ensp; (1 ≤ b ≤ 31)<br>P<sub>0</sub> = Q<sub>0</sub>',
    47: 'C<sub>tile</sub> = 4 + 4q &emsp; 0 ≤ q ≤ 32',
    58: 'C<sub>page</sub> ≤ 65,536 + 64 = 65,600 bytes',
    59: 'T<sub>c</sub> + T<sub>d</sub> + T<sub>o</sub> &lt; <span class="frac"><span>U − C</span><span>B</span></span>',
    70: 'Codec time reduction = 3.4%',
}

SPARSE = [0, 7, 0, 0, 9, 0, 2, 0]
LIVE = (1, 4, 6)
MASK = [int(bool(x)) for x in SPARSE]
RANK = [sum(MASK[:i]) for i in range(len(MASK))]
PACKED = [SPARSE[i] for i in LIVE]
WORDS = [8, 9, 10, 11]
PLANES = [''.join(f'{word:04b}'[bit] for word in WORDS) for bit in range(4)]

# These examples reuse the authored numbers and add the intermediate states.
DEMOS = {
    13: [('Input symbols', cells('AAAAAABBBBCC', range(6), range(6, 10)), 'Find boundaries where the symbol changes.'),
         ('Store symbol and count', cells(['(A, 6)', '(B, 4)', '(C, 2)']), 'The pair abbreviates the run. Its actual size depends on the format.')],
    14: [('Eight input positions', cells(SPARSE, LIVE), 'Position zero is on the left. Predict the positions we need to store.'),
         ('Position bitmap', cells(MASK, LIVE), 'Bit i describes input position i.'),
         ('Compact payload', cells(PACKED, range(3)), 'Store these values in increasing position order.')],
    19: [('Decoded history', cells('ABC', range(3)), 'Three literal bytes are already available.'),
         ('Copy the first period', cells('ABCABC', range(3, 6)), 'Distance 3, length 6. The first three copied bytes become history.'),
         ('Finish the overlap and emit X', cells('ABCABCABCX', range(6, 9), (9,)), 'The match copies two periods. X is a separate literal.')],
    27: [('Lane predicates, indexed 0 to 7', cells(MASK, LIVE), 'Each participating lane contributes one bit.'),
         ('Ballot and population count', cells(['0x52', 'popcount = 3']), 'Lanes 1, 4 and 6 contribute. Lane 0 is the least significant bit.')],
    28: [('Ballot bits, indexed 0 to 7', cells(MASK, LIVE), 'Only the highlighted lanes can write.'),
         ('Exclusive rank at each lane', cells(RANK, LIVE), 'Count set bits strictly before the lane.'),
         ('Packed indices for lanes 1, 4 and 6', cells(['1 → 0', '4 → 1', '6 → 2'], range(3)), 'Ranks at clear bits are valid counts but those lanes do not write.')],
    34: [('Input words', cells(SPARSE, LIVE), 'Real blocks use 64 words, with one bitmap bit per word.'),
         ('Write mask, then values', cells(['0x52', *PACKED], (1, 2, 3), (0,)), 'The real block costs eight mask bytes plus four bytes per stored word.')],
    35: [('Read mask and packed array', cells(['0x52', *PACKED], (1, 2, 3), (0,)), 'Predict the outputs of lanes 5 and 6.'),
         ('Scatter by rank', cells(SPARSE, LIVE), 'Lane 6 reads packed[2]. Lane 5 has the same rank but reconstructs zero because its bit is clear.')],
    39: [('Input words', cells([0, 1000, 1003, 998, 0, 1001], (1, 2, 3, 5)), 'Choose the first nonzero as the shared base.'),
         ('Subtract the base from nonzero words', cells([0, '+3', '−2', '+1']), 'A zero delta represents the base, which was itself a nonzero input.'),
         ('Store mask and signed bytes', cells(['0x2E', '00', '03', 'FE', '01'], (1, 2, 3, 4), (0,)), 'FE interpreted as signed 8-bit is −2.')],
    43: [('Word-major order', cells([f'{word:04b}' for word in WORDS]), 'Each tile cell holds one four-bit input word.'),
         ('Plane-major order, b3 through b0', cells(PLANES, (0, 1)), 'Read one bit position across all four words. The transpose moves bits without changing them.')],
    45: [('Upper planes and the separate sign plane', cells(['1111', '1111', '1111', '0101'], (0, 1, 2), (3,)), 'Predict the XOR of identical neighboring planes.'),
         ('XOR the eligible planes', cells(['1111', '0000', '0000', '0101'], (1, 2), (3,)), 'The highest plane and sign plane retain their original values.')],
    50: [('Known period and match', cells(['A', 'B', 'distance 2', 'length 6'], (0, 1)), 'The match can reference output bytes that are still being generated.'),
         ('Repeat the known period three times', cells('ABABABAB', (2, 3, 4, 5, 6, 7)), 'This simplified case has a known two-byte period. General copying still needs validated history and ordering.')],
    52: [('One 64-lane wave cooperates', cells(['Lanes 0–31', 'Lanes 32–63'], (0, 1)), 'Both halves take part in cooperative loads and match work.'),
         ('Only the lower half owns streams', cells(['32 stream owners', '32 cooperating lanes'], (0,)), 'Stream ownership is a scheduling role within the wave.')],
    57: [('Header layout · byte widths',
          '<div class="fields">' + ''.join(
              f'<span style="flex:{width}" title="{esc(label)}">{width}</span>'
              for label, width in SLIDES[56]['visual'][1]
          ) + '</div>',
          'The widths sum to 64 bytes. Use the field table to decode the five groups.'),
         ('Payload follows the header', flow(['64-byte header', 'Sub-chunks 0–3']), 'Each stored sub-chunk can use the selected codec or be stored raw.')],
    60: [('49,152 fewer bytes to transfer', cells(['64 KiB raw', '16 KiB stored']), 'Assume decimal link bandwidth. Would a 100 μs codec budget pay at each rate?'),
         ('Time budget available for codec work', table(*SLIDES[59]['visual']), 'At a 100 μs budget only the two slower illustrative links break even, before any additional overhead.')],
}


def visual(index, slide):
    kind, data = slide['kind'], slide['visual']
    if index in DEMOS:
        sequence = '<div class="demo-sequence">' + ''.join(stage(*item) for item in DEMOS[index]) + '</div>'
        if index == 60:
            return sequence
        return sequence + f'<details class="stage"><summary>Reference data</summary>{table(*data)}</details>'
    if kind == 'table':
        exercise = stage('Discuss before revealing the answers', '', reveal=True) if index == 74 else ''
        return exercise + table(*data, reveal=index == 74, link_sources=index == 75)
    if kind == 'math':
        return f'<div class="formula">{FORMULAS[index]}</div>'
    if kind == 'flow':
        if index == 1:
            return flow(data)
        arrow = '<span class="arrow" aria-hidden="true">→</span>'
        return '<div class="flow progressive">' + ''.join(
            f'<span class="node" data-step>{arrow if i else ""}{esc(label)}</span>'
            for i, label in enumerate(data)
        ) + '</div>'
    if kind == 'bars':
        return bars(data)
    if kind == 'tree':
        return stage('Trace a path from the root', tree(), 'Follow the right branch, then the left branch. Which symbol did you reach?') + stage(
            'Read the edge labels in order', cells(['A → 0', 'B → 10', 'C → 110', 'D → 111']),
            'B takes 1 and then 0. Landing on a leaf ends the codeword.'
        )
    raise ValueError(kind)


def slide_markup(index, slide):
    wide = index in DEMOS or slide['kind'] == 'flow' or (
        slide['kind'] == 'table' and (len(slide['visual'][0]) > 4 or len(slide['visual'][1]) >= 5)
    )
    classes = 'slide' + (' wide' if wide else '') + (' cover' if index == 1 else '')
    if index == 75:
        classes += ' references'
    points = ''.join(f'<li>{esc(point)}</li>' for point in slide['points'])
    return f'''<section id="slide-{index}" class="{classes}" data-section="{esc(slide['section'])}" aria-labelledby="title-{index}">
<p class="kicker">{esc(slide['section'])} · {index:02d}</p>
<h1 id="title-{index}">{esc(slide['title'])}</h1>
<div class="content"><ul class="points">{points}</ul><div class="visual">{visual(index, slide)}</div></div>
<p class="take">{esc(slide['take'])}</p>
<div class="notes" hidden><p>{esc(slide['notes'])}</p><p class="source">Source key: {esc(slide['src'])} · See presenter guide for provenance.</p></div>
</section>'''


assert len(SLIDES) == 75 and set(FORMULAS) == {i for i, s in enumerate(SLIDES, 1) if s['kind'] == 'math'}
assert PACKED == [7, 9, 2] and sum(bit << i for i, bit in enumerate(MASK)) == 0x52
assert PLANES == ['1111', '0000', '0011', '0101']
template = (ROOT / 'deck.html.template').read_text()
assert template.count('<!-- SLIDES -->') == 1
(ROOT / 'compression_tutorial.html').write_text(template.replace(
    '<!-- SLIDES -->', '\n'.join(slide_markup(i, s) for i, s in enumerate(SLIDES, 1))
))
