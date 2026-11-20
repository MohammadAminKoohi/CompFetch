import copy
import unittest
from analyze_costs import row


class CostValidation(unittest.TestCase):
    def test_accounting_rejects_corrupt_record(self):
        result = dict(Verified=True, Protocol='gpu-demand-paging-v3',
                      Options=dict(Trace=[0], Name='test', Mode='raw', DedicatedHelperCUs=False),
                      PageTimings=[dict(Begin=10, Ready=30, ConsumeBegin=40, ConsumeEnd=100)],
                      AcquireCycles=20, PrefetchPublishCycles=10, ConsumeCycles=60,
                      ApplicationUS=1, Source=dict(LinkBytes=10), Destination=dict(LinkBytes=5),
                      DestinationAllocatedVRAM=65536, SourceHelperTimings=None, DestinationHelperTimings=None)
        self.assertEqual(row(result)['WireBytes'], 15)
        bad = copy.deepcopy(result)
        bad['AcquireCycles'] += 1
        with self.assertRaises(AssertionError):
            row(bad)
        bad = copy.deepcopy(result)
        bad['PageTimings'][0]['Ready'] = 1
        with self.assertRaises(AssertionError):
            row(bad)


if __name__ == '__main__':
    unittest.main()
