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

// Exercise the existing post-listen entries and actual initializer bodies,
// not a matching source string that could miss an unconditional invocation.
// Every bridge, settings row, timer and Go-owned service is synthetic.
const { stripTypeScriptTypes } = await import('node:module');
const bridgeMethods = [
    'initializeTelegramBot', 'initializeDiscordBot', 'initializeFeishuBot',
    'initializeWeixinBot', 'initializeRaftBot', 'initializeHeartbeatService',
].map(name => {
    const marker = '    private ' + name + '(';
    const i = source.indexOf(marker);
    assert.ok(i >= 0 && source.indexOf(marker, i + marker.length) < 0);
    const j = source.indexOf('\n    }', i + marker.length);
    assert.ok(j > i);
    return source.slice(i, j + '\n    }'.length);
});
const messagingSteps = ['telegram', 'discord', 'feishu', 'weixin', 'raft', 'team', 'heartbeatService'].map(name => {
    const marker = "                    [\n                        '" + name + "',";
    const i = source.indexOf(marker);
    assert.ok(i >= 0 && source.indexOf(marker, i + marker.length) < 0);
    const j = source.indexOf('\n                    ],', i + marker.length);
    assert.ok(j > i);
    return source.slice(i, j + '\n                    ]'.length);
});

async function runMessagingBoot(env, options = {}) {
    const calls = [];
    const record = name => calls.push(name);
    const settings = Object.fromEntries(['telegram','discord','feishu','lark','weixin','raft'].map(name => [name, {
        enabled: options.enabled !== false, botToken: 'synthetic-bot-token', credential: 'synthetic-raft-token',
        allowedUserIds: [], allowedGuildIds: [], allowedChannelIds: [],
    }]));
    const mockBridge = name => class {
        constructor(cfg) { this.name = name === 'feishu' ? cfg.brand : name; record('construct:' + this.name); }
        start() { record('start:' + this.name); return Promise.resolve(); }
    };
    class SyntheticHeartbeat {
        constructor() { record('heartbeat:construct'); }
        setSendToTelegram() { record('heartbeat:telegram'); }
        setGetGroupStatus() { record('heartbeat:group-status'); }
        setClearGroupSkipped() { record('heartbeat:clear-skipped'); }
        start() { record('heartbeat:start'); }
    }
    const goOwned = name => () => { record('go-owner:' + name); return options.goOwned === true; };
    const context = {
        process: { env: Object.freeze(env) },
        goTelegramBot: goOwned('telegram'), goDiscordBot: goOwned('discord'),
        goFeishuBot: goOwned('feishu'), goWeixinOwned: goOwned('weixin'),
        GO_HEARTBEAT_URL: options.goHeartbeat ? 'synthetic-url' : undefined,
        databaseService: { getSettings: () => { record('settings'); return {settingsData:JSON.stringify(settings)}; } },
        MessageBridge: mockBridge('telegram'), DiscordBridge: mockBridge('discord'),
        FeishuBridge: mockBridge('feishu'), WeixinBridge: mockBridge('weixin'), RaftBridge: mockBridge('raft'),
        HeartbeatService: SyntheticHeartbeat,
        goBridgePost: () => { record('go-heartbeat-start'); return Promise.resolve(); },
        console: { log: () => {}, error: name => record(name) },
        record,
    };
    const script = `new class {
        port = 20000;
        teamCore = { ensureTables: () => record('team:tables') };
        syncTeamHostFromSettings() { record('team:host'); }
        teamClient = {sync: () => record('team:member')};
        ${bridgeMethods.join('\n')}
        boot() { for (const [, step] of [${messagingSteps.join(',')}]) step(); }
    }()`;
    const instance = runInNewContext(stripTypeScriptTypes(script), context, {timeout:1000});
    instance.boot();
    if (options.reinvoke) {
        // A caller reentering the actual initializer (as bot restart paths do)
        // must not get past the source-preview boundary either.
        instance.initializeTelegramBot(); instance.initializeDiscordBot();
        instance.initializeFeishuBot('feishu'); instance.initializeFeishuBot('lark');
        instance.initializeWeixinBot(); instance.initializeRaftBot(); instance.initializeHeartbeatService();
    }
    await new Promise(resolve => setImmediate(resolve));
    return calls;
}

for (const env of [
    {TORI_SOURCE_PREVIEW:'1'},
    {TORI_SOURCE_PREVIEW:'1', ALMA_NATIVE_BUNDLE:'1'},
    {TORI_SOURCE_PREVIEW:'1',ALMA_GO_RAFT_OWNED:'1',ALMA_GO_HEARTBEAT:'1'},
]) {
    for (const goOwned of [false,true]) {
        test('preview post-listen bot/team/heartbeat cannot read credentials or start services '+JSON.stringify({env,goOwned}), async () => {
            assert.deepEqual(await runMessagingBoot(env,{goOwned,goHeartbeat:true,reinvoke:true}), ['team:tables']);
        });
    }
}
const ordinaryBoot = [
    'go-owner:telegram','settings','construct:telegram','start:telegram',
    'go-owner:discord','settings','construct:discord','start:discord',
    'go-owner:feishu','settings','construct:feishu','start:feishu',
    'go-owner:feishu','settings','construct:lark','start:lark',
    'go-owner:weixin','settings','construct:weixin','start:weixin',
    'settings','construct:raft','start:raft',
    'team:tables','team:host','team:member',
    'heartbeat:construct','settings','heartbeat:telegram','heartbeat:group-status','heartbeat:clear-skipped','heartbeat:start',
];
for (const env of [{},{TORI_SOURCE_PREVIEW:'0'},{TORI_SOURCE_PREVIEW:'true'}]) {
    test('non-preview preserves enabled messaging boot and credential wiring '+JSON.stringify(env), async () => {
        assert.deepEqual(await runMessagingBoot(env), ordinaryBoot);
    });
}
test('non-preview retains Go ownership and team membership synchronization', async () => {
    assert.deepEqual(await runMessagingBoot({ALMA_GO_RAFT_OWNED:'1',ALMA_GO_HEARTBEAT:'1'}, {goOwned:true,goHeartbeat:true}), [
        'go-owner:telegram','go-owner:discord','go-owner:feishu','go-owner:feishu','go-owner:weixin',
        'team:tables','team:host','team:member',
        'heartbeat:construct','settings','heartbeat:telegram','heartbeat:group-status','heartbeat:clear-skipped',
    ]);
});
test('non-preview disabled channels still avoid bridge construction', async () => {
    assert.deepEqual(await runMessagingBoot({}, {enabled:false,goHeartbeat:true}), [
        'go-owner:telegram','settings','go-owner:discord','settings','go-owner:feishu','settings',
        'go-owner:feishu','settings','go-owner:weixin','settings','settings',
        'team:tables','team:host','team:member',
        'heartbeat:construct','settings','heartbeat:telegram','heartbeat:group-status','heartbeat:clear-skipped','heartbeat:start','go-heartbeat-start',
    ]);
});
