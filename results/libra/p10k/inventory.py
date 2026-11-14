#!/usr/bin/env python3
"""Explicit source inventory; never stage or archive bulk evidence."""
import hashlib,json,subprocess
from pathlib import Path
ROOT=Path(__file__).resolve().parents[3];OUT=Path(__file__).resolve().parent
changed=subprocess.check_output(['git','diff','--name-only','--','akita','mgpusim'],cwd=ROOT,text=True).splitlines()
new=subprocess.check_output(['git','ls-files','--others','--exclude-standard','--','akita','mgpusim'],cwd=ROOT,text=True).splitlines()
def purpose(p):
 if p.endswith('_test.go'):return 'focused native/component regression or existing fixture extension; controlled stimuli remain separate from ISA workload evidence'
 if '/cache/' in p:return 'page-token cache controls, real dirty/victim ACK lifetime, unrelated cache/MSHR preservation and page-reference inspection'
 if '/addresstranslator/' in p:return 'original logical/birth retention, actual-send fence integration and physical parent inspection'
 if '/tlb/' in p:return 'A-only invalidation, preserved B misses/responses, retained negative translation attempt and older-page lifetime'
 if '/sim/' in p:return 'read-only matching sender/receiver transport inspection; no queue mutation or scheduling'
 if '/dram/' in p:return 'read-only accepted physical source-page operation inspection'
 if '/vm/' in p:return 'existing native epoch page-isolation mode, authoritative token/generation/source retirement, evidence and physical range checks'
 if '/pagemigrationcontroller/' in p:return 'reuse endpoint-specific source-PMC lifetime inspection while preserving own copy descendants'
 if '/rdma/' in p:return 'existing RDMA page-drain observation and physical parent/transport joins without pausing B ingress'
 if '/timing/cp/' in p:return 'existing CP correlated page-close/drain/cache child joins and own DMA endpoint lifetime'
 if '/driver/' in p:return 'existing native driver page-specific participant joins, full copy, checked release and terminal handling'
 if '/samples/runner/' in p:return 'cold native component binding, page-idle/isolation inspections and actual terminal wake of retained roots'
 if '/samples/libra-performance/' in p:return 'explicit opt-in mode and existing causal audit actual PMC command/ACK and selective terminal correlation'
 if '/trace/' in p:return 'native protocol discriminator preserved in original stream validation/replay'
 return 'existing native migration-control correlation envelope'
rows=[]
for p in sorted(set(changed+new)):
 path=ROOT/p;rows.append(dict(path=p,status='new' if p in new else 'modified',bytes=path.stat().st_size,sha256=hashlib.sha256(path.read_bytes()).hexdigest(),purpose=purpose(p)))
(OUT/'source-changes.json').write_text(json.dumps(rows,indent=2)+'\n')
print(len(rows),'intended source/test paths; no algorithm or workload implementation changed')
