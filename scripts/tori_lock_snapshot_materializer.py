#!/usr/bin/env python3
"""Private, inert lock-snapshot text package materialization. Never Node execution.

Layout: snapshots/<SHA256(full peer-context snapshot)>/package/<exact text path>.
Dependency edges are data, not host or runtime links. No node_modules directory,
package-manager install, lifecycle, native add-on, networking, or runnable stage.
"""
from __future__ import annotations
import argparse
import base64
import hashlib
import importlib.util
import io
import json
import os
from pathlib import Path, PurePosixPath
import re
import stat
import tarfile
import tempfile
import types
import sys

class MaterializerError(Exception):pass
def require(ok, message):
    if not ok:raise MaterializerError(message)
def sha(b):return hashlib.sha256(b).hexdigest()
def exact_json(b):
    def pairs(rows):
        result={}
        for k,v in rows:
            require(k not in result,'duplicate JSON key '+k);result[k]=v
        return result
    return json.loads(b,object_pairs_hook=pairs)
def safe_path(name,*,package=True):
    require(isinstance(name,str) and 0<len(name)<=512 and re.fullmatch(r"[A-Za-z0-9_@.%+() /-]+",name),'unsafe package path')
    p=PurePosixPath(name)
    require(not p.is_absolute() and p.as_posix()==name and all(x not in ('.','..','') for x in p.parts),'unsafe package path')
    require(not any(x.lower() in ('node_modules','.git') for x in p.parts),'unsafe package path')
    if package:
        # Reject raw/native/media/vendor files and shell executables. Only
        # explicitly reviewed source/type/map/JSON/notice text is eligible.
        base=p.name.lower()
        ok=any(base.endswith(x) for x in ('.js','.cjs','.mjs','.ts','.cts','.mts','.tsx','.jsx','.map','.json','.md','.mdx','.txt'))
        ok=ok or re.fullmatch(r'(license|licence|notice|copying|copyright|readme|changelog|history|authors)([-_.][a-z0-9_-]+)?',base) is not None
        require(ok,'unapproved text path '+name)
    return p
def read_regular(path,max_bytes):
    p=Path(path).absolute()
    require(p.resolve()==p and p.is_file() and not p.is_symlink(),'unapproved regular file path')
    require(p.stat().st_size<=max_bytes,'input size limit')
    with p.open('rb') as f:
        b=f.read(max_bytes+1)
    require(len(b)<=max_bytes,'input size limit')
    return b
def canonical_existing(path,kind=None):
    p=Path(path)
    require(p.is_absolute() and Path(os.path.abspath(p))==p,'explicit canonical input path required')
    require(p.resolve()==p and not p.is_symlink(),'canonical input path must not traverse symlink or alias')
    st=p.lstat()
    if kind=='file':require(stat.S_ISREG(st.st_mode),'expected regular input file')
    elif kind=='dir':require(stat.S_ISDIR(st.st_mode),'expected input directory')
    else:require(stat.S_ISREG(st.st_mode) or stat.S_ISDIR(st.st_mode),'unexpected input path type')
    return p

def validate_stage_destination(out,protected_inputs):
    """Reject canonical equal/ancestor/descendant overlap before any write."""
    p=Path(out)
    require(p.is_absolute() and Path(os.path.abspath(p))==p and p.resolve()==p,'explicit canonical output path required')
    for original in protected_inputs:
        protected=canonical_existing(original)
        require(p!=protected and p not in protected.parents and protected not in p.parents,
                'output overlaps protected input: '+str(protected))
    require(not os.path.lexists(p),'stage path must be new')
    parent=canonical_existing(p.parent,'dir')
    st=parent.stat()
    require(st.st_uid==os.geteuid() and not st.st_mode&0o022,'stage parent not owner-controlled')
    return p

def input_file_and_root(path):
    p=canonical_existing(path,'file')
    return [p,canonical_existing(p.parent,'dir')]

def preflight_cli_paths(a):
    # Protect all declared roots and input file parents before Git/YAML
    # tooling or any temporary staging writes. Even if evidence overlaps or
    # has stale metadata, reject the output relative to those roots first.
    protected=[canonical_existing(a.repo,'dir'),canonical_existing(a.compile_proof_dir,'dir'),
               canonical_existing(a.pyyaml_root,'dir'),*input_file_and_root(a.closure)]
    for receipt_path,_ in a.receipt:
        protected.extend(input_file_and_root(Path(receipt_path)))
    if a.acp:
        receipt_path,_,archive=a.acp
        protected.extend(input_file_and_root(Path(receipt_path)))
        protected.extend(input_file_and_root(Path(archive)))
    validate_stage_destination(a.out,protected)
    # Receipt-relative material paths are actual archive and supplemental
    # inputs; verify receipt identity and path canonicality before invoking
    # trusted parsing tooling. Never discover paths through package contents.
    for receipt_path,digest in a.receipt:
        p=canonical_existing(Path(receipt_path),'file')
        obj=pinned_json(p,digest)
        for item in obj['packages']:
            protected.extend(input_file_and_root(checked_archive_path(p.parent,item['archive_path'])))
            license=item.get('license',{})
            for row in license.get('supplemental_notices',[]):
                protected.extend(input_file_and_root(checked_archive_path(p.parent,row['path'])))
            for row in [*license.get('notices',[]),*license.get('supplemental_notices',[])]:
                if row.get('private_review_path'):
                    protected.extend(input_file_and_root(checked_archive_path(p.parent,row['private_review_path'])))
    if a.acp:
        receipt_path,digest,_=a.acp
        obj=pinned_json(canonical_existing(Path(receipt_path),'file'),digest)
        # The ACP proof also records separate approved evidence files. Protect
        # these roots without opening their payloads. Missing/aliased evidence
        # fails closed rather than allowing a write into a review workspace.
        for row in obj.get('evidence',[]):
            protected.extend(input_file_and_root(Path(row['file'])))
    return validate_stage_destination(a.out,protected), tuple(dict.fromkeys(protected))

