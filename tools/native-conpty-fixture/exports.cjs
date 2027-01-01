"use strict";
// Only the reviewed local module initialization and exported function names.
// No terminal/console/pipe/process methods are called, including cleanup.
const path=require("node:path");
const assert=require("node:assert/strict");
assert.equal(process.platform,"win32");
assert.equal(process.arch,"x64");
assert.equal(process.version,"v24.24.0");
assert.equal(process.versions.modules,"137");
assert.equal(process.versions.napi,"10");
assert.equal(process.argv.length,4);
const inputs=process.argv.slice(2);
assert(inputs.every(p=>path.isAbsolute(p)));
assert.equal(path.dirname(inputs[0]),path.dirname(inputs[1]));
assert.deepEqual(inputs.map(p=>path.basename(p)),["conpty.node","conpty_console_list.node"]);
function observe(p, names){
  const addon=require(p);
  assert.deepEqual(Object.keys(addon).sort(),names);
  for(const key of names) assert.equal(typeof addon[key],"function");
  return names;
}
const conpty=observe(inputs[0],["clear","connect","kill","resize","startProcess"]);
const list=observe(inputs[1],["getConsoleProcessList"]);
process.stdout.write(JSON.stringify({target:"windows-x64",nodeVersion:process.version,moduleABI:137,napiVersion:10,
  conpty,conpty_console_list:list,calledNativeMethods:false,applicationRuntimeVerified:false,releaseReady:false})+"\n");
