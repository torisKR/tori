// Evaluate the actual narrowly selected startup blocks with synthetic
// managers. No server, network, credential store, or real home is opened.
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import { runInNewContext } from 'node:vm';

const source = readFileSync(new URL('../electron/server.ts', import.meta.url), 'utf8');
function fragment(start, end) {
    const i = source.indexOf(start);
    assert.ok(i >= 0 && source.indexOf(start, i + start.length) < 0);
    const j = source.indexOf(end, i + start.length);
    assert.ok(j > i);
    return source.slice(i, j);
}
const email = fragment('        // Email channel runners need the database,', '        // Note: resetStuckGenerations is called');
const original = fragment('        // Initialize model capabilities cache and MCP client in background', '        // Initialize skills manager with database callbacks');
const importStatement = "await import('./mcp-servers/computer-use-register')";
assert.equal(original.split(importStatement).length, 2);
// Replace only the literal loader with a fake to avoid importing the desktop
// module. The actual control flow and invocation are left intact.
const background = original.replace(importStatement, 'await loadSyntheticBundledMCP()');

async function run(env, gatewayOwned, catalog, failure = '') {
    const calls = [];
    const record = name => { calls.push(name); };
    const sync = name => { record(name); if (failure === name) throw Error('synthetic'); };
    const asyncCall = name => { record(name); return failure === name ? Promise.reject(Error('synthetic')) : Promise.resolve(); };
    const context = {
        process: { env: Object.freeze(env) },
        GO_GATEWAY_LIMITS: gatewayOwned,
        emailChannelManager: { startRunners: () => sync('email') },
        initializeCapabilitiesCache: () => asyncCall('capabilities'),
        startGatewayLimitsRefresh: () => sync('gateway'),
        databaseService: { getAllProviders: () => { record('provider-db'); return catalog ? [{ enabled: true, type: 'aihubmix' }] : []; } },
        getAihubmixModelCatalog: () => asyncCall('catalog'),
        loadSyntheticBundledMCP: async () => { record('bundled-import'); return { registerComputerUseMCPServer: () => sync('bundled-register') }; },
        mcpClientManager: { initialize: () => asyncCall('mcp') },
        logServer: () => {},
        console: { error: message => record(message) },
    };
    await runInNewContext('(async () => {\n'+email+'\n'+background+'\n})()', context, { timeout: 1000 });
    await new Promise(resolve => setImmediate(resolve));
    return calls;
}

for (const env of [
    {TORI_SOURCE_PREVIEW:'1'},
    {TORI_SOURCE_PREVIEW:'1',ALMA_HEADLESS:'1'},
    {TORI_SOURCE_PREVIEW:'1',ALMA_HEADLESS:'1',ALMA_NATIVE_BUNDLE:'1'}
]) {
    for (const goOwned of [false, true]) {
        test('preview skips credential-bearing automatic startup '+JSON.stringify({env,goOwned}), async () => {
            assert.deepEqual(await run(env,goOwned,true), []);
        });
    }
}
test('ordinary native startup retains selected integrations', async () => {
    assert.deepEqual(await run({TORI_SOURCE_PREVIEW:'0'},false,true), [
        'email','capabilities','gateway','provider-db','catalog','bundled-import','bundled-register','mcp'
    ]);
});
test('ordinary standalone preserves Go gateway and headless MCP registration rules', async () => {
    assert.deepEqual(await run({ALMA_HEADLESS:'1'},true,false), ['email','capabilities','provider-db','mcp']);
});
test('ordinary email startup failure retains logging and other integration initialization', async () => {
    const calls = await run({ALMA_HEADLESS:'1',TORI_SOURCE_PREVIEW:'truthy'},false,false,'email');
    assert.deepEqual(calls,['email','[Email] Failed to start email account runners:','capabilities','gateway','provider-db','mcp']);
});

// The directly callable model projection is intentionally empty while stored
// provider configuration is unavailable; don't fall through to a plugin
// registry or the Go-side model bridge.
async function modelHandlers(env, forbidden) {
    const { stripTypeScriptTypes } = await import('node:module');
    const methods = ['getModels', 'getPluginModelsForAPI'].map(name => {
        const marker = '    private async ' + name + '(';
        const i = source.indexOf(marker);
        assert.ok(i >= 0 && source.indexOf(marker, i + marker.length) < 0);
        const tail = source.slice(i);
        const j = tail.indexOf('\n    }');
        assert.ok(j > 0);
        return tail.slice(0, j + 6);
    });
    const seen = [];
    const context = {
        process: { env },
        databaseService: { getAllProviders: () => {
            seen.push('db');
            if (forbidden) throw Error('must not touch provider DB');
            return [];
        }},
        providerRegistry: { getAllProvidersInfo: async () => {
            seen.push('plugin-registry');
            if (forbidden) throw Error('must not touch plugin credentials');
            return [];
        }},
        console: {error: () => seen.push('log')},
    };
    const instance = runInNewContext(stripTypeScriptTypes('new class {\n'+methods.join('\n')+'\n}()'), context);
    let data, status = 200;
    const res = {json: value => {data=JSON.parse(JSON.stringify(value));},status: n => {status=n;return res;}};
    await instance.getModels({},res);
    let plugin;
    try { plugin=JSON.parse(JSON.stringify(await instance.getPluginModelsForAPI())); } catch { plugin='error'; }
    return {seen,status,data,plugin};
}
test('preview model response is empty without DB or plugin registry access',async()=>{
    assert.deepEqual(await modelHandlers({TORI_SOURCE_PREVIEW:'1'},true),
        {seen:[],status:200,data:{data:[]},plugin:[]});
});
test('ordinary model response and plugin projection still use existing collaborators',async()=>{
    assert.deepEqual(await modelHandlers({TORI_SOURCE_PREVIEW:'0'},false),
        {seen:['db','plugin-registry','plugin-registry'],status:200,data:{data:[]},plugin:[]});
});