def tarball_key(snapshot):
    require(isinstance(snapshot,str) and len(snapshot)<=2048,'invalid snapshot')
    return snapshot.split('(',1)[0]
def name_version(snapshot):
    key=tarball_key(snapshot);split=key.rfind('@')
    name,ver=key[:split],key[split+1:]
    require(split>0 and re.fullmatch(r"(?:@[A-Za-z0-9._-]+/)?[A-Za-z0-9._-]+",name) and re.fullmatch(r"[A-Za-z0-9.+_-]+",ver),'invalid package identity')
    return name,ver
TARGET={'os':'linux','cpu':'x64','libc':'glibc'}
def compatible(meta):
    for k,v in TARGET.items():
        opts=meta.get(k,[])
        if opts and ('!'+v in opts or v not in opts and any(not x.startswith('!') for x in opts)):return False
    return True
def graph_target(lock,alias,reference):
    require(isinstance(reference,str),'invalid exact dependency reference')
    candidates=[alias+'@'+reference,reference]
    if reference.startswith('npm:'):candidates.append(reference[4:])
    found=[k for k in dict.fromkeys(candidates) if k in lock['snapshots']]
    require(len(found)==1,'unknown exact dependency '+alias+'@'+reference)
    return found[0]
def lock_integrity(lock,snapshot):
    meta=lock['packages'].get(tarball_key(snapshot),{})
    i=meta.get('resolution',{}).get('integrity','')
    require(isinstance(i,str) and re.fullmatch(r'sha512-[A-Za-z0-9+/]+==',i),'missing exact lock integrity')
    require('tarball' not in meta.get('resolution',{}),'unreviewed lock tarball override')
    return i

def validate_graph(lock,pkg,root_selection,conditional,expected,*,allow_missing_importer=False):
    require(isinstance(lock.get('packages'),dict) and isinstance(lock.get('snapshots'),dict),'invalid lock')
    selected=set(expected);require(selected,'empty selected lock plan')
    importers=lock['importers']['.']['dependencies']
    root_map={};unbound={}
    for alias,snapshot in root_selection.items():
        require(snapshot in selected,'root snapshot not selected')
        declared=pkg.get('dependencies',{}).get(alias);imp=importers.get(alias)
        if declared is not None:
            require(imp is not None and imp['specifier']==declared and graph_target(lock,alias,imp['version'])==snapshot,'root importer binding mismatch: '+alias)
            root_map[alias]=snapshot
        else:
            require((imp is None or allow_missing_importer) and conditional.get(alias)==snapshot,'undeclared root requires exact conditional proof')
            unbound[alias]=snapshot
    reached=set();edges={};pending=list(root_selection.values())
    while pending:
        snap=pending.pop()
        if snap in reached:continue
        require(snap in lock['snapshots'],'unknown snapshot')
        key=tarball_key(snap)
        require(key in lock['packages'] and compatible(lock['packages'][key]),'missing or incompatible required package '+snap)
        lock_integrity(lock,snap);reached.add(snap);rows=[]
        record=lock['snapshots'][snap]
        required=record.get('dependencies',{});optional=record.get('optionalDependencies',{})
        require(not (set(required)&set(optional)),'ambiguous lock dependency alias')
        for kind,mapping in (('required',required),('optional',optional)):
            for alias,ref in sorted(mapping.items()):
                target=graph_target(lock,alias,ref)
                require(tarball_key(target) in lock['packages'],'missing package metadata')
                ok=compatible(lock['packages'][tarball_key(target)])
                require(ok or kind=='optional','incompatible required dependency')
                rows.append({'alias':alias,'reference':ref,'target_snapshot':target,'kind':kind,'platform_compatible':ok})
                if ok:pending.append(target)
        edges[snap]=rows
    require(reached==selected,'selected closure differs from independently resolved exact lock graph')
    return {'lock':lock,'root_bindings':root_map,'conditional_unbound_roots':unbound,
            'selected':selected,'edges':edges}

def static_exports(package,files):
    """Conservative local target existence only, not Node export semantics."""
    verified=[]
    def target(field,t):
        if t is None or t is False:return
        require(isinstance(t,str),'invalid package entry target')
        if field.startswith(('exports','imports')):require(t.startswith('./'),'unsafe package path in entry target')
        rel=t[2:] if t.startswith('./') else t
        if '*' in rel:
            # Safe literal prefix/suffix and at least one reviewed matching path.
            require(rel.count('*')==1,'unsafe package path pattern')
            prefix,suffix=rel.split('*')
            safe_path(prefix+'REVIEWED'+suffix,package=False)
            match=[f for f in files if f.startswith(prefix) and f.endswith(suffix)]
            require(match,'unresolved package entry pattern')
            verified.append({'field':field,'target':t,'matched_count':len(match)})
        else:
            safe_path(rel,package=False)
            candidates=(rel,rel+'.js',rel+'.json',rel+'.mjs',rel+'.cjs',rel+'/index.js',rel+'/index.json')
            match=[f for f in candidates if f in files]
            require(match,'unresolved package entry target '+t)
            verified.append({'field':field,'target':t,'existing_candidates':match})
    for k in ('main','module','types','typings'):
        if k in package:target(k,package[k])
    def walk(field,v):
        if isinstance(v,dict):
            for k,x in v.items():walk(field+':'+k,x)
        elif isinstance(v,list):
            for i,x in enumerate(v):walk(field+':'+str(i),x)
        else:target(field,v)
    for k in ('exports','imports'):
        if k in package:walk(k,package[k])
    return verified

