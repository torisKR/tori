"use strict";
const {test}=require("node:test");
const assert=require("node:assert/strict");
const fs=require("node:fs");
const os=require("node:os");
const path=require("node:path");
const {observe}=require("./resolve.cjs");

const names=["database.js","index.js","methods/aggregate.js","methods/backup.js","methods/function.js",
  "methods/inspect.js","methods/pragma.js","methods/serialize.js","methods/table.js","methods/transaction.js",
  "methods/wrappers.js","sqlite-error.js","util.js"];
const tries=[
  ["module_root","build","bindings"],["module_root","build","Debug","bindings"],["module_root","build","Release","bindings"],
  ["module_root","out","Debug","bindings"],["module_root","Debug","bindings"],["module_root","out","Release","bindings"],
  ["module_root","Release","bindings"],["module_root","build","default","bindings"],["module_root","compiled","version","platform","arch","bindings"],
  ["module_root","addon-build","release","install-root","bindings"],["module_root","addon-build","debug","install-root","bindings"],
  ["module_root","addon-build","default","install-root","bindings"],["module_root","lib","binding","nodePreGyp","bindings"]
];
function setup(t) {
  const root=fs.mkdtempSync(path.join(os.tmpdir(),"tori-resolver-inert-"));
  // Only this fixture-owned temp directory is removed; no runtime or user files.
  t.after(()=>fs.rmSync(root,{recursive:true,force:true}));
  function put(rel,raw){const p=path.join(root,rel);fs.mkdirSync(path.dirname(p),{recursive:true});fs.writeFileSync(p,raw);}
  put("node_modules/better-sqlite3/package.json",'{"name":"better-sqlite3","main":"lib/index.js"}');
  put("node_modules/bindings/package.json",'{"name":"bindings","main":"bindings.js"}');
  put("node_modules/file-uri-to-path/package.json",'{"name":"file-uri-to-path","main":"index.js"}');
  for(const n of names) put("node_modules/better-sqlite3/lib/"+n,"throw Error('must not evaluate');\n");
  put("node_modules/better-sqlite3/lib/database.js","throw Error('must not evaluate'); require('bindings');");
  put("node_modules/better-sqlite3/lib/index.js","throw Error('must not evaluate'); require('./database');");
  const binding="throw Error('must not evaluate'); require('file-uri-to-path');\nvar defaults={try: [\n"+
    tries.map(x=>"["+x.map(y=>"'"+y+"'").join(", ")+"]").join(",\n")+"\n]\n  };";
  put("node_modules/bindings/bindings.js",binding);
  put("node_modules/file-uri-to-path/index.js","throw Error('must not evaluate'); require('path');");
  put("node_modules/better-sqlite3/build/Release/better_sqlite3.node","not a loadable native library");
  return {root,put,binding};
}
test("literal and native candidate resolution only, never evaluating throw or inert .node",t=>{
  const {root}=setup(t);
  const actual=observe(root);
  assert.equal(actual.literalEdgesResolved,4);
  assert.equal(actual.nativeCandidates[2][0],actual.nativeCandidates[2][1]);
  assert.equal(actual.nativeCandidates.filter(x=>x[1]!==null).length,1);
  assert.equal(actual.packageEvaluated,false);
  assert.equal(actual.nativeAddonLoadedByResolver,false);
});
test("refuse earlier alternate native file",t=>{
  const {root,put}=setup(t);put("node_modules/better-sqlite3/build/better_sqlite3.node","unexpected candidate");
  assert.throws(()=>observe(root));
});
test("refuse altered reviewed binding order",t=>{
  const {root,put,binding}=setup(t);
  put("node_modules/bindings/bindings.js",binding.replace("'Release'","'Debug'"));
  assert.throws(()=>observe(root));
});
