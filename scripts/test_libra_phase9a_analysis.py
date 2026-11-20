"""Accounting regressions: no synthetic policy or simulator behavior."""
import gzip, json, tempfile, unittest
from importlib.machinery import SourceFileLoader
from pathlib import Path

a = SourceFileLoader('p9a_analysis', str(Path(__file__).with_name('libra-phase9a-analyze.py'))).load_module()


class Accounting(unittest.TestCase):
    def test_overlapping_services_are_not_added_to_wall_time(self):
        spans = [(0,10),(5,15),(15,20),(30,31)]
        self.assertEqual(a.duration(spans),21)
        self.assertEqual(a.overlap(spans,[(8,12),(10,18),(31,32)]),10)
        self.assertEqual(a.overlap([(0,1)],[(1,2)]),0)
        with self.assertRaises(AssertionError):a.duration([(2,1)])

    def test_role_is_not_a_timeliness_inference(self):
        self.assertFalse(a.classify(True,15,10)['complete_before_first_demand'])
        self.assertEqual(a.classify(True,15,10)['role'],'speculative')
        self.assertTrue(a.classify(False,5,10)['complete_before_first_demand'])
        self.assertFalse(a.classify(True,10,10)['complete_before_first_demand'])
        self.assertIsNone(a.classify(True,10,None)['complete_before_first_demand'])

    def test_disjoint_runtime_reconciles_full_boundary(self):
        r={'metrics':{'Kernels':[{'BeginNS':10,'EndNS':20},{'BeginNS':30,'EndNS':40}]},'workload_end_ns':50}
        self.assertEqual(a.runtime(r),dict(before_first_kernel_ns=10,kernel_service_sum_ns=20,inter_kernel_gaps_ns=10,final_output_tail_ns=10))
        r['metrics']['Kernels'][1]['BeginNS']=19
        with self.assertRaises(AssertionError):a.runtime(r)

    def test_original_demand_not_restart_is_used_for_lateness(self):
        with tempfile.TemporaryDirectory() as temp:
            d=Path(temp)
            r={'metrics':{'Kernels':[{'BeginNS':0,'EndNS':100}]},'cu_completed_logical_requests':3}
            (d/'run.json').write_text(json.dumps(r))
            common=dict(GPU=2,VA=4096,Bytes=64,Path='vector',OwnerAtCompletion=2,EndNS=80)
            rows=[dict(common,ID='original',StartNS=10,Completions=0,ReplayedAs='retry',Replaces=''),
                  dict(common,ID='retry',StartNS=70,Completions=1,ReplayedAs='',Replaces='original')]
            # Identical scalar loads cannot be falsely paired by arrival order.
            for i in range(2):rows.append(dict(common,ID='scalar'+str(i),Path='scalar',StartNS=5+i,Completions=1,Replaces='',ReplayedAs=''))
            with gzip.open(d/'requests.jsonl.gz','wt') as f:
                for row in rows:f.write(json.dumps(row)+'\n')
            qs,paired=a.logical(d)
            self.assertEqual(len(qs),3);self.assertEqual(len(paired),1)
            q=next(iter(paired.values()))
            self.assertEqual(q['OriginalID'],'original');self.assertEqual(q['OriginalStartNS'],10)
            self.assertFalse(a.classify(True,50,q['OriginalStartNS'])['complete_before_first_demand'])
            self.assertTrue(a.classify(True,50,q['StartNS'])['complete_before_first_demand'])


if __name__=='__main__':unittest.main()