def verify_no_embedded_media(text,name,version,rel):
    # Exact five reviewed ai@7.0.30 documentation markers are templates or
    # deliberately truncated PNG signature prefixes followed by a literal
    # ellipsis; none is an encoded image/audio payload. No general media URI
    # exception, no reconstruction of examples, and no allowance for another
    # version/file or untruncated payload.
    allowed={'README.md':'${','docs/02-foundations/03-prompts.mdx':'...',
             'docs/04-ai-sdk-ui/02-chatbot.mdx':'iVBORw0KGgo...',
             'docs/04-ai-sdk-ui/50-stream-protocol.mdx':'iVBOR...'}
    prefix='data:image/png;base64,'
    for match in re.finditer(r'data:(?:audio|video|image|font)/|data:application/octet-stream',text,re.I):
        suffix=allowed.get(rel) if (name,version)==('ai','7.0.30') else None
        tail=text[match.start():]
        approved=suffix is not None and tail.startswith(prefix+suffix)
        if approved and suffix!='${':
            end=len(prefix+suffix)
            approved=end==len(tail) or tail[end] in "\r\n\t \"'`,)]}"
        require(approved,'unreviewed embedded media marker: '+rel)
    require(not re.search(r'[A-Za-z0-9+/]{2048,}={0,2}',text),'unreviewed opaque encoded data run: '+rel)

def verify_archive(receipt,lock,snapshot):
    name,version=name_version(snapshot)
    require(receipt['name']==name and receipt['version']==version,'receipt package identity mismatch')
    require(receipt.get('registry_signature_verified') is True,'missing reviewed registry signature receipt')
    integrity=lock_integrity(lock,snapshot)
    require(receipt.get('archive_sha512_integrity')==integrity,'receipt lock integrity mismatch')
    data=read_regular(receipt['archive_path'],32*1024*1024)
    require(len(data)==receipt['archive_bytes'] and sha(data)==receipt['archive_sha256'] and 'sha512-'+base64.b64encode(hashlib.sha512(data).digest()).decode()==integrity,'archive digest mismatch')
    expected={};case=set()
    for row in receipt['members']:
        require(set(row)=={'path','size','sha256','kind'} and row['kind']=='regular-utf8-text','unapproved member receipt')
        p=str(safe_path(row['path']))
        require(p not in expected and p.casefold() not in case,'duplicate member receipt')
        case.add(p.casefold());expected[p]=row
    require('package.json' in expected and 0<len(expected)<=10000,'missing package manifest / inventory limit')
    raw={};total=0
    with tarfile.open(fileobj=io.BytesIO(data),mode='r:gz') as tar:
        for member in tar:
            require(member.isfile() and member.type in (tarfile.REGTYPE,tarfile.AREGTYPE) and not member.issparse(),'nonregular archive member')
            require(member.name.startswith('package/'),'unsafe archive root')
            rel=str(safe_path(member.name[len('package/'):]))
            require(rel in expected and rel not in raw,'unexpected or duplicate archive member')
            row=expected[rel];total+=member.size
            require(0<=member.size==row['size']<=8*1024*1024 and total<=64*1024*1024,'archive expanded size limit')
            content=tar.extractfile(member).read()
            require(len(content)==row['size'] and sha(content)==row['sha256'],'archive member digest mismatch')
            text=content.decode('utf-8',errors='strict')
            require(not any(ord(c)<32 and c not in '\t\n\r\f' for c in text),'non-text control bytes')
            verify_no_embedded_media(text,name,version,rel)
            raw[rel]=content
    require(set(raw)==set(expected),'incomplete archive member inventory')
    package=exact_json(raw['package.json'])
    require((package['name'],package['version'])==(name,version),'archive package identity mismatch')
    require(not package.get('bin') and not package.get('gypfile'),'executable or native package manifest')
    scripts=package.get('scripts',{})
    lifecycle={k:v for k,v in scripts.items() if k.lower() in ('preinstall','install','postinstall','prepare','prepublish','prepublishonly','prepack','postpack')}
    require(set(lifecycle)<= {'prepublishOnly'} and receipt.get('lifecycle_scripts')==lifecycle,'lifecycle hooks excluded or unreviewed')
    require(package.get('dependencies',{})==receipt.get('package_json_dependencies'),'package dependency declaration mismatch')
    for field,receipt_field in (('optionalDependencies','package_json_optional_dependencies'),('peerDependencies','package_json_peer_dependencies'),('peerDependenciesMeta','package_json_peer_dependencies_meta')):
        if receipt_field in receipt:
            require(package.get(field,{})==receipt[receipt_field],'package dependency declaration mismatch: '+field)
    snap=lock['snapshots'][snapshot]
    require(receipt.get('snapshot_dependencies')==snap.get('dependencies',{}),'snapshot required edge receipt mismatch')
    claimed_optional=receipt.get('snapshot_optional_dependencies',{})
    require(claimed_optional==snap.get('optionalDependencies',{}),'snapshot optional edge receipt mismatch')
    bindings={**snap.get('dependencies',{}),**snap.get('optionalDependencies',{})}
    for dep in package.get('dependencies',{}):require(dep in bindings,'unresolved package dependency '+dep)
    for dep in package.get('optionalDependencies',{}):require(dep in bindings,'unresolved optional package dependency '+dep)
    for dep in package.get('peerDependencies',{}):
        require(dep in bindings or package.get('peerDependenciesMeta',{}).get(dep,{}).get('optional') is True,'unresolved required package peer '+dep)
    license=receipt['license'];notices=license.get('notices',[]);supplemental=license.get('supplemental_notices',[])
    require(license.get('spdx') and (notices or supplemental),'license notice missing')
    for n in notices:
        rel=str(safe_path(n['path']))
        require(rel in raw and sha(raw[rel])==n['sha256'] and ('size' not in n or len(raw[rel])==n['size']),'license notice digest mismatch')
    supplement_inputs={n['path']:n for n in receipt.get('supplemental_notice_inputs',[])}
    require(len(supplement_inputs)==len(supplemental),'supplemental notice inventory mismatch')
    supplement_files={}
    for n in supplemental:
        rel=str(safe_path(n['path'],package=False))
        require(rel in supplement_inputs and rel not in raw,'supplemental notice must be separate from package archive')
        inp=supplement_inputs[rel]
        content=read_regular(inp['source_path'],1_000_000)
        require(sha(content)==n['sha256'] and len(content)==n['size'],'supplemental notice digest mismatch')
        notice_text=content.decode('utf-8',errors='strict')
        require(not any(ord(c)<32 and c not in '\t\n\r\f' for c in notice_text) and not re.search(r'data:(?:audio|video|image|font)/',notice_text,re.I),'supplemental notice not reviewed text')
        key=n['sha256']+'-'+PurePosixPath(rel).name
        require(key not in supplement_files,'duplicate supplemental notice digest/name')
        supplement_files[key]=content
    entries=static_exports(package,raw)
    return {'files':raw,'supplemental_files':supplement_files,'license':license,'entry_targets':entries,'archive_sha256':receipt['archive_sha256'],'lock_integrity':integrity,
            'review_receipt_sha256':receipt.get('review_receipt_sha256'),'review_source_commit':receipt.get('review_source_commit'),
            'registry_metadata_sha256':receipt.get('registry_metadata_sha256'),'registry_signature_verified':True,
            'registry_signature_status':receipt.get('registry_signature_status'),
            'reviewed_provenance':receipt.get('provenance'),'documented_inert_lifecycle_scripts':lifecycle,
            'notice_scope':'receipt attribution retained; not legal clearance'}

