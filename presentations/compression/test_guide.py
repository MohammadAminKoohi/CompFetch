"""Check study-guide alignment, packaging, and preservation during a deck build."""
import json
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile
import unittest
import zipfile

SOURCE = Path(__file__).resolve().parent
OUTPUT = SOURCE.parents[1] / 'output/pdf/compression-tutorial'


class StudyGuideTests(unittest.TestCase):
    def test_slide_alignment_and_export(self):
        guide = (SOURCE / 'presenter_guide.md').read_text()
        slides = json.loads((SOURCE / 'slides.json').read_text())
        self.assertEqual(re.findall(r'^## Slide (\d+) — (.+)$', guide, re.M),
                         [(f'{i:02d}', slide['title']) for i, slide in enumerate(slides, 1)])
        for label in ['**Purpose:**', '**Visual walkthrough:**', '**Audience checkpoint:**', '## Delivery routes']:
            self.assertNotIn(label, guide)
        self.assertEqual((OUTPUT / 'presenter_guide.md').read_bytes(), (SOURCE / 'presenter_guide.md').read_bytes())
        with zipfile.ZipFile(OUTPUT / 'latex_source.zip') as archive:
            for name in ['presenter_guide.md', 'build_deck.py']:
                self.assertEqual(archive.read('compression_tutorial_source/' + name), (SOURCE / name).read_bytes())

    def test_rebuild_preserves_prose_and_rejects_drift(self):
        with tempfile.TemporaryDirectory(prefix='compression-study-guide-') as directory:
            root = Path(directory)
            for name in ['build_deck.py', 'measurements.json', 'presenter_guide.md']:
                shutil.copyfile(SOURCE / name, root / name)
            guide = root / 'presenter_guide.md'
            before = guide.read_bytes()
            result = subprocess.run([sys.executable, str(root / 'build_deck.py')], capture_output=True, text=True)
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertEqual(guide.read_bytes(), before)
            old_tex = (root / 'compression_tutorial.tex').read_bytes()
            guide.write_text(guide.read_text().replace('## Slide 01 — Compression and decompression', '## Slide 01 — Changed title', 1))
            result = subprocess.run([sys.executable, str(root / 'build_deck.py')], capture_output=True, text=True)
            self.assertNotEqual(result.returncode, 0)
            self.assertIn('Study-guide headings differ', result.stderr)
            self.assertEqual((root / 'compression_tutorial.tex').read_bytes(), old_tex)


if __name__ == '__main__':
    unittest.main()
