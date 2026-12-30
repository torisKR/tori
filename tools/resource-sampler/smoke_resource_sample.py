"""Opt-in actual subprocess smoke tests; only synthetic child processes.

On Linux this validates the entry point, not Alma/Tori resource consumption.
No subprocess is imported from upstream and all fixture PIDs are owned here.
"""
import json
import os
import select
import signal
import subprocess
from pathlib import Path
import sys
import time

SAMPLE = Path(__file__).with_name('resource_sample.py')
FIXTURE = r'''
import subprocess, sys, time
mode=sys.argv[1]
if mode=='child':
    subprocess.Popen([sys.executable,'-c','import time;time.sleep(30)'])
print('READY',flush=True)
if mode=='busy':
    while True:
        x = sum(range(50000))
elif mode=='churn':
    time.sleep(.8)
    subprocess.Popen([sys.executable,'-c','import time;time.sleep(30)'])
time.sleep(30)
'''


def run(mode, expected, status, *budget):
    fixture = subprocess.Popen([sys.executable,'-I','-c',FIXTURE,mode], stdout=subprocess.PIPE, stderr=subprocess.PIPE, start_new_session=True, text=True)
    try:
        if not select.select([fixture.stdout],[],[],10)[0] or fixture.stdout.readline().strip() != 'READY':
            raise AssertionError('synthetic fixture not ready')
        cmd = [sys.executable,'-I',str(SAMPLE),'--pid',str(fixture.pid),'--duration','2','--interval','0.2',*budget]
        p = subprocess.run(cmd, capture_output=True,text=True,timeout=15)
        data = json.loads(p.stdout)
        if (p.returncode,data['status']) != (expected,status):
            raise AssertionError((mode,p.returncode,p.stdout,p.stderr))
        print(json.dumps({'fixture':mode,'exit':p.returncode,'report':data},sort_keys=True))
        return data
    finally:
        # This session/group is solely our disposable fixture, never a user PID.
        try: os.killpg(fixture.pid,signal.SIGTERM)
        except ProcessLookupError: pass
        fixture.communicate(timeout=10)


if __name__=='__main__':
    if not sys.platform.startswith('linux'):
        raise SystemExit('Linux required')
    idle=run('idle',0,'within_observed_budget','--max-descendants','0','--max-cpu-percent','5','--max-rss-mib','64')
    assert idle['observed_peak_descendants']==0 and idle['duration_seconds'] >= 2
    rss=run('idle',1,'budget_exceeded','--max-rss-mib','0')
    assert rss['violations']==['rss'] and rss['observed_peak_descendants']==0
    assert 0 < rss['observed_first_summed_rss_bytes'] <= rss['observed_peak_summed_rss_bytes']
    assert 0 < rss['observed_last_summed_rss_bytes'] <= rss['observed_peak_summed_rss_bytes']
    busy=run('busy',1,'budget_exceeded','--max-cpu-percent','0')
    assert 'cpu' in busy['violations']
    child=run('child',1,'budget_exceeded','--max-descendants','0')
    assert child['observed_peak_descendants']==1 and child['violations']==['descendants']
    run('churn',2,'inconclusive','--max-descendants','0')
