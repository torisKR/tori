"""Check the pinned import paths and documented modifications; no network."""
from pathlib import Path
import hashlib,json,subprocess,sys
ROOT=Path(__file__).resolve().parent.parent
p=ROOT/'docs/alma-import'
m=json.loads((p/'summary.json').read_text())
changed={v['path']:v for v in m['modified_original_paths']}
paths=set(); bad=[]
for part in m['path_manifest_parts']:
 raw=(p/part['path']).read_bytes()
 if hashlib.sha256(raw).hexdigest()!=part['sha256']:bad.append(part['path']+' manifest integrity')
 lines=raw.splitlines()
 if len(lines)!=part['count']:bad.append(part['path']+' count')
 for line in lines:
  e=json.loads(line); path=e['path']; f=(ROOT/path)
  if path in paths or f.resolve()!=f or not f.is_file():
   bad.append(path+' absent, duplicated or unsafe');continue
  paths.add(path); data=f.read_bytes()
  actual=hashlib.sha1(b'blob '+str(len(data)).encode()+b'\0'+data).hexdigest()
  expected=changed[path]['candidate_blob'] if path in changed else e['sha']
  if actual!=expected:bad.append(path+' content')
  if path not in changed and len(data)!=e['size']:bad.append(path+' size')
# Always ensure the root MIT license remains byte-exact to the pinned source.
license=(ROOT/'LICENSE').read_bytes()
if hashlib.sha256(license).hexdigest()!='749938219373286d16763a4a163c53dbbd0b90e8f4cba56857c965cef337671a':bad.append('LICENSE original')
if len(paths)!=m['cleared_original_paths'] or set(changed)-paths:bad.append('manifest count or modified paths')
for pth in m['omitted_cleared_paths']:
 # A cleared source path omitted deliberately would require a separately
 # reviewed manifest change. This initial candidate has no omissions here.
 bad.append(pth+' omission requires explicit exception')
supp_paths=set()
for rpath, key in [('docs/non-audio-supplement.json','entries'),('docs/lucide-supplement.json','accepted')]:
    rpath=ROOT/rpath
    if not rpath.exists():bad.append(str(rpath.name)+' missing');continue
    supplement=json.loads(rpath.read_text())
    license_dir=ROOT/('docs/non-audio-licenses' if key=='entries' else 'docs/lucide-licenses')
    licenses=supplement['license_sha256'] if key=='entries' else {'LUCIDE-0.539.0-ISC-FEATHER-MIT.txt':supplement['license']['sha256'],'FEATHER-MIT.txt':supplement['feather_license']['sha256']}
    for name, expected in licenses.items():
        f=license_dir/name
        if not f.is_file() or f.resolve()!=f or hashlib.sha256(f.read_bytes()).hexdigest()!=expected:
            bad.append(name+' supplemental license')
    for e in supplement[key]:
        if e['path'] in supp_paths or e['path'] in paths:bad.append(e['path']+' duplicate supplement')
        supp_paths.add(e['path'])
        f=ROOT/e['path']
        if not f.is_file() or f.resolve()!=f:
            bad.append(e['path']+' supplement missing');continue
        data=f.read_bytes()
        if hashlib.sha256(data).hexdigest()!=e['sha256'] or len(data)!=e['size']:
            bad.append(e['path']+' supplement checksum')
if bad:
 print('\n'.join(bad[:30]),file=sys.stderr);sys.exit(1)
print(f"Verified {len(paths)} pinned source paths and {len(changed)} recorded modifications.")