def materialize(context,receipts,out,*,require_complete=False,source_info=None,protected_inputs=()):
    # Library use also protects every explicit archive and supplemental notice
    # input, including the source material directory, before archive reads.
    protected=list(protected_inputs)
    for receipt in receipts:
        protected.extend(input_file_and_root(receipt['archive_path']))
        for row in receipt.get('supplemental_notice_inputs',[]):
            protected.extend(input_file_and_root(row['source_path']))
    out=validate_stage_destination(out,protected)
    approved={};selected=context['selected']
    for receipt in receipts:
        snap=receipt['snapshot']
        require(snap in selected,'snapshot not selected')
        require(snap not in approved,'duplicate snapshot receipt')
        approved[snap]=verify_archive(receipt,context['lock'],snap)
    missing=sorted(selected-set(approved))
    if require_complete:require(not missing and not context['conditional_unbound_roots'],'missing snapshots or undeclared roots')
    # Validate all inputs BEFORE any materialized output exists.
    total=sum(len(b) for obj in approved.values() for category in ('files','supplemental_files') for b in obj[category].values())
    require(0<total<=128*1024*1024,'partial stage materialization size limit')
    instance=lambda snapshot:'snapshots/'+sha(snapshot.encode())+'/package'
    rows={}
    for snap in sorted(selected):
        obj=approved.get(snap)
        edges=[]
        for e in context['edges'][snap]:
            target=e['target_snapshot']
            state='platform-excluded' if not e['platform_compatible'] else 'materialized' if target in approved else 'not-materialized'
            edges.append({**e,'state':state,'logical_target':instance(target) if state=='materialized' else None})
        rows[snap]={'materialized':obj is not None,'instance_path':instance(snap) if obj else None,'edges':edges}
        if obj:
            rows[snap].update({'package_identity':tarball_key(snap),'archive_sha256':obj['archive_sha256'],'lock_integrity':obj['lock_integrity'],
                               'review_receipt_sha256':obj['review_receipt_sha256'],'review_source_commit':obj['review_source_commit'],
                               'license':obj['license'],'static_entry_targets':obj['entry_targets'],
                               'registry_metadata_sha256':obj['registry_metadata_sha256'],'registry_signature_verified':obj['registry_signature_verified'],
                               'registry_signature_status':obj['registry_signature_status'],
                               'reviewed_provenance':obj['reviewed_provenance'],'documented_inert_lifecycle_scripts':obj['documented_inert_lifecycle_scripts'],
                               'files':[{'path':p,'sha256':sha(b),'size':len(b)} for p,b in sorted(obj['files'].items())],
                               'supplemental_notice_files':[{'path':'notices/'+sha(snap.encode())+'/'+p,'sha256':sha(b),'size':len(b)} for p,b in sorted(obj['supplemental_files'].items())]})
    manifest={'schema_version':1,'status':'private-inert-incomplete','source_info':source_info or {},'target':'linux-x64-glibc',
              'snapshot_count_selected':len(selected),'snapshot_count_materialized':len(approved),'missing_snapshots':missing,
              'root_bindings':{k:{'snapshot':v,'logical_target':instance(v) if v in approved else None} for k,v in sorted(context['root_bindings'].items())},
              'conditional_unbound_roots':context['conditional_unbound_roots'],'snapshots':rows,
              'all_package_edges_known_exact_lock_snapshots':True,'static_entry_targets_only':True,
              'package_manager_executed':False,'lifecycle_executed':False,'runtime_executed':False,
              'node_resolution_executed':False,'native_dependencies_materialized':False,
              'resolution_complete':False,'release_ready':False,
              'remaining_gates':['root declarations','missing reviewed snapshot archives','full dependency and conditional exports behavior','native ABI/runtime','same-instance Go+Node readiness','installer/signing/native validation']}
    # Repeat all path and new-output checks after input byte validation.
    # No stage can be created over or inside any reviewed input root.
    out=validate_stage_destination(out,protected)
    out.mkdir(mode=0o700)
    def write_stage(rel,b):
        p=safe_path(rel,package=False)
        parent=out
        for component in p.parts[:-1]:
            parent=parent/component
            if not parent.exists():parent.mkdir(mode=0o700)
            st=parent.lstat()
            require(stat.S_ISDIR(st.st_mode) and stat.S_IMODE(st.st_mode)==0o700 and not parent.is_symlink(),'unsafe private stage directory')
        dest=out/p
        with dest.open('xb') as f:f.write(b)
        dest.chmod(0o400)
        require(sha(dest.read_bytes())==sha(b),'stage content mismatch')
    for snap,obj in approved.items():
        for path,b in obj['files'].items():write_stage(instance(snap)+'/'+path,b)
        for path,b in obj['supplemental_files'].items():write_stage('notices/'+sha(snap.encode())+'/'+path,b)
    with (out/'manifest.json').open('x') as f:json.dump(manifest,f,indent=2);f.write('\n')
    (out/'manifest.json').chmod(0o400)
    return manifest

