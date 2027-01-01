// Private compile-only esbuild driver. No target code link, evaluation or execution.
import path from 'node:path';
import vm from 'node:vm';
import {readFileSync,writeFileSync,lstatSync,mkdirSync} from 'node:fs';
import {createHash} from 'node:crypto';
import {createRequire,isBuiltin} from 'node:module';
import {fileURLToPath} from 'node:url';

const sha=b=>createHash('sha256').update(b).digest('hex');
const sorted=a=>[...new Set(a)].sort();
const equal=(a,b)=>JSON.stringify(sorted(a))===JSON.stringify(sorted(b));
const basename=p=>path.posix.basename(p.split(path.sep).join('/'));
const reviewedJsonPalette='shared/themes/base46/themes.json';
const jsonAttributeSuffix=" with { type: 'json' }";

// Node's reviewed pure palette modules use import attributes for JSON.
// Accept only this one known JSON asset and exactly { type: 'json' }.
export function verifyImportAttributes(rel,attrs={}){
 const keys=Object.keys(attrs);
 if(keys.length && (rel!==reviewedJsonPalette || keys.length!==1 || keys[0]!=='type' || attrs.type!=='json'))
  throw Error('unreviewed import attribute on '+rel);
}

// esbuild emits separate metafile input labels for an import-attribute
// instance of the same file. Normalize only the exact reviewed label; all
// other decorations, paths and namespace/loader mismatches fail closed.
export function normalizeVerifiedMetafileInput(input,records){
 const m=input.match(/^(verified-source|verified-raw):(.+)$/);
 if(!m)throw Error('unverified compiler input '+input);
 let rel=m[2];
 if(rel.includes(' with {')){
  if(m[1]!=='verified-source'||rel!==reviewedJsonPalette+jsonAttributeSuffix||records[reviewedJsonPalette]?.kind!=='json')
   throw Error('unreviewed import attribute on '+input);
  rel=reviewedJsonPalette;
 }
 const rec=records[rel];
 if(!rec||!Object.hasOwn(records,rel)||(m[1]==='verified-raw')!==(rec.kind==='raw'))
  throw Error('unverified compiler input '+input);
 return rel;
}

export function auditStaticBoundary({files,declared,serverDynamic,allowedExternal}){
 const names=Object.keys(files);
 if(!names.includes('lib/server.mjs')||!names.includes(serverDynamic)||!equal(names,Object.keys(declared)))throw Error('missing entry or compiler graph node');
 const records={};
 for(const n of names){
  // Syntax parse and static requests only. Never call link/evaluate.
  const m=new vm.SourceTextModule(files[n]);
  const local=[],builtins=[],external=[];
  for(const spec of m.moduleRequests.map(x=>x.specifier)){
   if(spec.startsWith('.')){
    const resolved=path.posix.normalize(path.posix.join(path.posix.dirname(n),spec));
    if(!Object.hasOwn(files,resolved))throw Error('unlisted local static import '+resolved);
    local.push(resolved);
   }else if(isBuiltin(spec))builtins.push(spec);
   else {
    if(!allowedExternal.has(spec))throw Error('unreviewed external static import '+spec);
    external.push(spec);
   }
  }
  if(!equal(local,declared[n].static))throw Error('parsed static graph differs from compiler metafile: '+n);
  for(const dst of declared[n].dynamic)if(!Object.hasOwn(files,dst))throw Error('unlisted local dynamic output '+dst);
  records[n]={static:sorted(local),dynamic:sorted(declared[n].dynamic),builtin:sorted(builtins),third_party:sorted(external)};
 }
 function traversal(starts,includeDynamic){
  const seen=new Set(),todo=[...starts];
  while(todo.length){
   const f=todo.pop();
   if(seen.has(f))continue;
   if(!records[f])throw Error('unlisted local output '+f);
   seen.add(f);
   todo.push(...records[f].static);
   if(includeDynamic)todo.push(...records[f].dynamic);
  }
  return sorted(seen);
 }
 const eager=traversal(['lib/server.mjs'],false);
 const eagerThird=sorted(eager.flatMap(f=>records[f].third_party));
 if(eagerThird.length)throw Error('eager third-party import before guarded server: '+eagerThird.join(', '));
 if(eager.includes(serverDynamic))throw Error('guarded server chunk eagerly imported');
 if(!eager.some(f=>records[f].dynamic.includes(serverDynamic)))throw Error('missing real dynamic server boundary');
 const roots=names.filter(n=>n==='lib/server.mjs'||n.endsWith('.worker.js'));
 const reachable=traversal(roots,true);
 if(!equal(reachable,names))throw Error('unreachable emitted local output');
 const serverClosure=traversal([serverDynamic],false);
 return{
  eager_files:eager,eager_third_party:eagerThird,eager_builtins:sorted(eager.flatMap(f=>records[f].builtin)),
  server_dynamic_chunk:serverDynamic,server_dynamic_chunk_eager:false,
  server_static_files:serverClosure,server_static_third_party:sorted(serverClosure.flatMap(f=>records[f].third_party)),
  worker_count:roots.length-1,records,
  local_edges:Object.fromEntries(names.sort().map(n=>[n,sorted([...records[n].static,...records[n].dynamic])])),
 };
}

