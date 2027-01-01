import test from "node:test";
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { parseStatic } from "./parse.mjs";

function fixture() {
  const workers = ["messageScan","embedding","whisper","jpegEncoder","presentationCompiler","presentationRenderer","presentationMaterialExtractor"];
  const names = ["lib/server.mjs",...workers.map(n=>`lib/${n}.worker.js`),"lib/chunk-ABCDEFGH.mjs"];
  const text = Object.fromEntries(names.map(n=>[n,"export {};"]));
  text["lib/server.mjs"] = 'export {}; import("./chunk-ABCDEFGH.mjs"); throw new Error("must not execute");';
  text["lib/chunk-ABCDEFGH.mjs"] = 'import x from "missing-fixture-package"; import path from "node:path"; throw new Error("must not evaluate");';
  const records=Object.fromEntries(names.map(n=>[n,{static:[],dynamic:[],builtin:[],third_party:[]}]));
  records["lib/server.mjs"].dynamic=["lib/chunk-ABCDEFGH.mjs"];
  records["lib/chunk-ABCDEFGH.mjs"].builtin=["node:path"];
  records["lib/chunk-ABCDEFGH.mjs"].third_party=["missing-fixture-package"];
  const sha=s=>createHash("sha256").update(s).digest("hex");
  return {files:names.map(path=>({path,text:text[path],sha256:sha(text[path])})),records};
}
test("actual syntax and static imports without evaluating top-level throw or resolving missing package",()=>{
  const x=fixture();const r=parseStatic(x);
  assert.equal(r.files,9);assert.deepEqual(r.records["lib/chunk-ABCDEFGH.mjs"].third_party,["missing-fixture-package"]);
});
test("wrong static graph and tampered bytes rejected",()=>{
  const x=fixture();x.records["lib/chunk-ABCDEFGH.mjs"].third_party=[];
  assert.throws(()=>parseStatic(x),/static import graph/);
  const y=fixture();y.files[0].text+="!";
  assert.throws(()=>parseStatic(y),/digest mismatch/);
});
test("unknown or aliased names rejected",()=>{
  const x=fixture();x.files[8].path="lib/chunk-abcdefgh.mjs";
  assert.throws(()=>parseStatic(x),/parse names/);
});