def verify_stage(stage,manifest_sha):
    stage=Path(stage).absolute()
    require(stage.is_dir() and stage.resolve()==stage and not stage.is_symlink(),'unsafe stage path')
    manifest=pinned_json(stage/'manifest.json',manifest_sha)
    require(manifest['status']=='private-inert-incomplete' and manifest['release_ready'] is False and manifest['resolution_complete'] is False and manifest['runtime_executed'] is False and manifest['node_resolution_executed'] is False,'unexpected executable or release stage')
    rows=manifest['snapshots'];selected=set(rows);approved={s for s,r in rows.items() if r['materialized']}
    require(len(selected)==manifest['snapshot_count_selected'] and len(approved)==manifest['snapshot_count_materialized'] and sorted(selected-approved)==manifest['missing_snapshots'],'snapshot inventory mismatch')
    expected={'manifest.json':{'sha256':manifest_sha,'size':(stage/'manifest.json').stat().st_size}}
    instance=lambda snap:'snapshots/'+sha(snap.encode())+'/package'
    for s,row in rows.items():
        require(row['instance_path']==(instance(s) if s in approved else None),'snapshot instance identity mismatch')
        aliases=set()
        for e in row['edges']:
            target=e['target_snapshot'];require(e['alias'] not in aliases,'duplicate logical edge');aliases.add(e['alias'])
            if e['platform_compatible']:
                require(target in selected,'logical edge target unknown')
            should='platform-excluded' if not e['platform_compatible'] else 'materialized' if target in approved else 'not-materialized'
            require(e['state']==should and e['logical_target']==(instance(target) if should=='materialized' else None),'logical edge state mismatch')
        if s not in approved:continue
        for f in row['files']:
            rel=instance(s)+'/'+str(safe_path(f['path']))
            require(rel not in expected,'duplicate stage file')
            expected[rel]=f
        for f in row['supplemental_notice_files']:
            rel=str(safe_path(f['path'],package=False))
            require(rel.startswith('notices/'+sha(s.encode())+'/') and rel not in expected,'bad supplemental staged notice path')
            expected[rel]=f
    allowed_dirs={''}
    for rel in expected:
        parts=PurePosixPath(rel).parts
        allowed_dirs.update('/'.join(parts[:i]) for i in range(1,len(parts)))
    actual=set()
    for directory,dirs,files in os.walk(stage,followlinks=False):
        d=Path(directory);st=d.lstat()
        rel=str(d.relative_to(stage));rel='' if rel=='.' else rel
        require(rel in allowed_dirs and stat.S_ISDIR(st.st_mode) and stat.S_IMODE(st.st_mode)==0o700,'unlisted or unsafe stage directory')
        for name in dirs:
            child=d/name;require(not child.is_symlink(),'unlisted stage symlink')
        for name in files:
            path=d/name;rel=str(path.relative_to(stage));st=path.lstat()
            require(rel in expected,'unlisted stage file')
            require(stat.S_ISREG(st.st_mode) and stat.S_IMODE(st.st_mode)==0o400 and st.st_nlink==1,'unsafe stage file or hardlink')
            row=expected[rel]
            require(st.st_size==row['size'] and sha(path.read_bytes())==row['sha256'],'stage file digest mismatch')
            actual.add(rel)
    require(actual==set(expected),'stage missing exact listed files')
    for alias,row in manifest['root_bindings'].items():
        snap=row['snapshot'];require(snap in selected and row['logical_target']==(instance(snap) if snap in approved else None),'invalid root binding')
    return {'exact_inventory_verified':True,'materialized_snapshots':len(approved),'file_count':len(actual),'manifest_sha256':manifest_sha,'runtime_executed':False,'release_ready':False}

def pinned_json(path,digest,limit=16*1024*1024):
    require(re.fullmatch(r'[0-9a-f]{64}',digest) is not None,'explicit reviewed receipt SHA256 required')
    data=read_regular(Path(path),limit);require(sha(data)==digest,'reviewed receipt digest mismatch')
    return exact_json(data)

