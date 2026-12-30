# Settled idle resource sampling (Linux)

This original, standard-library Python 3.10+ utility observes an explicitly selected running process and its visible descendants. It does not start a provider, run a model, read command lines/environment variables, send signals, install anything, or modify the observed process. It is a **sampled idle-window check**, not a scheduler, full process accounting, security boundary, or proof of platform-wide resource limits.

## Measure

Start the intended test target separately, wait until it has finished startup/settled, confirm its PID belongs to that target, and run:

```bash
python3 resource_sample.py --pid "$TARGET_PID" --duration 30 --interval 0.5
```

For a known and pre-agreed idle budget, use explicit limits, for example:

```bash
python3 resource_sample.py --pid "$TARGET_PID" --duration 30 --interval 0.5 \
  --max-cpu-percent 5 --max-rss-mib 64 --max-descendants 0
```

These example thresholds suit a minimal synthetic process, **not** a release budget for a full GUI/server. Status `measured` (exit 0) is observation without a budget. `within_observed_budget` (exit 0) means all specified limits passed in an observable stable window. `budget_exceeded` (exit 1) lists exceeded limits. `inconclusive` (exit 2) covers observed changes to PID membership/identity/parent relationships/reaped child CPU, permission problems, or incomplete observation. Invalid CLI arguments also exit 2 and do not produce a measurement. No thresholds are silently set.

Report fields: CPU percentage with one logical core = 100% (can exceed 100%); first, peak and final **summed RSS bytes**, with shared pages counted multiple times; observed peak descendant count (root not counted); actual duration, sample count, root PID/start tick, system tick/page size and requested settings/budget. The root PID/start tick identify the observed instance, not the user's originally intended instance if the PID was already wrong/reused before observation started.

## Interpretation and limits

- The CPU total uses each observed stable process's user/system CPU counters and the actual monotonic elapsed time. A changed reaped-child CPU counter causes an inconclusive result rather than silently subtracting/double-counting child work.
- `/proc` is sampled and not atomic. Fast child processes may start and exit between scans (particularly zero-tick children). Short-lived memory peaks, hidden processes, reparented/escaped workers and external daemons/siblings outside the root tree may be missed. RSS is not proportional set size (PSS), private memory, or cgroup memory. An observed zero descendant count is not proof that no subprocess ever existed.
- This tool is Linux only. For native macOS/Windows product claims, use comparable real process/accounting measurements separately. A real end-to-end benchmark should use isolated cgroup v2 CPU and memory accounting on Linux and explicitly track scheduler process lifecycle events for fully observed workload churn. Do not apply performance-enforcement policy based on snapshots alone.
- Run in an isolated synthetic or test environment with visibility over its process tree; do not observe arbitrary user processes or production services without permission. The sampler intentionally refuses measurement if it is itself under the target root.

## Reproducible bot baseline protocol

1. Pin upstream and candidate commit, executable hash, runtime/OS/CPU model/RAM, app configuration, backend mode, dataset, provider adapter (inert fake, no credentials), and worker count. Use same hardware/process launch/control for both. Keep other running tasks fixed as much as possible.
2. Compare a freshly started, settled target with 0, 1, 5, and 20 registered idle bots; scheduled routines disabled, no provider requests. Repeat each 30-second sample at least three times. Record all samples and median CPU, peak summed RSS per window, incremental resource cost versus 0 bots, and observed descendant count. On a full Alma server, compare incremental idle descendants against baseline, because the Node sidecar and other app processes are intentionally part of the architecture.
3. Separately exercise synthetic active work: staged queues with 1, 5, and 20 jobs, verify configured active/queued maxima from instrumented scheduler events, test N+1 admission, FIFO/coalescing semantics, cancellation while queued and active, no zombie/leaked worker after completion, shutdown, repeated start/stop. Do not use stable-tree sampler to claim full active-window peak when the process set intentionally changes. Use isolated process accounting and explicit lifecycle counters for that phase.
4. Re-measure the settled idle window after work and cancellation, ensure resources return near baseline rather than retaining each launched child; record sample failures/inconclusives and never substitute synthetic results for actual Tori measurements. Establish a baseline before selecting a release threshold.
5. Verify the actual packaged UI/backend and native devices independently before claiming production performance. This prototype alone does not prove improvements to Alma or Tori.

## Local verification (no dependencies or credentials)

```bash
python3 -m unittest -v
python3 -I smoke_resource_sample.py
```

The first command covers deterministic stat parsing, parent/child reconstruction, CPU/RSS calculation, churn, thresholds, and duration. The second uses **disposable synthetic** processes owned by the test in four modes: settled idle, CPU busy, one retained child, and changing membership. The settled idle fixture is also measured against an intentionally zero-MiB RSS budget to verify an RSS-only failure. Their process groups are cleaned up by the fixture runner; the sampler itself remains read-only. A valid smoke run observes exit 0 (idle within budget), 1 (RSS only), 1 (CPU only), 1 (descendants only), and 2 (changing membership). Actual measurements depend on the machine.
