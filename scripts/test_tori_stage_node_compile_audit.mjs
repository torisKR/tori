// Synthetic strings are parsed, never linked or executed.
import assert from 'node:assert/strict';
import{test}from'node:test';
import{auditStaticBoundary,normalizeVerifiedMetafileInput,verifyImportAttributes}from'./tori_stage_node_compile.mjs';
const input=(entry,chunk,extra={})=>({
 files:{
  'lib/server.mjs':entry,'lib/chunk-AAAA2222.mjs':chunk,...extra,
 },
 declared:{
  'lib/server.mjs':{static:[],dynamic:['lib/chunk-AAAA2222.mjs']},
  'lib/chunk-AAAA2222.mjs':{static:[],dynamic:[]},
  ...Object.fromEntries(Object.keys(extra).map(f=>[f,{static:[],dynamic:[]}]))
 },
 serverDynamic:'lib/chunk-AAAA2222.mjs',
 allowedExternal:new Set(['express']),
});
test('dynamic guarded server boundary has no eager external imports',()=>{
 const a=auditStaticBoundary(input('async function held(){return import("./chunk-AAAA2222.mjs")}', 'import "express";'));
 assert.deepEqual(a.eager_third_party,[]);
 assert.equal(a.server_dynamic_chunk_eager,false);
});
test('static external import in entry rejects even if not executed',()=>{
 assert.throws(()=>auditStaticBoundary(input('import "express";','')),/eager third-party/);
});
test('transitive static chunk cannot hoist guarded server',()=>{
 const src=input('import "./chunk-AAAA2222.mjs";','import "express";');
 src.declared['lib/server.mjs']={static:['lib/chunk-AAAA2222.mjs'],dynamic:[]};
 assert.throws(()=>auditStaticBoundary(src),/eager third-party|guarded server chunk/);
});
test('parsed static relative request cannot be omitted from compiler graph',()=>{
 assert.throws(()=>auditStaticBoundary(input('import "./chunk-AAAA2222.mjs";','')),/static graph differs/);
});
test('pre-main parse cannot resolve unlisted local output',()=>{
 assert.throws(()=>auditStaticBoundary(input('import "./missing.mjs";','')),/unlisted local/);
});
test('unreachable extra chunk is rejected',()=>{
 assert.throws(()=>auditStaticBoundary(input('async function held(){return import("./chunk-AAAA2222.mjs")}','',{'lib/chunk-BBBB2222.mjs':''})),/unreachable/);
});

const palette='shared/themes/base46/themes.json';
const records={[palette]:{kind:'json'},'electron/server.ts':{kind:'source'},'electron/support/pack.md':{kind:'raw'}};
test('exact JSON import attribute metafile input canonicalizes to approved palette',()=>{
 assert.equal(normalizeVerifiedMetafileInput("verified-source:"+palette+" with { type: 'json' }",records),palette);
 assert.equal(normalizeVerifiedMetafileInput('verified-source:'+palette,records),palette);
 assert.doesNotThrow(()=>verifyImportAttributes(palette,{type:'json'}));
});
test('attribute decorations cannot authorize a different path, loader or type',()=>{
 for(const input of [
  "verified-source:electron/server.ts with { type: 'json' }",
  "verified-raw:"+palette+" with { type: 'json' }",
  "verified-source:"+palette+" with { type: 'javascript' }",
  "verified-source:"+palette+" with { type: 'json', unsafe: 'yes' }",
  "verified-source:unknown.json with { type: 'json' }",
 ]) assert.throws(()=>normalizeVerifiedMetafileInput(input,records),/unverified compiler input|unreviewed import attribute/);
 for(const [path,attrs] of [
  ['electron/server.ts',{type:'json'}],[palette,{type:'javascript'}],[palette,{type:'json',unsafe:'yes'}],
 ])assert.throws(()=>verifyImportAttributes(path,attrs),/unreviewed import attribute/);
});