REVIEWED_GIT_HELPER_SHA256='8cfb1e76a749411df84a85d3719181d9036b78ecd62f1a65890f566cd137a353'
REVIEWED_PYYAML_SOURCE_SHA256='fdbb0a32a42f2cc0130d95b1083513c8f684fc147e3ab4455a9f542ca48043df'
PYYAML_SOURCE_FILES=set("""__init__.py composer.py constructor.py cyaml.py dumper.py emitter.py error.py events.py loader.py nodes.py parser.py reader.py representer.py resolver.py scanner.py serializer.py tokens.py""".split())

def load_reviewed_helper(tool,expected):
    data=read_regular(tool,1_000_000)
    require(sha(data)==expected,'unapproved Git verification helper version')
    # Execute exactly the already checked own tooling bytes, never import the
    # candidate path a second time (mutable source/stale bytecode bypass).
    module=types.ModuleType('reviewed_git_pin')
    module.__file__=str(tool)
    exec(compile(data,str(tool),'exec',dont_inherit=True),module.__dict__)
    return module,data

def exact_source(repo,commit):
    # Reuse independently reviewed raw Git binding (no app execution).
    tool=repo/'scripts/tori_stage_node_compile.py'
    h,data=load_reviewed_helper(tool,REVIEWED_GIT_HELPER_SHA256);h.ROOT=repo
    tree=h.git_tree(commit)
    require(h.blob(tree,'scripts/tori_stage_node_compile.py')==data,'Git verifier differs from exact source commit')
    return h.blob(tree,'package.json'),h.blob(tree,'pnpm-lock.yaml'),h.git('rev-parse','--verify',commit+'^{tree}').decode().strip()

def parse_lock(data,tool_root,expected_sha):
    # Explicit separately reviewed pure-Python parsing tool, never import
    # ambient yaml or its optional native extension. Pin every source file
    # before importing any of the verified private copies.
    root=Path(tool_root).absolute()
    require(expected_sha==REVIEWED_PYYAML_SOURCE_SHA256 and root.is_dir() and root.resolve()==root and not root.is_symlink(),'PyYAML tooling inventory mismatch')
    files={p.name:read_regular(p,1_000_000) for p in root.glob('*.py')}
    require(set(files)==PYYAML_SOURCE_FILES,'PyYAML tooling inventory mismatch')
    digest=hashlib.sha256()
    for name in sorted(files):digest.update((name+'\0'+sha(files[name])+'\n').encode())
    require(digest.hexdigest()==expected_sha,'PyYAML tooling inventory mismatch')
    require(not any(k=='yaml' or k.startswith('yaml.') for k in sys.modules),'ambient YAML module is not permitted')
    with tempfile.TemporaryDirectory(prefix='tori-reviewed-yaml-') as tmp:
        copied=Path(tmp)
        for name,content in files.items():
            # __init__ deliberately catches ImportError and uses supported
            # pure-Python fallback. Native extension and cyaml not staged.
            if name=='cyaml.py':continue
            p=copied/name
            with p.open('xb') as f:f.write(content)
            p.chmod(0o400)
        spec=importlib.util.spec_from_file_location('yaml',copied/'__init__.py',submodule_search_locations=[str(copied)])
        yaml=importlib.util.module_from_spec(spec);sys.modules['yaml']=yaml
        saved=sys.dont_write_bytecode;sys.dont_write_bytecode=True
        try:
            exec(compile(files['__init__.py'],str(copied/'__init__.py'),'exec',dont_inherit=True),yaml.__dict__)
            require(yaml.__version__=='6.0.3' and not yaml.__with_libyaml__,'expected reviewed pure-Python parser')
            class UniqueSafeLoader(yaml.SafeLoader):pass
            def mapping(loader,node,deep=False):
                pairs=loader.construct_pairs(node,deep=deep);obj={}
                for k,v in pairs:
                    require(isinstance(k,str) and k not in obj,'ambiguous lock mapping');obj[k]=v
                return obj
            UniqueSafeLoader.add_constructor(yaml.resolver.BaseResolver.DEFAULT_MAPPING_TAG,mapping)
            result=yaml.load(data,Loader=UniqueSafeLoader)
        finally:
            sys.dont_write_bytecode=saved
            for k in list(sys.modules):
                if k=='yaml' or k.startswith('yaml.'):del sys.modules[k]
    require(result.get('lockfileVersion')=='9.0','unsupported lock format')
    return result


def checked_archive_path(base,raw):
    return canonical_existing(base/str(safe_path(raw,package=False)),'file')

def normalize_license(license):
    require(isinstance(license,dict) and license.get('spdx'),'missing approved license metadata')
    notices=[]
    for row in license.get('notices',[]):
        require({'path','sha256'}<=row.keys(),'malformed license notice')
        size=row.get('size',row.get('bytes'))
        notices.append({'path':row['path'],'sha256':row['sha256'],'size':size} if size is not None else {'path':row['path'],'sha256':row['sha256']})
    supplemental=[]
    for row in license.get('supplemental_notices',[]):
        require({'path','sha256'}<=row.keys(),'malformed supplemental notice')
        size=row.get('size',row.get('bytes'));require(isinstance(size,int) and size>0,'supplemental notice size missing')
        proof={k:row[k] for k in ('source_url','source_git_blob','source_blob','source_commit') if k in row}
        supplemental.append({'path':row['path'],'sha256':row['sha256'],'size':size,**proof})
    require(notices or supplemental,'missing approved license notices')
    return {'spdx':license['spdx'],'notices':notices,'supplemental_notices':supplemental}

