import unittest
from copy import deepcopy
from analyze_large import compare
from run_large import names


class LargeAnalysis(unittest.TestCase):
    def test_names(self):
        self.assertEqual(len(names()),24)
        self.assertEqual(len(set(names())),24)

    def test_matched_budget_and_work(self):
        raw=dict(Options=dict(Name='large-raw-off',Mode='raw',AvailableVRAM=1114112,Frames=10,
                             Trace=[0,1],StridePrefetch=False,LinkGBps=.25,ConsumerRounds=0),
                 DestinationAllocatedVRAM=1048576,WorkingSetBytes=4194304,
                 ApplicationUS=100,SourcePages=2,Evictions=0,Source=dict(LinkBytes=100),
                 Destination=dict(LinkBytes=10),PCIeDeclaredBytes=200,
                 HBM=dict(ReadBytes=100,WriteBytes=100),PrefetchIssued=0,PrefetchLate=0)
        codec=deepcopy(raw)
        codec['Options'].update(Name='large-zero-off',Mode='zero',Frames=2)
        codec['ApplicationUS']=50
        self.assertEqual(compare(raw,codec)['Speedup'],2)
        codec['DestinationAllocatedVRAM']+=65536
        with self.assertRaises(AssertionError): compare(raw,codec)
        codec=deepcopy(raw);codec['Options']['ConsumerRounds']=8192
        with self.assertRaises(AssertionError): compare(raw,codec)


if __name__=='__main__':
    unittest.main()
