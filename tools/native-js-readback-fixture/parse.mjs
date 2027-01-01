// Parse only reviewed transferred module text. No linking, evaluation,
// dynamic loading, dependency resolution, filesystem module lookup or app.
import vm from "node:vm";
import path from "node:path";
import { isBuiltin } from "node:module";
import { readFileSync } from "node:fs";
import { createHash } from "node:crypto";
import { fileURLToPath } from "node:url";

const sorted = xs => [...new Set(xs)].sort();
const equal = (a,b) => JSON.stringify(sorted(a)) === JSON.stringify(sorted(b));
const pattern = /^lib\/(?:server\.mjs|(?:messageScan|embedding|whisper|jpegEncoder|presentationCompiler|presentationRenderer|presentationMaterialExtractor)\.worker\.js|chunk-[A-Z2-7]{8}\.mjs)$/;
const sha = s => createHash("sha256").update(s, "utf8").digest("hex");

export function parseStatic(input) {
  if (!input || typeof input !== "object" || !Array.isArray(input.files) || !input.records) throw Error("invalid parse inventory");
  const names = input.files.map(row => row.path);
  if (names.length < 9 || names.length > 512 || names.some(n => typeof n !== "string" || !pattern.test(n)) ||
      names.length !== new Set(names).size || !equal(names, Object.keys(input.records))) throw Error("invalid parse names");
  const nameSet = new Set(names);
  const observed = {};
  for (const row of input.files) {
    if (typeof row.text !== "string" || sha(row.text) !== row.sha256) throw Error("parser input digest mismatch");
    const want = input.records[row.path];
    // Syntax parse and static module requests only, never module.link(),
    // module.evaluate(), import(), require(), or module-resolution access.
    const module = new vm.SourceTextModule(row.text);
    const local = [], builtin = [], external = [];
    for (const request of module.moduleRequests) {
      const spec = request.specifier;
      if (spec.startsWith(".")) {
        const dest = path.posix.normalize(path.posix.join(path.posix.dirname(row.path), spec));
        if (!nameSet.has(dest)) throw Error("unlisted static local dependency");
        local.push(dest);
      } else if (isBuiltin(spec)) builtin.push(spec);
      else external.push(spec);
    }
    if (!equal(local, want.static) || !equal(builtin, want.builtin) || !equal(external, want.third_party)) throw Error("target static import graph differs");
    observed[row.path] = {static:sorted(local),builtin:sorted(builtin),third_party:sorted(external)};
  }
  return {files:names.length,records:observed};
}

function main() {
  if (process.platform !== "win32" || process.arch !== "x64" || process.version !== "v24.24.0" || process.versions.modules !== "137") throw Error("official Windows x64 Node runtime identity required");
  const raw = readFileSync(0);
  if (raw.length < 1 || raw.length > 32*1024*1024) throw Error("parse input bound");
  const result = parseStatic(JSON.parse(raw.toString("utf8")));
  process.stdout.write(JSON.stringify({status:"windows-native-node-static-parse-only",target:"windows-x64",node:process.version,abi:process.versions.modules,files:result.files,records:result.records,runtime_evaluated:false,release_ready:false})+"\n");
}
if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  try { main(); } catch { process.stderr.write("Tori Windows static parse refused\n"); process.exitCode=2; }
}