def adapt_eager_receipt(path,digest,lock,context,lock_sha,plan_sha=None):
    obj=pinned_json(path,digest)
    require(obj['schema_version']==1 and obj['lock_sha256']==lock_sha,'review receipt source lock mismatch')
    require(obj.get('plan')=='linux-x64-glibc/eager-server-platform-optional','unexpected receipt plan')
    require(all(obj.get(k) is False for k in ('application_executed','lifecycle_executed','package_manager_executed','dependency_closure_complete','runtime_verified','release_ready')),'receipt not inert')
    if plan_sha is not None:require(obj.get('plan_sha256')==plan_sha,'review receipt closure plan mismatch')
    selected_receipts=[p['snapshot'] for p in obj['packages']]
    require(len(set(selected_receipts))==len(selected_receipts)==obj['verified_snapshot_count'] and obj['planned_snapshot_count']==len(context['selected']) and sorted(set(context['selected'])-set(selected_receipts))==sorted(obj['missing_snapshots']),'review receipt exact partial inventory mismatch')
    packages=[]
    for item in obj['packages']:
        snap=item['snapshot']
        require(all(item.get(k) is False for k in ('package_manager_executed','runtime_verified','release_ready')),'package review receipt not inert')
        require(snap in context['selected'],'snapshot not selected')
        require(item['tarball_id']==tarball_key(snap),'tarball identity mismatch')
        require(all(k in item for k in ('package_json_optional_dependencies','package_json_peer_dependencies','package_json_peer_dependencies_meta')),'missing reviewed optional/peer declaration receipt')
        snap_rec=lock['snapshots'][snap]
        expected={alias:{'kind':kind,'snapshot':graph_target(lock,alias,ref)} for kind in ('dependencies','optionalDependencies') for alias,ref in snap_rec.get(kind,{}).items()}
        require(item['snapshot_dependencies']==expected,'reviewer exact dependency edge receipt differs from lock')
        license=normalize_license(item['license'])
        supplemental=[{**n,'source_path':checked_archive_path(Path(path).parent,n['path'])} for n in license['supplemental_notices']]
        packages.append({**item,'archive_path':checked_archive_path(Path(path).parent,item['archive_path']),
                         'snapshot_dependencies':snap_rec.get('dependencies',{}),
                         'snapshot_optional_dependencies':snap_rec.get('optionalDependencies',{}),
                         'license':license,'supplemental_notice_inputs':supplemental,
                         'review_receipt_sha256':digest,'review_source_commit':obj['source_commit']})
    return packages

def adapt_acp_receipt(path,digest,archive_path,lock,context):
    obj=pinned_json(path,digest)
    require(obj['schema_version']==1 and obj['status']=='private-reviewed-text-package-and-source','unexpected ACP proof')
    require(obj['package']=='@mcpc-tech/acp-ai-provider' and obj['version']=='0.2.8','unexpected ACP package')
    require(obj['registry_signature']['verified_with_active_registry_key'] is True and obj['scope_review']['all_member_hashes_match'] is True and obj['scope_review']['no_media_or_native_members'] is True and obj['scope_review']['no_package_scripts'] is True,'ACP evidence incomplete')
    require(obj['runtime_verified'] is False and obj['release_ready'] is False and obj['dependency_closure_complete'] is False,'ACP proof not partial')
    snap='@mcpc-tech/acp-ai-provider@0.2.8'
    require(snap in context['selected'],'ACP optional package outside selected closure')
    # Its original review used pre-Raft lock. The exact package resolution and
    # full peer snapshot must equal the current lock before using the receipt.
    require(obj['lock_snapshot']==lock['snapshots'][snap],'ACP snapshot changed since prior review')
    require(obj['archive_sha512_integrity']==lock_integrity(lock,snap),'ACP lock integrity changed')
    pkg_deps={}
    # The old review receipt includes package.json as exact member, but not a
    # normalizable semver field. Read that exact reviewed text only after tar
    # archive and member digests and member identity are established.
    raw=read_regular(archive_path,32*1024*1024)
    require(sha(raw)==obj['archive_sha256'] and 'sha512-'+base64.b64encode(hashlib.sha512(raw).digest()).decode()==obj['archive_sha512_integrity'],'ACP archive digest mismatch')
    with tarfile.open(fileobj=io.BytesIO(raw),mode='r:gz') as t:
        members=t.getmembers()
        expected={r['path']:r for r in obj['archive_members']}
        require(len(members)==len(expected) and {m.name for m in members}=={'package/'+p for p in expected} and all(m.isfile() for m in members),'ACP member inventory changed')
        pkg=t.extractfile('package/package.json').read()
        require(sha(pkg)==expected['package.json']['sha256'],'ACP package metadata digest mismatch')
        pkg_deps=exact_json(pkg)['dependencies']
    notice=next(r for r in obj['archive_members'] if r['path']=='LICENSE')
    return {'snapshot':snap,'name':obj['package'],'version':obj['version'],'archive_path':archive_path,
            'archive_sha256':obj['archive_sha256'],'archive_sha512_integrity':obj['archive_sha512_integrity'],'archive_bytes':obj['archive_bytes'],
            'members':[{'path':r['path'],'sha256':r['sha256'],'size':r['size'],'kind':'regular-utf8-text'} for r in obj['archive_members']],
            'license':{'spdx':obj['license_evidence']['source_license'],'notices':[{'path':'LICENSE','sha256':notice['sha256'],'size':notice['size']}]},
            'registry_signature_verified':True,'provenance':obj['provenance'],'package_json_dependencies':pkg_deps,'snapshot_dependencies':lock['snapshots'][snap].get('dependencies',{}),
            'snapshot_optional_dependencies':lock['snapshots'][snap].get('optionalDependencies',{}),'lifecycle_scripts':{},
            'review_receipt_sha256':digest,'review_source_commit':obj['tori_source_commit']}