async function run(base){
 const source=path.join(base,'source');
 const input=JSON.parse(readFileSync(path.join(base,'compiler-inputs.json'),'utf8'));
 const records=input.source_records;
 const externals=new Set(input.external_specifiers);
 const roots=new Set(input.entries);
 const edges=new Map(input.edges.map(r=>[r.from+'\0'+r.specifier,r.to]));
 const raw=new Set(input.raw_allowlist);
 const relative=f=>{
  const rel=path.relative(source,f).split(path.sep).join('/');
  if(!rel||rel==='..'||rel.startsWith('../')||path.isAbsolute(rel))throw Error('outside reviewed stage path');
  return rel;
 };
 const checkedCompiler=rel=>{
  const rec=input.compiler.flatMap(x=>x.files).find(f=>f.path===rel);
  const p=path.join(base,rel);
  if(!rec||lstatSync(p).isSymbolicLink()||sha(readFileSync(p))!==rec.sha256)throw Error('compiler digest mismatch');
  return p;
 };
 process.env.ESBUILD_BINARY_PATH=checkedCompiler('compiler/native/esbuild');
 const esbuild=createRequire(import.meta.url)(checkedCompiler('compiler/api/lib/main.js'));
 if(esbuild.version!=='0.27.2')throw Error('wrong compiler API version');
 const loaders={'.ts':'ts','.mts':'ts','.cts':'ts','.js':'js','.mjs':'js','.cjs':'js','.tsx':'tsx','.jsx':'jsx','.json':'json'};
 const cfg=JSON.parse(readFileSync(path.join(source,'tsconfig.json'),'utf8').replace(/\/\*[\s\S]*?\*\//g,''));
 if(Object.hasOwn(cfg,'extends'))throw Error('unreviewed extended compiler configuration');
 const outdir=path.join(base,'compiled','lib');
 mkdirSync(path.join(base,'compiled'),{mode:0o700});
 mkdirSync(outdir,{mode:0o700});
 const contents={},fileRows=[],metafiles=[],declared={},allRead=new Set,emittedExternal=new Set;
 let serverDynamic;
 try{
  for(const entry of input.entries){
   if(!roots.has(entry))throw Error('unreviewed entry');
   const reads=new Set;
   function verified(rel,kinds){
    const r=records[rel],p=path.join(source,rel),s=lstatSync(p);
    if(!r||!kinds.includes(r.kind)||!s.isFile()||s.isSymbolicLink())throw Error('unreviewed compile input '+rel);
    const data=readFileSync(p);
    if(sha(data)!==r.sha256)throw Error('changed compile input '+rel);
    reads.add(rel);allRead.add(rel);
    return data;
   }
   const plugin={
    name:'verified-local-only',
    setup(build){
     build.onResolve({filter:/.*/},args=>{
      if(args.kind==='entry-point'){
       if(relative(args.path)!==entry)throw Error('wrong compile entry');
       return{path:entry,namespace:'verified-source'};
      }
      if(args.namespace!=='verified-source')throw Error('unexpected importer namespace');
      const spec=args.path,from=args.importer;
      if(!Object.hasOwn(records,from))throw Error('unreviewed virtual importer');
      if(spec.startsWith('.')||spec.startsWith('/')||spec.endsWith('?raw')){
       const rel=edges.get(from+'\0'+spec);
       const rec=records[rel];
       if(!rec)throw Error('unapproved local dependency '+from+' -> '+spec);
       if(spec.endsWith('?raw')!==(rec.kind==='raw'))throw Error('raw loader mismatch');
       verifyImportAttributes(rel,args.with);
       return{path:rel,namespace:rec.kind==='raw'?'verified-raw':'verified-source'};
      }
      if(!isBuiltin(spec)&&!externals.has(spec))throw Error('unapproved external import '+spec);
      verifyImportAttributes(spec,args.with);
      return{path:spec,external:true};
     });
     build.onLoad({filter:/.*/,namespace:'verified-source'},args=>{
      const rel=args.path,loader=loaders[path.extname(rel)];
      if(!loader)throw Error('unreviewed file loader');
      verifyImportAttributes(rel,args.with);
      return{contents:verified(rel,['source','json']),loader};
     });
     build.onLoad({filter:/.*/,namespace:'verified-raw'},args=>{
      const rel=args.path;
      if(!raw.has(rel))throw Error('unapproved raw path');
      verifyImportAttributes(rel,args.with);
      return{contents:'export default '+JSON.stringify(new TextDecoder('utf-8',{fatal:true}).decode(verified(rel,['raw'])))+';',loader:'js'};
     });
    },
   };
   const main=entry==='electron/headless/server-entry.ts';
   const worker=basename(entry).replace(/\.ts$/,'.js');
   const stem=main?'server.mjs':worker;
   const prefix=main?'server':'worker';
   const banner=(main?['// alma-version: '+input.version]:[]).concat([
    '// PRIVATE COMPILE-ONLY: not a runtime, installer or release',
    'import { createRequire as __'+prefix+'_createRequire } from "module";',
    'import { fileURLToPath as __'+prefix+'_fileURLToPath } from "url";',
    'import { dirname as __'+prefix+'_dirname } from "path";',
    'const require = __'+prefix+'_createRequire(import.meta.url);',
    'var __filename = __'+prefix+'_fileURLToPath(import.meta.url);',
    'var __dirname = __'+prefix+'_dirname(__filename);',
   ]).concat(main?['var module = { exports: {} };']:[]).join('\n');
   const outputOptions=main?{
    entryPoints:{server:path.join(source,entry)},outdir,splitting:true,outExtension:{'.js':'.mjs'},chunkNames:'chunk-[hash]',
   }:{
    entryPoints:[path.join(source,entry)],outfile:path.join(outdir,worker),splitting:false,
   };
   // Keep chunks beside real worker outputs to preserve dirname-based paths.
   // Full runtime/import.meta.url semantics still require separate verification.
   const b=await esbuild.build({
    ...outputOptions,absWorkingDir:source,write:false,bundle:true,platform:'node',format:'esm',target:'node18',
    packages:'external',minify:true,charset:'ascii',sourcemap:false,treeShaking:true,
    tsconfigRaw:cfg,define:main?{__ALMA_VERSION__:JSON.stringify(input.version)}:{},
    banner:{js:banner},metafile:true,logLevel:'silent',plugins:[plugin],
   });
   if(b.errors.length||b.warnings.length)throw Error('compiler errors or warnings: '+JSON.stringify(b.errors.concat(b.warnings)));
   if(main?b.outputFiles.length<2:b.outputFiles.length!==1)throw Error('unexpected output count '+entry);
   for(const n of Object.keys(b.metafile.inputs)){
    const rel=normalizeVerifiedMetafileInput(n,records);
    if(!reads.has(rel))throw Error('unverified compiler input '+n);
   }
   const thisPaths=new Set;
   for(const f of b.outputFiles){
    if(path.dirname(f.path)!==outdir)throw Error('outside compile-only output path');
    const n=basename(f.path),p='lib/'+n;
    const role=n==='server.mjs'?'node-server':n===worker&&!main?'node-worker':main&&/^chunk-[A-Z2-7]{8}\.mjs$/.test(n)?'node-chunk':null;
    if(!role||Object.hasOwn(contents,p))throw Error('unexpected or duplicate output '+p);
    thisPaths.add(p);
    const bytes=f.contents;
    contents[p]=Buffer.from(bytes).toString('utf8');
    fileRows.push({role,path:p,sha256:sha(bytes),size:bytes.length});
    writeFileSync(f.path,bytes,{flag:'wx',mode:0o400});
   }
   const metaOut=Object.entries(b.metafile.outputs);
   if(metaOut.length!==thisPaths.size)throw Error('compiler metafile output mismatch');
   for(const [metaPath,o] of metaOut){
    const full=path.resolve(source,metaPath),p='lib/'+basename(full);
    if(path.dirname(full)!==outdir||!thisPaths.has(p)||Object.hasOwn(declared,p))throw Error('unverified metafile output path');
    const staticLocal=[],dynamicLocal=[];
    for(const imp of o.imports){
     if(imp.external){
      if(!isBuiltin(imp.path)){
       if(!externals.has(imp.path))throw Error('unreviewed emitted package import '+imp.path);
       emittedExternal.add(imp.path);
      }
      continue;
     }
     const target=path.resolve(source,imp.path),n='lib/'+basename(target);
     if(path.dirname(target)!==outdir||!thisPaths.has(n))throw Error('unlisted compiler local edge');
     if(imp.kind==='import-statement')staticLocal.push(n);
     else if(imp.kind==='dynamic-import')dynamicLocal.push(n);
     else throw Error('unreviewed local import kind '+imp.kind);
    }
    declared[p]={static:sorted(staticLocal),dynamic:sorted(dynamicLocal)};
    if(o.entryPoint==='verified-source:electron/server.ts'){
     if(serverDynamic)throw Error('duplicate actual server chunk');
     serverDynamic=p;
    }
   }
   const metaFile=stem+'.metafile.json';
   const metaBytes=JSON.stringify(b.metafile,null,2)+'\n';
   writeFileSync(path.join(base,metaFile),metaBytes,{flag:'wx',mode:0o400});
   metafiles.push({entry,file:metaFile,sha256:sha(metaBytes),input_count:reads.size,output_count:b.outputFiles.length});
   console.log('COMPILE ONLY',stem,b.outputFiles.length,'outputs',reads.size,'verified inputs');
  }
  if(!equal(allRead,Object.keys(records)))throw Error('reviewed source inventory and actual input union differ');
  const audit=auditStaticBoundary({files:contents,declared,serverDynamic,allowedExternal:externals});
  const manifest={
   files:fileRows.sort((a,b)=>a.path.localeCompare(b.path)),
   external_specifiers:sorted(externals),local_edges:audit.local_edges,
   eager_third_party:audit.eager_third_party,server_dynamic_chunk_eager:audit.server_dynamic_chunk_eager,
  };
  writeFileSync(path.join(base,'compiler-outputs.json'),JSON.stringify(manifest,null,2)+'\n',{flag:'wx',mode:0o400});
  writeFileSync(path.join(base,'static-traversal.json'),JSON.stringify({...audit,
   compiler_version:esbuild.version,verified_input_count:allRead.size,
   emitted_external_specifiers:sorted(emittedExternal),source_external_specifiers:sorted(externals),
   metafiles,execution:'syntax parse only; no module linking or evaluation'},null,2)+'\n',{flag:'wx',mode:0o400});
 }finally{esbuild.stop()}
}

if(process.argv[1]&&path.resolve(process.argv[1])===fileURLToPath(import.meta.url)){
 run(path.resolve(process.argv[2])).catch(e=>{console.error(String(e));process.exitCode=1});
}
