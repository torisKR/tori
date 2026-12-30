"""Deterministic Linux /proc measurement contract; no Alma or network needed."""
import tempfile
from pathlib import Path
import unittest
from unittest.mock import patch

from resource_sample import Proc, Inconclusive, parse_stat, tree_from, summarize, evaluate, snapshot, observe


def proc(pid, parent=0, start=1, own=0, reaped=0, rss=5, state='S'):
    return Proc(pid, parent, start, own, reaped, rss, state)


def stat(pid, ppid=0, name='a ) tricky\nprocess ( name', state='S', utime=8, stime=12, cutime=2, cstime=3, start=123, rss=26):
    # 22 fields from /proc/PID/stat field 3 (state) through field 24 (rss).
    vals = [state] + ['0']*21
    for idx, val in {1:ppid, 11:utime, 12:stime, 13:cutime, 14:cstime, 19:start, 21:rss}.items():
        vals[idx] = str(val)
    return f'{pid} ({name}) '+ ' '.join(vals)+'\n'


class Parse(unittest.TestCase):
    def test_parentheses_and_newlines_in_command(self):
        self.assertEqual(parse_stat(stat(41, 1), expected_pid=41), proc(41, 1, 123, 20, 5, 26))

    def test_wrong_pid_fails(self):
        with self.assertRaises(Inconclusive):
            parse_stat(stat(41), expected_pid=42)

    def test_malformed_stat_fails(self):
        for contents in ('41 (hi) S 3', 'garbage', stat(41,rss=-1), stat(41,utime=-1,stime=0)):
            with self.subTest(contents=contents):
                with self.assertRaises(Inconclusive):
                    parse_stat(contents, expected_pid=41)


class Tree(unittest.TestCase):
    def test_descendants_not_siblings(self):
        processes={p.pid:p for p in (proc(1),proc(10,1),proc(11,10),proc(12,11),proc(20,1),proc(21,20))}
        self.assertEqual(set(tree_from(processes,10)),{10,11,12})

    def test_missing_or_zombie_root_inconclusive(self):
        for processes in ({}, {10:proc(10,state='Z')}):
            with self.assertRaises(Inconclusive):tree_from(processes,10)

    def test_reused_parent_pid_inconsistent(self):
        with self.assertRaises(Inconclusive):
            tree_from({10:proc(10,start=12),11:proc(11,10,start=5)},10)


class Summary(unittest.TestCase):
    def sm(self, *entries):
        return summarize(iter(entries), root_pid=10, hz=100, page_size=4096)

    def test_cpu_across_entire_tree_and_peak_summed_rss(self):
        r = self.sm((1,{10:proc(10,own=10,rss=4),11:proc(11,10,own=20,rss=7)}),
                    (2,{10:proc(10,own=30,rss=3),11:proc(11,10,own=50,rss=11)}),
                    (3,{10:proc(10,own=50,rss=3),11:proc(11,10,own=70,rss=2)}))
        self.assertEqual(r['observed_peak_descendants'],1)
        self.assertAlmostEqual(r['cpu_percent_one_core'],45.0)
        self.assertEqual(r['observed_peak_summed_rss_bytes'],14*4096)
        self.assertEqual(r['observed_last_summed_rss_bytes'],5*4096)
        self.assertEqual(r['samples'],3)
        self.assertEqual(r['duration_seconds'],2)
        self.assertEqual(r['target_pid'],10)
        self.assertEqual(r['target_start_ticks'],1)
        self.assertEqual(r['clock_ticks_per_second'],100)
        self.assertEqual(r['page_size_bytes'],4096)

    def test_cpu_can_exceed_one_core(self):
        r=self.sm((1,{10:proc(10)}),(2,{10:proc(10,own=350)}))
        self.assertEqual(r['cpu_percent_one_core'],350.0)

    def test_process_appearance_disappearance_or_reuse_inconclusive(self):
        base={10:proc(10),11:proc(11,10)}
        for next_ in ({10:proc(10)}, {**base,12:proc(12,10)}, {10:proc(10,start=2),11:proc(11,10)}, {10:proc(10),11:proc(11,10,start=2)}):
            with self.subTest(next_=next_):
                with self.assertRaises(Inconclusive):self.sm((1,base),(2,next_))

    def test_reaped_child_cpu_change_inconclusive(self):
        with self.assertRaises(Inconclusive):self.sm((1,{10:proc(10)}),(2,{10:proc(10,reaped=2)}))

    def test_counter_regression_inconclusive(self):
        with self.assertRaises(Inconclusive):self.sm((1,{10:proc(10,own=2)}),(2,{10:proc(10,own=1)}))

    def test_zombie_process_inconclusive(self):
        with self.assertRaises(Inconclusive):self.sm((1,{10:proc(10)}),(2,{10:proc(10,state='Z')}))

    def test_same_time_and_only_one_sample_inconclusive(self):
        for entries in (((1,{10:proc(10)}),), ((1,{10:proc(10)}),(1,{10:proc(10)}))):
            with self.assertRaises(Inconclusive): self.sm(*entries)

    def test_budget_equality_is_allowed_and_excess_fails(self):
        r=self.sm((1,{10:proc(10,rss=256)}),(2,{10:proc(10,own=1,rss=256)}))
        self.assertEqual(evaluate(r,max_cpu_percent=1,max_rss_mib=1,max_descendants=0),[])
        self.assertEqual(evaluate(r,max_cpu_percent=0,max_rss_mib=0.5,max_descendants=0),['cpu','rss'])
        r2=self.sm((1,{10:proc(10),11:proc(11,10)}),(2,{10:proc(10),11:proc(11,10)}))
        self.assertEqual(evaluate(r2,max_cpu_percent=None,max_rss_mib=None,max_descendants=0),['descendants'])


class Entrypoint(unittest.TestCase):
    def test_snapshot_descendants_and_missing_pid(self):
        with tempfile.TemporaryDirectory() as path:
            base=Path(path)
            for pid,parent in ((1,0),(10,1),(11,10),(20,1)):
                dir_=base/str(pid);dir_.mkdir();(dir_/'stat').write_text(stat(pid,ppid=parent))
            self.assertEqual(set(snapshot(10,base)),{10,11})
            with self.assertRaises(Inconclusive):snapshot(99,base)

    def test_duration_measured_after_first_snapshot(self):
        # A slow first scan must not eat the requested sampling interval.
        tree={10:proc(10)}
        clock=[0.0]
        def scan(_):
            clock[0]+=0.55
            return tree
        def sleep(n):
            clock[0]+=n
        with patch('resource_sample.snapshot', side_effect=scan), patch('resource_sample.time.monotonic', side_effect=lambda:clock[0]), patch('resource_sample.time.sleep',side_effect=sleep), patch('resource_sample.os.getpid',return_value=99):
            # The requested 1-second window starts when the first scan completes.
            points=list(observe(10,1.0,0.1))
            self.assertGreaterEqual(points[-1][0]-points[0][0],1.0)


if __name__=='__main__':unittest.main()
