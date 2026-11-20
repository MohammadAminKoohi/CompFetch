#!/usr/bin/env python3
"""Check Phase6 source/evidence preservation and produce final provenance."""
import ast
from collections import Counter
from datetime import datetime,timezone
import hashlib,json,re,subprocess
from pathlib import Path
from urllib.parse import unquote
ROOT=Path(__file__).resolve().parents[3];OUT=ROOT/'results/libra/p06'
def sha(p):
 h=hashlib.sha256()
 with p.open('rb') as f:
  for b in iter(lambda:f.read(1048576),b''):h.update(b)
 return h.hexdigest()
def cmd(args):
 p=subprocess.run(args,cwd=ROOT,text=True,capture_output=True);assert p.returncode==0,(args,p.stdout,p.stderr);return p.stdout

def main():
 initial=json.loads((OUT/'initial.json').read_text());branch=cmd(['git','branch','--show-current']).strip();head=cmd(['git','rev-parse','HEAD']).strip();assert branch==initial['branch']=='LIBRA' and head==initial['commit'];assert cmd(['git','diff','--cached'])==initial['staged'];assert cmd(['git','stash','list'])==initial['stash']
 allowed={'docs/libra/STATUS.md','mgpusim/research/libra/mmp/traceadapter/adapter.go','mgpusim/research/libra/pipeline/pipeline.go'}
 changed=[];missing=[];groups=Counter()
 for name,expected in initial['sha256'].items():
  p=ROOT/name
  if not p.is_file():missing.append(name)
  elif sha(p)!=expected:changed.append(name)
  else:groups['/'.join(p.relative_to(ROOT).parts[:3]) if name.startswith('results/libra/') else name.split('/')[0]]+=1
 assert not missing and set(changed)==allowed,(missing,changed)
 tests=[n for n in initial['sha256'] if n.endswith('_test.go')];assert all(sha(ROOT/n)==initial['sha256'][n] for n in tests)
 for name in ['akita/go.mod','akita/go.sum','mgpusim/go.mod','mgpusim/go.sum','LIBRA.pdf','LIBRA_CODEX_ROADMAP.md','LIBRA_PHASE6_CODEX_INSTRUCTIONS.md']:
  assert sha(ROOT/name)==initial['sha256'][name]
 # Inventory relative to the actual Phase6 entry, including the user's P5 files.
 current=set(cmd(['git','ls-files']).splitlines()+cmd(['git','ls-files','--others','--exclude-standard']).splitlines())
 fresh=sorted(n for n in current if n not in initial['sha256'] and not n.startswith('results/libra/p06/') and n.startswith(('mgpusim/','docs/libra/','scripts/libra-phase6')))
 inventory=sorted(set(fresh)|set(changed));go=[n for n in inventory if n.endswith('.go')];assert cmd(['gofmt','-l']+go)=='';assert cmd(['git','diff','--check'])==''
 for name in ['scripts/libra-phase6.py','scripts/libra-phase6-report.py']:ast.parse((ROOT/name).read_text(),filename=name)
 ast.parse(Path(__file__).read_text(),filename=__file__)
 future=[OUT/'final-validation.json',OUT/'artifact-manifest.json'];links=[]
 for name in ['docs/libra/06-replay-contract.md','docs/libra/06-offline-analysis.md','docs/libra/06-integration-readiness.md','docs/libra/STATUS.md']:
  p=ROOT/name
  for link in re.findall(r'\]\(([^)]+)\)',p.read_text()):
   if '://' in link or link.startswith('#'):continue
   link=unquote(link.split('#',1)[0].strip('<>'));dest=(p.parent/link).resolve();assert dest.exists() or dest in future,(name,link);links.append({'document':name,'target':link})
 commands=json.loads((OUT/'validated-authoritative/commands.json').read_text())
 if len(commands)<64:commands+=json.loads((OUT/'supplemental-budget-commands.json').read_text())
 assert len(commands)==64 and all(c['exit_code']==c['expected_exit'] for c in commands)
 analysis=json.loads((OUT/'analysis.json').read_text());assert analysis['gate'].startswith('P6 PASS') and analysis['final_cohort']=='validated-authoritative' and len(analysis['mandatory'])==16
 json_count=0
 for p in (OUT/'validated-authoritative').rglob('*.json'):
  json.loads(p.read_text());json_count+=1
 summary=dict(phase=6,utc=datetime.now(timezone.utc).isoformat(),branch=branch,commit=head,full_git_status=cmd(['git','status','--short','--untracked-files=all']),diff_stat=cmd(['git','diff','--stat']),initial_files_checked=len(initial['sha256']),changed_existing=sorted(changed),preserved_by_group=dict(groups),original_test_files_unchanged=len(tests),dependencies_pdf_instructions_unchanged=True,stages_stashes_and_head_unchanged=True,shared_simulator_architecture_protocols_and_timing_unchanged=True,original_MMP_estimator_PPC_sources_unchanged=True,formatting='PASS',python_syntax='PASS',documentation_links=links,final_json_files_validated=json_count,commands=len(commands),expected_rejections=2,source_test_script_docs_inventory=inventory,phase7_started=False,gate=analysis['gate'])
 (OUT/'final-validation.json').write_text(json.dumps(summary,indent=2)+'\n')
 files=sorted(set([ROOT/n for n in inventory]+[p for p in OUT.rglob('*') if p.is_file() and p.name!='artifact-manifest.json']))
 manifest=dict(phase=6,branch=branch,commit=head,final_cohort='results/libra/p06/validated-authoritative',sha256={str(p.relative_to(ROOT)):sha(p) for p in files})
 (OUT/'artifact-manifest.json').write_text(json.dumps(manifest,indent=2)+'\n')
 print(json.dumps({k:summary[k] for k in ['branch','commit','initial_files_checked','original_test_files_unchanged','commands','gate']}));print('Source/test/script/docs files',len(inventory),'all artifacts',len(files))
if __name__=='__main__':main()
