#!/usr/bin/env python3
"""Test-only overlay of the sealed pre-fix adapter. Never edits production files."""
import hashlib,json,os,subprocess,tempfile
from pathlib import Path
ROOT=Path(__file__).resolve().parents[3];OUT=Path(__file__).resolve().parent
name='mgpusim/research/libra/pipeline/gpupagecounter.go'
old=OUT/'before-owner-fanout/source-before'/name
seal=json.loads((OUT/'before-owner-fanout/freeze.json').read_text())
assert hashlib.sha256(old.read_bytes()).hexdigest()==seal['sources'][name]
with tempfile.TemporaryDirectory(prefix='libra-p10n-owner-overlay-') as tmp:
 p=Path(tmp)/'overlay.json';p.write_text(json.dumps({'Replace':{str(ROOT/name):str(old)}}))
 cmd=['go','test','-overlay',str(p),'-p=1','-mod=readonly','-count=1','-run','^TestP10NGPUOwnerReportWithUnknownObserverWay$','./research/libra/pipeline']
 r=subprocess.run(cmd,cwd=ROOT/'mgpusim',env=dict(os.environ,GOCACHE='/tmp/libra-phase0-go-cache',GOTOOLCHAIN='local',GOMAXPROCS='2'),capture_output=True,text=True)
 (OUT/'failing-first-owner-fanout-reproduced.log').write_text(r.stdout+r.stderr)
 assert r.returncode==1 and 'real shared GPU-page owner report stranded' in r.stdout
 (OUT/'failing-first-owner-fanout-reproduced.json').write_text(json.dumps(dict(argv=cmd,expected_exit=1,exit_code=r.returncode,production_overlay_sha256=seal['sources'][name],source='sealed pre-fix adapter; current positive regression test; no production mutation'),indent=2)+'\n')
 print('failing-first requirement reproduced against exact sealed pre-fix adapter')
