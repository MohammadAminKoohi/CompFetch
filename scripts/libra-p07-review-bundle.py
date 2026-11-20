#!/usr/bin/env python3
"""Build a deterministic, bounded P7 source/evidence review ZIP; no simulator work."""
import argparse
import hashlib
import json
from pathlib import Path
import subprocess
import zipfile

ROOT = Path(__file__).resolve().parents[1]
BASE = '819781cb005fec69cde931134d7c4480c3a25d46'


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument('--cohort', required=True)
    ap.add_argument('--summary', required=True)
    ap.add_argument('--out', required=True, help='New ZIP destination')
    ap.add_argument('--checkpoint', default='', help='Verified P7 commit; empty means reviewed uncommitted candidate')
    ap.add_argument('--include-design', action='store_true')
    args = ap.parse_args()
    cohort, summary, out = Path(args.cohort).resolve(), Path(args.summary).resolve(), Path(args.out).resolve()
    if out.exists(): ap.error('ZIP exists; preserve prior bundle')
    data = {}
    def shared_text(b):
        return b.decode().replace(str(ROOT), '<PROJECT_ROOT>').replace('/home/ali/go', '<GOPATH>').encode()
    def add(name, path, redact=False):
        b = Path(path).read_bytes()
        if len(b) > 2*1024*1024: raise ValueError(f'oversized review input: {path}')
        data[name] = shared_text(b) if redact else b
    def git(*a): return subprocess.check_output(['git', *a], cwd=ROOT)
    intended = json.loads((ROOT/'results/libra/p07/source-inventory.json').read_text())
    paths = [v['path'] for v in intended] + ['mgpusim/research/libra/replay/shadow_integrity_review_test.go', 'scripts/libra-p07-review-bundle.py', 'docs/libra/07A-phase7-independent-review.md', 'LIBRA_PHASE7_CODEX_INSTRUCTIONS.md', 'LIBRA_P7_REVIEW_AND_NEXT_CODEX.md']
    paths = sorted(set(p for p in paths if (ROOT/p).is_file()))
    if args.checkpoint:
        data['p7-source.patch'] = shared_text(git('diff', '--binary', BASE, args.checkpoint, '--', *paths))
    else:
        patch = git('diff', '--binary', BASE, '--', *paths)
        tracked = set(git('ls-files').decode().splitlines())
        for p in paths:
            if p not in tracked:
                r = subprocess.run(['git','diff','--no-index','--','/dev/null',p], cwd=ROOT, stdout=subprocess.PIPE)
                if r.returncode not in (0,1): raise RuntimeError('patch generation failed')
                patch += r.stdout
        data['p7-source.patch'] = shared_text(patch)
    source = set(paths)
    for base in ['mgpusim/research/libra','mgpusim/samples/libra-trace']:
        source.update(str(p.relative_to(ROOT)) for p in (ROOT/base).rglob('*.go') if 'arch_experimental' not in p.name)
    source.update(['akita/mem/vm/'+p for p in ['protocol.go','pagetable.go','observation.go','mmu/mmu.go','tlb/tlb.go','addresstranslator/addresstranslator.go','mmu/migration_repair_test.go','tlb/response_repair_test.go']])
    source.update(['mgpusim/driver/'+p for p in ['driver.go','memoryinspection.go','internal/memoryallocator.go','internal/device.go','internal/devicememstateinterface.go','internal/allocation_repair_test.go']])
    source.update(['mgpusim/samples/runner/'+p for p in ['platform.go','timingplatform.go','r9nanobuilder.go','shaderarray.go']])
    source.update(['mgpusim/go.mod','mgpusim/go.sum','akita/go.mod','akita/go.sum','LIBRA_CODEX_ROADMAP.md'])
    for p in sorted(source):
        if (ROOT/p).is_file(): add('source/'+p, ROOT/p)
    docs = ['02R-memory-repairs.md','03-event-schema.md','04-mmp-spec.md','05-component-contract.md','05-ppc-spec.md','06-replay-contract.md','06-integration-readiness.md','06-checkpoint.md','07-shadow-contract.md','07-shadow-integration.md','07-architecture-action-plan.md','07A-phase7-independent-review.md','STATUS.md']
    if args.include_design:
        docs += ['07A-fault-visibility-contract.md','07A-architecture-test-matrix.md','07A-implementation-order.md']
    for name in docs:
        if (ROOT/'docs/libra'/name).is_file(): add('docs/'+name,ROOT/'docs/libra'/name)
    for name in ['commands.json','source-hashes.json','akita-all.log','mgpusim-all.log','all-shadow.log','previous-phases.log','repairs.log','focused-race.log','original-fir-2.log','original-fir-4.log']:
        add('evidence/'+name,cohort/name,redact=True)
    for p in sorted(summary.iterdir()):
        if p.is_file(): add('summary/'+p.name,p,redact=True)
    for name in ['integrity-before.log','integrity-after.log','integrity-repeat-race.log']:
        p=ROOT/'results/libra/p07-review'/name
        if p.is_file():add('evidence/'+name,p,redact=True)
    for label,test in [('native','TestP7S06StockTrigger'),('controlled-positive','TestP7S10SharedPageActualPrediction_2')]:
        for name in ['trace.jsonl','frames.jsonl','audit.jsonl','capture.json','config.json','shadow.json','physical.json','parity.json']:
            add('captures/'+label+'/'+name,cohort/'all-shadow'/test/name)
    data['git-status.txt']=shared_text(git('status','--short','--untracked-files=normal'))
    data['git-diff-stat.txt']=shared_text(git('diff','--stat',BASE,args.checkpoint) if args.checkpoint else git('diff','--stat',BASE))
    data['git-log.txt']=git('log','-3','--format=%H %P %s')
    data['revisions.json']=json.dumps({'base':BASE,'p7_checkpoint':args.checkpoint or None,'candidate_uncommitted':not bool(args.checkpoint),'one_git_root_owns_akita_and_mgpusim':True,'local_akita_requirement':'v3.0.0-alpha.31','local_replace':'../akita','source_revision_note':'P7 code and bounded review repair; design appendix is uncommitted if present'},indent=2).encode()+b'\n'
    data['README.md']=b'''# Compact P7 review bundle

This is source/evidence for independent review, not a complete simulator checkout.
P3 remains PARTIAL; no genuine far faults, active prefetches or paper speedups.
The controlled-positive capture contains explicitly synthetic counts/capacity/cost
and logical triggers. Its predictions reach the original PPC; nothing executes.
The native capture uses the existing demand migration protocol, not LIBRA action.

1. Run `python3 verify-bundle.py` here to verify every SHA256 and payload size.
2. Inspect revisions.json and p7-source.patch for checkpoint lineage and changes.
3. Read docs/07A-phase7-independent-review.md, summary/, and evidence/commands.json.
4. Check the complete small captures with the strict P3 parser and P6
   VerifyShadowFiles in a matching full checkout. They are byte-for-byte copies;
   their capture.json binds the exact trace and causal frames.
5. Reproduce the complete 46-command cohort using scripts/libra-phase7.py and
   scripts/libra-phase7-report.py in that checkout with its local Akita dependency.

Full module-suite/FIR/raw repeatability/negative-case logs are real retained runs.
<PROJECT_ROOT>/<GOPATH> in shared command/log copies replace unnecessary private
absolute roots only; replace these tokens with your local paths to rerun commands.
Capture identities, bytes, units, timestamps and source linkage are unchanged.
Manifest hashes cover the shared copies, not the original redacted metadata.
No ZIPs, PDFs, HSACO/binaries, downloaded dependencies, caches or large BFS traces
are included. Source support files are included to inspect the actual connection;
embedded kernel assets and the remaining simulator tree are needed to build it.
Design documents, if included, are proposals only; quarantined future tests do
not implement a new fault or mapping mechanism. No architecture changes approved.
'''
    data['verify-bundle.py']=b'''from pathlib import Path
import hashlib,json
r=Path(__file__).resolve().parent
m=json.loads((r/'manifest.json').read_text())
for p,v in m.items():
 b=(r/p).read_bytes()
 assert len(b)==v['bytes'] and hashlib.sha256(b).hexdigest()==v['sha256'],p
print('PASS:',len(m),'review artifacts match SHA256 and size')
'''
    data['manifest.json']=json.dumps({p:{'bytes':len(b),'sha256':hashlib.sha256(b).hexdigest()} for p,b in sorted(data.items())},indent=2).encode()+b'\n'
    out.parent.mkdir(parents=True,exist_ok=True)
    with zipfile.ZipFile(out,'x',zipfile.ZIP_DEFLATED,compresslevel=9) as z:
        for p,b in sorted(data.items()):
            info=zipfile.ZipInfo(p,date_time=(1980,1,1,0,0,0));info.compress_type=zipfile.ZIP_DEFLATED;info.external_attr=0o100644<<16
            z.writestr(info,b,compress_type=zipfile.ZIP_DEFLATED,compresslevel=9)
    with zipfile.ZipFile(out) as z:
        assert z.testzip() is None
        for p,v in json.loads(z.read('manifest.json')).items():
            b=z.read(p);assert len(b)==v['bytes'] and hashlib.sha256(b).hexdigest()==v['sha256']
    assert out.stat().st_size<20*1024*1024,'review archive exceeds20MiB'
    print(json.dumps({'path':str(out.relative_to(ROOT)),'bytes':out.stat().st_size,'sha256':hashlib.sha256(out.read_bytes()).hexdigest(),'entries':len(data)},indent=2))


if __name__=='__main__':main()
