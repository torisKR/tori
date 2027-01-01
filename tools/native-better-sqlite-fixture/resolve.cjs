"use strict";
// Non-evaluating observation: only trusted builtins, exact source text reads,
// and createRequire().resolve(). No package require(), binding invocation,
// native addon loading, database constructor, lifecycle or application.
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const {createRequire, isBuiltin} = require("node:module");

const expectedBindingsTry = [
  ["module_root","build","bindings"],
  ["module_root","build","Debug","bindings"],
  ["module_root","build","Release","bindings"],
  ["module_root","out","Debug","bindings"],
  ["module_root","Debug","bindings"],
  ["module_root","out","Release","bindings"],
  ["module_root","Release","bindings"],
  ["module_root","build","default","bindings"],
  ["module_root","compiled","version","platform","arch","bindings"],
  ["module_root","addon-build","release","install-root","bindings"],
  ["module_root","addon-build","debug","install-root","bindings"],
  ["module_root","addon-build","default","install-root","bindings"],
  ["module_root","lib","binding","nodePreGyp","bindings"]
];
const wr = ["database.js","index.js","methods/aggregate.js","methods/backup.js","methods/function.js",
  "methods/inspect.js","methods/pragma.js","methods/serialize.js","methods/table.js","methods/transaction.js",
  "methods/wrappers.js","sqlite-error.js","util.js"];
const leaves = [
  ...wr.map(x => "node_modules/better-sqlite3/lib/"+x),
  "node_modules/bindings/bindings.js","node_modules/file-uri-to-path/index.js"
].sort();

function observe(root) {
  assert.equal(path.resolve(root),root);
  const beforeCache=Object.keys(require.cache).sort();
  const absolute=rel=>path.join(root,...rel.split("/"));
  const relative=p=>{
    const rel=path.relative(root,p);
    assert(rel && rel!==".." && !rel.startsWith(".."+path.sep) && !path.isAbsolute(rel));
    return rel.split(path.sep).join("/");
  };
  const resolver=createRequire(absolute("fixture-caller.cjs"));
  const entry=relative(resolver.resolve("better-sqlite3"));
  const edges=[];
  for (const leaf of leaves) {
    const body=fs.readFileSync(absolute(leaf),"utf8");
    const literals=[...new Set([...body.matchAll(/\brequire\(\s*(['"])([^'"\r\n]+)\1\s*\)/g)].map(m=>m[2]))].sort();
    const local=createRequire(absolute(leaf));
    for (const spec of literals) {
      const found=local.resolve(spec);
      if (isBuiltin(spec)) { assert.equal(found,spec); edges.push([leaf,spec,"builtin:"+spec]); }
      else edges.push([leaf,spec,relative(found)]);
    }
  }
  // Source-backed reviewed default candidate inventory. Parse the pinned
  // literal array tokens as data, never evaluate bindings.js.
  const bindingSource=fs.readFileSync(absolute("node_modules/bindings/bindings.js"),"utf8");
  const block=bindingSource.match(/\btry:\s*\[([\s\S]*?)\]\s*\n\s*};/);
  assert(block);
  const extracted=[...block[1].matchAll(/\[\s*('[A-Za-z_.0-9-]+'(?:\s*,\s*'[A-Za-z_.0-9-]+')*)\s*\]/g)]
    .map(m=>[...m[1].matchAll(/'([A-Za-z_.0-9-]+)'/g)].map(x=>x[1]));
  assert.deepEqual(extracted,expectedBindingsTry);
  // Deliberately model the known caller directory, not stack discovery
  // in bindings.getFileName() or invocation of bindings/getRoot().
  const caller=absolute("node_modules/better-sqlite3/lib/database.js");
  let moduleRoot=path.dirname(caller);
  while(!fs.existsSync(path.join(moduleRoot,"package.json")) && !fs.existsSync(path.join(moduleRoot,"node_modules"))) {
    const parent=path.dirname(moduleRoot); assert(parent!==moduleRoot); relative(parent); moduleRoot=parent;
  }
  assert.equal(relative(moduleRoot),"node_modules/better-sqlite3");
  const substitutions={module_root:moduleRoot,bindings:"better_sqlite3.node",compiled:"compiled",version:"24.24.0",
    platform:"win32",arch:"x64",nodePreGyp:"node-v137-win32-x64"};
  const nativeResolver=createRequire(absolute("node_modules/bindings/bindings.js"));
  const nativeCandidates=[];
  for (const parts of extracted) {
    const candidate=path.join(...parts.map(x=>substitutions[x]||x));
    const key=relative(candidate);
    let found=null;
    try { found=relative(nativeResolver.resolve(candidate)); }
    catch(e) { if(e.code!=="MODULE_NOT_FOUND") throw e; }
    nativeCandidates.push([key,found]);
  }
  assert.equal(nativeCandidates.length,13);
  assert.equal(nativeCandidates.filter(x=>x[1]!==null).length,1);
  assert.deepEqual(nativeCandidates[2],[
    "node_modules/better-sqlite3/build/Release/better_sqlite3.node",
    "node_modules/better-sqlite3/build/Release/better_sqlite3.node"
  ]);
  assert.deepEqual(Object.keys(require.cache).sort(),beforeCache);
  return {entry,edges,sourceFilesObserved:leaves.length,literalEdgesResolved:edges.length,nativeCandidates,
    nativeCandidateCount:nativeCandidates.length,packageEvaluated:false,nativeAddonLoadedByResolver:false,
    normalBindingInvoked:false,runtimeVerified:false,releaseReady:false};
}
module.exports={observe};
if(require.main===module) {
  assert.equal(process.platform,"win32");
  assert.equal(process.arch,"x64");
  assert.equal(process.version,"v24.24.0");
  assert.equal(process.versions.modules,"137");
  for(const key of ["NODE_PATH","NODE_OPTIONS","NODE_BINDINGS_COMPILED_DIR","NODE_BINDINGS_ARROW"]) {
    assert.equal(process.env[key],undefined);
  }
  assert.equal(process.argv.length,3);
  process.stdout.write(JSON.stringify({target:"windows-x64",nodeVersion:process.version,moduleABI:137,
    ...observe(process.argv[2])})+"\n");
}
