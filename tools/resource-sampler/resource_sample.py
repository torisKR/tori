"""Read-only Linux process-tree sampler for stable, settled idle windows.

A CPU percentage uses one logical core as 100%. RSS sums per-process resident
pages (including shared pages more than once). This is sampled evidence, not a
complete process accounting or a replacement for cgroup metrics. Short-lived
children, processes outside this tree, and events between scans can be missed.
Confirm the target PID independently before starting.
"""
import argparse
from collections import defaultdict
from dataclasses import dataclass
import json
import math
import os
from pathlib import Path
import sys
import time


class Inconclusive(Exception):
    """The observation cannot support a definite budget verdict."""


@dataclass(frozen=True)
class Proc:
    pid: int
    parent: int
    start: int
    own: int
    reaped: int
    rss: int
    state: str


def parse_stat(contents: str, expected_pid: int) -> Proc:
    try:
        # comm can contain spaces, parentheses and newlines. Parse from the
        # last ') ' separator; no command name is returned or persisted.
        cut = contents.rfind(') ')
        op = contents.find(' (')
        if op < 0 or cut <= op:
            raise ValueError
        pid = int(contents[:op])
        f = contents[cut + 2:].split()
        parent, utime, stime, cutime, cstime, start, rss = map(int, (f[1], f[11], f[12], f[13], f[14], f[19], f[21]))
        if pid != expected_pid or pid <= 0 or min(parent, utime, stime, cutime, cstime, start, rss) < 0 or len(f[0]) != 1:
            raise ValueError
        return Proc(pid, parent, start, utime + stime, cutime + cstime, rss, f[0])
    except (IndexError, ValueError):
        raise Inconclusive('malformed or inconsistent /proc stat record') from None


def tree_from(processes, root_pid):
    root = processes.get(root_pid)
    if root is None:
        raise Inconclusive('target PID missing from observation')
    children = defaultdict(list)
    for p in processes.values():
        children[p.parent].append(p)
    result = {}
    todo = [root]
    while todo:
        p = todo.pop()
        if p.pid in result or p.state in {'Z','X','x'}:
            raise Inconclusive('cyclic or non-live process tree')
        result[p.pid] = p
        for child in children[p.pid]:
            if child.start < p.start:
                raise Inconclusive('inconsistent parent and child identities')
            todo.append(child)
    return result


def snapshot(root_pid, proc_dir=Path('/proc')):
    records = {}
    def read(pid):
        try:
            data = (proc_dir / str(pid) / 'stat').read_bytes()
        except (FileNotFoundError, ProcessLookupError):
            return None  # normal race with an unrelated exiting PID
        except OSError:
            raise Inconclusive('cannot read complete process list') from None
        return parse_stat(data.decode('utf-8', 'surrogateescape'), pid)
    before = read(root_pid)
    if before is None:
        raise Inconclusive('target PID not visible')
    try:
        entries = list(proc_dir.iterdir())
    except OSError:
        raise Inconclusive('cannot enumerate /proc') from None
    for path in entries:
        if path.name.isascii() and path.name.isdecimal():
            p = read(int(path.name))
            if p is not None:
                records[p.pid] = p
    after = read(root_pid)
    if after is None or root_pid not in records or not (before.start == after.start == records[root_pid].start):
        raise Inconclusive('target PID exited or was reused during scan')
    return tree_from(records, root_pid)


def summarize(samples, root_pid, hz, page_size):
    first_time = previous_time = None
    previous = None
    cpu_ticks = count = peak_children = peak_rss = first_rss = last_rss = 0
    for timestamp, tree in samples:
        if not math.isfinite(timestamp) or root_pid not in tree or any(p.state in {'Z','X','x'} for p in tree.values()):
            raise Inconclusive('missing live process or invalid sample time')
        rss = sum(p.rss for p in tree.values()) * page_size
        if previous is None:
            first_time = timestamp
            first_rss = rss
        else:
            if timestamp <= previous_time or set(tree) != set(previous):
                raise Inconclusive('sample time regressed or process membership changed')
            for pid, p in tree.items():
                old = previous[pid]
                if (p.start, p.parent) != (old.start, old.parent) or p.own < old.own or p.reaped != old.reaped:
                    raise Inconclusive('process identity, CPU counters or reaped child CPU changed')
                cpu_ticks += p.own - old.own
        previous, previous_time = tree, timestamp
        count += 1
        peak_children = max(peak_children, len(tree) - 1)
        peak_rss = max(peak_rss, rss)
        last_rss = rss
    if count < 2:
        raise Inconclusive('need at least two valid samples')
    duration = previous_time - first_time
    return {
        'target_pid': root_pid,
        'target_start_ticks': previous[root_pid].start,
        'clock_ticks_per_second': hz,
        'page_size_bytes': page_size,
        'duration_seconds': duration,
        'samples': count,
        'cpu_percent_one_core': 100 * cpu_ticks / hz / duration,
        'observed_peak_descendants': peak_children,
        'observed_first_summed_rss_bytes': first_rss,
        'observed_peak_summed_rss_bytes': peak_rss,
        'observed_last_summed_rss_bytes': last_rss,
    }


