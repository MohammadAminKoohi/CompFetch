"""Boundary checks for P8R's small analytical functions, not simulator tests."""
import importlib.util
from pathlib import Path
import unittest

spec=importlib.util.spec_from_file_location('analysis',Path(__file__).with_name('libra-phase8r-analyze.py'))
a=importlib.util.module_from_spec(spec)
spec.loader.exec_module(a)


class SensitivityTests(unittest.TestCase):
    def test_strict_original_equation(self):
        self.assertFalse(a.equation2(370,740,1,3))
        self.assertTrue(a.equation2(370,740,1,4))
        self.assertFalse(a.equation2(370,740,4,1))

    def test_remaining_observations_at_boundary(self):
        self.assertEqual(a.remaining([1,2,3],2),2)
        self.assertEqual(a.remaining([1,2,3],4),0)

    def test_queue_never_uses_future_arrival_for_batch(self):
        self.assertEqual(a.service_queue([0,10,100],20,16),[20,40,120])

    def test_batch_only_already_waiting(self):
        self.assertEqual(a.service_queue([0,1,2,100],20,16),[20,40,40,120])

    def test_serialization_is_work_not_runtime(self):
        self.assertEqual(a.service_queue([0,0,0],100),[100,200,300])
        self.assertEqual(a.service_queue([0,0,0],100,16),[100,100,100])

    def test_empty_and_identical_runs(self):
        self.assertEqual(a.service_queue([],100),[])
        self.assertEqual(a.service_queue([1,2,100],32),a.service_queue([1,2,100],32))


if __name__=='__main__':unittest.main()
