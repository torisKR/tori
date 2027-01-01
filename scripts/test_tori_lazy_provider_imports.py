"""Exact source checks and isolated branch fixtures with synthetic loaders.
Never import or evaluate an actual provider/application module.
"""
import hashlib
import json
import os
import shutil
import subprocess
from pathlib import Path
import re
import unittest

ROOT = Path(__file__).resolve().parents[1]
SOURCES = ("electron/ai-model.ts", "electron/server.ts")
PROVIDERS = {
    "openrouter": ("@openrouter/ai-sdk-provider", "createOpenRouter"),
    "azure": ("@ai-sdk/azure", "createAzure"),
}

def git_blob(data):
    return hashlib.sha1(b"blob " + str(len(data)).encode() + b"\0" + data).hexdigest()

class ProviderLazySourceTests(unittest.TestCase):
    def test_constructor_loaded_only_inside_existing_provider_branches(self):
        for path in SOURCES:
            source = (ROOT / path).read_text()
            for provider, (module, constructor) in PROVIDERS.items():
                with self.subTest(path=path, provider=provider):
                    # One exact literal dynamic import; no top-level static
                    # import of this provider in either consumer module.
                    load = f"const {{ {constructor} }} = await import('{module}');"
                    self.assertEqual(source.count(load), 1)
                    self.assertNotRegex(source, rf"(?m)^import\s+[^\n]*\bfrom\s+['\"]{re.escape(module)}['\"]")
                    branches = re.finditer(rf"(?ms)^[ \t]*case '{provider}': \{{(.*?)(?=^[ \t]*case ')", source)
                    bodies = [match.group(1) for match in branches if constructor + "(" in match.group(1)]
                    self.assertEqual(len(bodies), 1)
                    body = bodies[0]
                    self.assertIn(load, body)
                    self.assertLess(body.index(load), body.index(constructor + "("))
                    self.assertLess(body.index("apiKey: provider.apiKey"), body.index(load))
                    self.assertLess(body.index("fetch:"), body.index(load))
                    if provider == "openrouter":
                        self.assertLess(body.index("baseURL: provider.baseURL || undefined"), body.index(load))
                        if path == "electron/server.ts":
                            self.assertIn("openrouter(modelId, {", body)
                            self.assertLess(body.index("const parallelToolCalls = options?.parallelToolCalls;"), body.index(load))
                            self.assertIn("parallelToolCalls,", body)
                        else:
                            self.assertIn("openrouter(modelId)", body)
                    else:
                        self.assertLess(body.index("if (!provider.baseURL)"), body.index(load))
                        self.assertIn("throw new Error('Base URL (Azure resource endpoint) is required for Azure provider')", body)
                        self.assertIn("resourceName: provider.baseURL.replace(", body)
                        self.assertLess(body.index("const isResponseAPI = provider.isResponseAPI;"), body.index(load))
                        self.assertIn("useDeploymentBasedUrls: !isResponseAPI", body)
                        self.assertIn("isResponseAPI ? azure.responses(modelId) : azure.chat(modelId)", body)
                        self.assertIn("azure.responses(modelId)", body)
                        self.assertIn("azure.chat(modelId)", body)

    def test_compiler_manifest_still_pins_providers_and_both_source_bytes(self):
        graph = json.loads((ROOT / "scripts/tori_stage_node_compile_sources.json").read_text())
        self.assertEqual(len(graph["entries"]), 8)
        records = {row["path"]: row for row in graph["files"]}
        for path in SOURCES:
            data = (ROOT / path).read_bytes()
            self.assertEqual(records[path]["blob"], git_blob(data))
            self.assertEqual(records[path]["sha256"], hashlib.sha256(data).hexdigest())
        for module, _ in PROVIDERS.values():
            self.assertIn(module, graph["external_specifiers"])

    def test_mutable_provider_values_snapshotted_before_loading_sdk(self):
        # Execute only the extracted, source-reviewed branch with its one
        # literal import replaced by a deferred synthetic constructor loader.
        # No provider/app module, actual provider credential or network.
        cases = []
        for path in SOURCES:
            source = (ROOT / path).read_text()
            for provider, (module, constructor) in PROVIDERS.items():
                load = f"const {{ {constructor} }} = await import('{module}');"
                branches = re.finditer(rf"(?ms)^[ \t]*case '{provider}': \{{(.*?)(?=^[ \t]*case ')", source)
                body, = [m.group(1) for m in branches if load in m.group(1)]
                self.assertEqual(body.count(load), 1)
                if path == "electron/server.ts":
                    self.assertLess(body.index("lazyModelContext = { providerId: provider.id"), body.index(load))
                    self.assertIn("lazyModelContext ? lazyModelContext.withTools : options?.withTools", source)
                    self.assertIn("resolveModelCapabilities(lazyModelContext?.providerId ?? provider.id, modelId)", source)
                    self.assertEqual(source.count("if ((lazyModelContext?.providerType ?? provider.type) !== 'acp')"), 2)
                body = body.replace(load, f"const {{ {constructor} }} = await loadFixture();")
                cases.append(dict(path=path, provider=provider, constructor=constructor, body=body))
        node = os.environ.get("TORI_TEST_NODE") or shutil.which("node")
        self.assertTrue(node, "explicit reviewed Node toolchain required")
        harness = r"""
import fs from 'node:fs';
import vm from 'node:vm';
import assert from 'node:assert/strict';
const cases=JSON.parse(fs.readFileSync(0,'utf8'));
for(const c of cases){
  const isAzure=c.provider==='azure', server=c.path==='electron/server.ts';
  for(const responseMode of isAzure?[false,true]:[false]){
    const provider={id:'fixture-provider',type:c.provider,apiKey:'fixture-original',baseURL:isAzure?'https://fixture.openai.azure.com/path':'https://fixture.invalid/v1',isResponseAPI:responseMode,apiVersion:'fixture-version'};
    const options={parallelToolCalls:false,withTools:true};
    let captured, selected, resolve, loads=0;
    const gate=new Promise(r=>resolve=r), fetchFixture=()=>{throw new Error('no synthetic fetch allowed')};
    const constructor=config=>{
      captured=[config.apiKey,config.baseURL,config.resourceName,config.apiVersion,config.useDeploymentBasedUrls,config.fetch===fetchFixture];
      return isAzure?{
        responses: id => {selected=['responses',id];return 'fixture-model';},
        chat: id => {selected=['chat',id];return 'fixture-model';}
      }:(id,opts)=>{selected=['openrouter',id,opts?.parallelToolCalls];return 'fixture-model';};
    };
    const code="(async()=>{let model,lazyModelContext;switch(provider.type){case '"+c.provider+"': {"+c.body+"}return {model,lazyModelContext};})()";
    const sandbox={provider,options,modelId:'fixture-model',loadFixture:()=>{loads++;return gate},
      openaiNetworkFetch:fetchFixture,withResponsesMessageType:x=>x,wrapFetchWithRefusedParams:(_,x)=>x,azureTestFetch:x=>x};
    const task=new vm.Script(code).runInNewContext(sandbox,{timeout:1000});
    assert.equal(loads,1,c.path+' loader');
    // The previous static-import constructor evaluated the original values
    // before returning an async result. Do not re-read mutable input after
    // the new lazy-load suspension, including Azure's validated endpoint.
    provider.apiKey='fixture-mutated';provider.baseURL='https://changed.invalid';
    provider.isResponseAPI=!responseMode;provider.apiVersion='changed-version';
    options.parallelToolCalls=true;options.withTools=false;provider.id='mutated-id';provider.type='acp';
    resolve({[c.constructor]:constructor});
    const result=await task;
    if(server){assert.equal(result.model,'fixture-model');assert.equal(result.lazyModelContext.providerId,'fixture-provider');assert.equal(result.lazyModelContext.providerType,c.provider);assert.equal(result.lazyModelContext.withTools,true);}
    else assert.equal(result,'fixture-model',c.path);
    assert.deepEqual(captured,isAzure?
      ['fixture-original',undefined,'fixture',responseMode?undefined:'fixture-version',!responseMode,true]:
      ['fixture-original','https://fixture.invalid/v1',undefined,undefined,undefined,true],c.path+' '+c.provider+' captured config');
    assert.deepEqual(selected,isAzure?[responseMode?'responses':'chat','fixture-model']:['openrouter','fixture-model',server?false:undefined],c.path+' model selection');
    if(isAzure){
      let invalidLoads=0;
      const bad={...sandbox,provider:{...provider,type:c.provider,baseURL:''},loadFixture:()=>{invalidLoads++;throw new Error('invalid endpoint must not load SDK')}};
      await assert.rejects(new vm.Script(code).runInNewContext(bad,{timeout:1000}),e=>e.message==='Base URL (Azure resource endpoint) is required for Azure provider');
      assert.equal(invalidLoads,0);
    }
  }
}
console.log('all six synthetic constructor/config and model-choice cases match pre-await values');
"""
        r = subprocess.run([node, "--input-type=module", "-e", harness], input=json.dumps(cases),
                           text=True, capture_output=True, timeout=10,
                           env={"PATH": os.environ.get("PATH", "")})
        self.assertEqual(r.returncode, 0, r.stderr)
        self.assertIn("all six synthetic constructor", r.stdout)

if __name__ == "__main__":
    unittest.main()