def evaluate(report, max_cpu_percent, max_rss_mib, max_descendants):
    failures = []
    if max_cpu_percent is not None and report['cpu_percent_one_core'] > max_cpu_percent:
        failures.append('cpu')
    if max_rss_mib is not None and report['observed_peak_summed_rss_bytes'] > max_rss_mib * (1024 ** 2):
        failures.append('rss')
    if max_descendants is not None and report['observed_peak_descendants'] > max_descendants:
        failures.append('descendants')
    return failures


def observe(root_pid, duration, interval):
    start = None
    while True:
        tree = snapshot(root_pid)
        now = time.monotonic()
        if start is None:
            start = now
        if os.getpid() in tree:
            raise Inconclusive('sampler is inside target process tree; run separately')
        yield now, tree
        if now - start >= duration:
            return
        time.sleep(min(interval, max(0, duration - (now - start))))


def nonnegative_float(value):
    try:
        n = float(value)
    except ValueError:
        raise argparse.ArgumentTypeError('expected a finite nonnegative number') from None
    if not math.isfinite(n) or n < 0:
        raise argparse.ArgumentTypeError('expected a finite nonnegative number')
    return n


def nonnegative_int(value):
    try:
        n = int(value)
    except ValueError:
        raise argparse.ArgumentTypeError('expected nonnegative integer') from None
    if n < 0:
        raise argparse.ArgumentTypeError('expected nonnegative integer')
    return n


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--pid', type=nonnegative_int, required=True, help='settled target process PID; observer never sends signals')
    parser.add_argument('--duration', type=nonnegative_float, default=10.0, help='requested sample window seconds (1–600)')
    parser.add_argument('--interval', type=nonnegative_float, default=0.5, help='sample interval seconds (0.1–10)')
    parser.add_argument('--max-cpu-percent', type=nonnegative_float)
    parser.add_argument('--max-rss-mib', type=nonnegative_float)
    parser.add_argument('--max-descendants', type=nonnegative_int)
    args = parser.parse_args(argv)
    if args.pid <= 0 or not (1 <= args.duration <= 600) or not (0.1 <= args.interval <= min(10, args.duration/2)):
        parser.error('require positive PID, duration 1–600 s, and interval 0.1–10 s no greater than half duration')
    if not sys.platform.startswith('linux'):
        parser.error('Linux /proc required; this sampler does not measure macOS or Windows')
    request = {'schema':1,'platform':'linux-proc','requested_duration_seconds':args.duration,'requested_interval_seconds':args.interval,'budgets':{'cpu_percent_one_core':args.max_cpu_percent,'summed_rss_mib':args.max_rss_mib,'observed_descendants':args.max_descendants}}
    try:
        report = summarize(observe(args.pid, args.duration, args.interval), args.pid, os.sysconf('SC_CLK_TCK'), os.sysconf('SC_PAGE_SIZE'))
    except (Inconclusive, OSError) as error:
        print(json.dumps({**request,'status':'inconclusive','reason':str(error)}, sort_keys=True))
        return 2
    failures = evaluate(report, args.max_cpu_percent, args.max_rss_mib, args.max_descendants)
    checked = any(x is not None for x in (args.max_cpu_percent,args.max_rss_mib,args.max_descendants))
    report.update(request)
    report.update(status='budget_exceeded' if failures else ('within_observed_budget' if checked else 'measured'), violations=failures)
    print(json.dumps(report, sort_keys=True))
    return 1 if failures else 0


if __name__ == '__main__':
    raise SystemExit(main())
