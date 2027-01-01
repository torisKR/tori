"""Original, deterministic synthetic differential test. No app/DB/user data."""
import hashlib
import json
import os
from pathlib import Path
import random
import subprocess
import tempfile

root = Path(__file__).resolve().parents[2]
spec = json.loads((root / 'docs/tori/tori-cjk-scalar-grams-v1.json').read_text())
rng = random.Random(732084)
points = {ord(c) for c in 'AéñZ09 \t\n,!?-"\0\ufeff\u0085中文明天東京駅コーヒー한글개발자도구한🙂𠮷ｶﾞ漢'}
for rows in spec['rangesHex'].values():
    for lo, hi in rows:
        for cp in (int(lo,16)-1,int(lo,16),int(lo,16)+1,int(hi,16)-1,int(hi,16),int(hi,16)+1):
            if 0 <= cp <= 0x10ffff and not 0xd800 <= cp <= 0xdfff:
                points.add(cp)
points = sorted(points)
cases = []
for i in range(10000):
    text = ''.join(chr(rng.choice(points) if rng.random() < 0.94 else rng.randint(0xe000,0x10ffff)) for _ in range(rng.randint(0,80)))
    cases.append({'operation':'tokenize','text':text})
    if i % 3 == 0:
        cases.append({'operation':'index','text':text})
    if i % 2 == 0:
        cases.extend({'operation':'query','mode':m,'text':text} for m in ('all','phrase'))
cases.extend({'operation':'tokenize','text':chr(cp)+'A中'+chr(cp)} for cp in points)
cases += [
    {'operation':'index','text':'葛'+'\U000E0100'*10000+'城'},
    {'operation':'index','text':'한글개발자도구中文東京駅'*4000},
    {'operation':'index','text':'ASCII '*10000},
    {'operation':'index','text':'a'*(1<<20)},
    {'operation':'index','text':'a'*((1<<20)+1)},
    {'operation':'index','text':'中'*((1<<20)//3+1)},
    {'operation':'query','text':'中'*65,'mode':'all'},
    {'operation':'query','text':'x '*129,'mode':'phrase'},
    {'operation':'query','text':'x'*4097,'mode':'all'},
    {'operation':'query','text':'x','mode':'raw'},
]
# readline treats literal U+2028/U+2029 as line terminators even inside a
# valid JSON string. Exercise both separators in plain and mixed CJK text.
for text in ("\u2028", "\u2029", "東京\u2028駅\u2029前", "한글\u2029\u2028漢字"):
    cases.extend({'operation': op, 'text': text} for op in ('tokenize', 'index'))
    cases.extend({'operation': 'query', 'mode': mode, 'text': text} for mode in ('all', 'phrase'))

def absolute_tool(key):
    p=Path(os.environ[key])
    if not p.is_absolute() or not p.is_file():
        raise ValueError(key+' must be an explicit absolute tool file')
    return str(p)
go,node=absolute_tool('TORI_TEST_GO'),absolute_tool('TORI_TEST_NODE')
env=dict(os.environ)
env.update({'GOTOOLCHAIN':'local','GOENV':'off','GOWORK':'off','GOPROXY':'off','GOSUMDB':'off','CGO_ENABLED':'0','GOMAXPROCS':'2'})
env.pop('NODE_OPTIONS',None)
def jsonl(row):
    # Preserve all other UTF-8 framing; only escape the two valid scalar
    # separators that Node readline would otherwise split. JSON decoding
    # restores the original scalars before either implementation runs.
    line = (json.dumps(row, ensure_ascii=False)
            .replace("\u2028", r"\u2028").replace("\u2029", r"\u2029") + "\n").encode()
    # Stay within the explicit 4 MiB Go Scanner token bound.
    if len(line) >= 4 * 1024 * 1024:
        raise AssertionError("synthetic JSONL frame exceeds scanner bound")
    return line
raw = b''.join(jsonl(row) for row in cases)
with tempfile.TemporaryDirectory(prefix='tori-tokenizer-probe-') as td:
    probe=Path(td)/'probe'
    subprocess.run([go,'build','-mod=readonly','-p','2','-trimpath','-o',str(probe),'./internal/toritokenizer/testdata/probe.go'],cwd=root/'server-go',env=env,check=True,timeout=90)
    results=[]
    for command in ([str(probe)],[node,str(root/'tests/tori-tokenizer/probe.mjs')]):
        r=subprocess.run(command,cwd=root,env=env,input=raw,capture_output=True,check=True,timeout=90)
        result=[json.loads(line) for line in r.stdout.splitlines()]
        if len(result)!=len(cases):raise AssertionError('probe output count mismatch')
        results.append(result)
    for n,(a,b) in enumerate(zip(*results)):
        if a!=b:raise AssertionError(('cross-language mismatch',n,cases[n],str(a)[:200],str(b)[:200]))
        if cases[n]['operation'] in ('tokenize','index') and 'text' in a:
            if len(a['text'].encode())>4*len(cases[n]['text'].encode()):
                raise AssertionError(('output bound',n))
print(json.dumps({'synthetic_cases':len(cases),'input_sha256':hashlib.sha256(raw).hexdigest(),'mismatches':0,'scope':'pure Go and TS only'},sort_keys=True))