def package_root(spec):
    return '/'.join(spec.split('/')[:2]) if spec.startswith('@') else spec.split('/')[0]

def main(a):
    output,protected=preflight_cli_paths(a)
    repo=a.repo;pkg_b,lock_b,tree=exact_source(repo,a.commit)
    pkg=exact_json(pkg_b);lock=parse_lock(lock_b,a.pyyaml_root,a.pyyaml_source_sha256);lock_sha=sha(lock_b)
    plan=pinned_json(a.closure,a.closure_sha256)
    require(plan['lock_sha256']==lock_sha,'current exact lock differs from review plan')
    readback=pinned_json(a.compile_proof_dir/'readback.json',a.compile_proof_sha256)
    require(readback['source_commit']==a.commit and readback['receipts_byte_identical'] is True and readback['runtime_executed'] is False and readback['release_ready'] is False,'current compile proof mismatch')
    check=readback['run_proof'][0]
    compiled=pinned_json(a.compile_proof_dir/'run1.compile-receipt.json',check['compile-receipt.json'])
    audit=pinned_json(a.compile_proof_dir/'run1.static-traversal.json',check['static-traversal.json'])
    require(compiled['source_commit']==a.commit and compiled['release_ready'] is False and not audit['eager_third_party'],'current compiled receipt mismatch')
    source_roots={package_root(s) for s in compiled['dependency_closure']['external_specifiers']}
    eager_roots={package_root(s) for s in audit['server_static_third_party']}
    require(source_roots==set(plan['root_selections']) and eager_roots==set(plan['eager_roots']),'current graph differs from reviewed lock plan')
    selected_roots=eager_roots if a.scope=='eager-server-platform-optional' else source_roots
    selection={k:plan['root_selections'][k] for k in selected_roots}
    p=plan['plans']['linux-x64-glibc'][a.scope]
    expected=set(p['snapshots'])
    require({tarball_key(s) for s in expected}==set(p['tarballs']),'closure tarball records disagree')
    context=validate_graph(lock,pkg,selection,plan['conditional_root_choices'],expected)
    approved=[]
    for path,digest in a.receipt:
        approved.extend(adapt_eager_receipt(Path(path).absolute(),digest,lock,context,lock_sha,a.closure_sha256))
    if a.acp:
        path,digest,archive=a.acp
        approved.append(adapt_acp_receipt(Path(path).absolute(),digest,Path(archive).absolute(),lock,context))
    manifest=materialize(context,approved,output,require_complete=a.require_complete,protected_inputs=protected,
        source_info={'source_commit':a.commit,'source_tree':tree,'lock_sha256':lock_sha,
                     'closure_review_source_commit':plan['source_commit'],'closure_review_sha256':a.closure_sha256,
                     'compile_receipt_sha256':check['compile-receipt.json'],'scope':a.scope,
                     'materializer_sha256':sha(Path(__file__).read_bytes()),'lock_parser_tooling':'PyYAML 6.0.3 pure-Python source-only (local reviewed parsing tool, no dependency installation)',
                     'lock_parser_source_inventory_sha256':a.pyyaml_source_sha256})
    digest=sha((output/'manifest.json').read_bytes());proof=verify_stage(output,digest)
    print('PRIVATE INERT:',manifest['snapshot_count_materialized'],'of',manifest['snapshot_count_selected'],'exact snapshots; unresolved',len(manifest['missing_snapshots']),'; not runtime or release; static readback',proof)
if __name__=='__main__':
    import sys
    if len(sys.argv)>1 and sys.argv[1]=='verify':
        verify=argparse.ArgumentParser(description='Verify exact private inert text package stage')
        verify.add_argument('--stage',required=True,type=Path)
        verify.add_argument('--manifest-sha256',required=True)
        a=verify.parse_args(sys.argv[2:])
        try:
            print(json.dumps(verify_stage(a.stage,a.manifest_sha256),indent=2))
        except (MaterializerError,ValueError,KeyError,TypeError,OSError) as e:
            verify.exit(2,'Blocked: '+str(e)+'\n')
        sys.exit(0)
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--repo',required=True,type=Path)
    parser.add_argument('--commit',required=True)
    parser.add_argument('--pyyaml-root',required=True,type=Path)
    parser.add_argument('--pyyaml-source-sha256',required=True)
    parser.add_argument('--closure',required=True,type=Path)
    parser.add_argument('--closure-sha256',required=True)
    parser.add_argument('--compile-proof-dir',required=True,type=Path)
    parser.add_argument('--compile-proof-sha256',required=True)
    parser.add_argument('--scope',choices=['eager-server-platform-optional','full-static-source-platform-optional'],default='eager-server-platform-optional')
    parser.add_argument('--receipt',nargs=2,action='append',default=[],metavar=('PATH','SHA256'))
    parser.add_argument('--acp',nargs=3,metavar=('RECEIPT','SHA256','ARCHIVE'))
    parser.add_argument('--out',required=True,type=Path)
    parser.add_argument('--require-complete',action='store_true')
    try:main(parser.parse_args())
    except (MaterializerError,ValueError,KeyError,TypeError,OSError,tarfile.TarError) as e:
        parser.exit(2,'Blocked: '+str(e)+'\n')
