// Exercise the actual first middleware of electron/server.ts in isolation.
// Never import or run the server, Express routes, providers, or a real store.
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import { runInNewContext } from 'node:vm';

const read = path => readFileSync(new URL(path, import.meta.url), 'utf8');
const source = read('../electron/server.ts');
const startMarker = '    private setupMiddleware() {\n';
const endMarker = '        // Lifecycle endgame (server-go/PLAN.md):';
const start = source.indexOf(startMarker);
const end = source.indexOf(endMarker, start + startMarker.length);
assert.ok(start >= 0 && end > start);
assert.equal(source.indexOf(startMarker, start + startMarker.length), -1);
const block = source.slice(start + startMarker.length, end)
    // The imported source preview has only one TS annotation in this block.
    // Strip just that exact annotation, not arbitrary production logic.
    .replace('let normalized: string;', 'let normalized;');

function request(path, method = 'GET', env = { TORI_SOURCE_PREVIEW: '1', TORI_INSTANCE_ID: 'synthetic-instance' }) {
    const registrations = [];
    runInNewContext(block, {
        app: { use: middleware => registrations.push(middleware) },
        process: { env: Object.freeze(env) },
    }, { timeout: 1000 });
    assert.equal(registrations.length, 1, 'extract actual first middleware only');
    const result = { next: 0, status: null, error: null, headers: {} };
    const res = {
        status(code) { result.status = code; return this; },
        json(body) { result.error = body.error; return this; },
        setHeader(name, value) { result.headers[name] = value; },
    };
    registrations[0]({ path, method }, res, () => { result.next += 1; });
    return result;
}

function assertDenied(path, method = 'GET', status = 403) {
    assert.deepEqual(request(path, method), {
        next: 0, status,
        error: status === 403 ? 'Unavailable in Tori local source preview' : 'Invalid path',
        headers: {},
    }, `${method} ${JSON.stringify(path)} must stop before the route`);
}

const routes = [
    ['/api/secrets', '/api/secrets/:name', source],
    ['/api/providers', '/api/providers/:id', source],
    ['/api/mcp-servers', '/api/mcp-servers/:id', source],
    ['/api/settings', '/api/settings/test-telegram', source],
    ['/api/data/import', '/api/data/import', source],
    ['/api/data/export', '/api/data/export', source],
    ['/api/email', '/api/email/accounts/:id', read('../electron/channels/email-api.ts')],
    ['/api/weixin', '/api/weixin/qrcode', source],
    // These two route families are Go-owned. Node denies them too, so an
    // alternate source-preview HTTP path cannot treat them as allowed.
    ['/api/webhooks', '/api/webhooks/:name', read('../server-go/internal/webhooks/webhooks.go')],
    ['/api/remote-hosts', '/api/remote-hosts/:id/test', source],
    ['/api/herdr/accounts', '/api/herdr/accounts/:id', read('../server-go/internal/herdr/archive_routes.go')],
    ['/api/feishu', '/api/feishu/connect/start', source],
    ['/api/dingtalk', '/api/dingtalk/restart', read('../server-go/internal/dingtalk/routes.go')],
    ['/api/discord', '/api/discord/channels/:channelId/send', source],
    ['/api/raft', '/api/raft/status', source],
    // The current Telegram sends use generic chat/group routes, and Lark
    // shares /api/feishu with a brand parameter. Reserve only these exact
    // direct namespaces too; they are not claims of registered routes.
    ['/api/telegram', '/api/telegram/synthetic', null],
    ['/api/lark', '/api/lark/synthetic', null],
    ['/api/plugins', '/api/plugins/:id/settings', source],
    ['/api/plugins-path', '/api/plugins-path', source],
    ['/api/cron', '/api/cron/jobs/:id/run', source],
    ['/api/heartbeat', '/api/heartbeat/config', source],
    ['/api/personal', '/api/personal/notifications/open-access', source],
    ['/api/activity-recorder', '/api/activity-recorder/start', source],
    ['/api/skills', '/api/skills/:id', source],
    ['/api/skills-path', '/api/skills-path', source],
    ['/api/loops', '/api/loops', source],
    ['/api/tts', '/api/tts/setup', source],
    ['/ws/settings', '/ws/settings', source],
];

for (const [prefix, route, registrationSource] of routes) {
    test(`preview denies all methods for credential family ${prefix}`, () => {
        if (registrationSource !== null) {
            assert.ok(registrationSource.includes(`'${route}'`) || registrationSource.includes(`"${route}"`),
                `registered route ${route} must exist in its real source`);
        }
        const path = route.replace(/:[a-zA-Z]+/g, 'synthetic');
        for (const method of ['GET', 'HEAD', 'POST', 'PUT', 'PATCH', 'DELETE', 'OPTIONS']) {
            for (const variant of [prefix, prefix + '/', path, path.toUpperCase(),
                path.replace('/api/', '/%61pi/'), path.replace('/api/', '/api%2f')]) {
                assertDenied(variant, method);
            }
        }
    });
}

test('preview rejects ambiguous and invalid encoded paths before dispatch', () => {
    for (const path of ['/api//settings', '/api/%2e/secrets', '/api/foo/%2e%2e/providers',
        '/api/%2573ecrets', '/api%5csecrets', '/api/secrets%00',
        '/api/threads/%252f', '/api/threads//synthetic']) {
        assertDenied(path);
    }
    for (const path of ['/api/%', '/api/%FF']) assertDenied(path, 'GET', 400);
});

test('previously blocked credential, relay and callback paths remain blocked', () => {
    for (const path of ['/api/claude-subscription/tokens', '/api/copilot/accounts',
        '/api/auth/login', '/api/plugin-sign-in/prompts/synthetic/complete',
        '/mcp/oauth/callback', '/api/mobile-relay/token', '/api/cloud-sync/enable',
        '/api/cards/share', '/api/update']) assertDenied(path);
});

test('preview refuses scheduler routes and inactive internal Node callbacks before dispatch', () => {
    for (const path of [
        '/api/threads/synthetic/loop', '/api/threads/synthetic/scheduled-send',
        '/api/threads/foo%2fbar/loop',
        '/api/threads/foo%2fbar/%73cheduled-send',
        '/api/threads/synthetic/loop/future', '/API/THREADS/synthetic/%73cheduled-send',
        '/__alma_go/cron', '/__alma_go/heartbeat', '/__alma_go/personal-host',
        '/__alma_go/skills-env', '/__alma_go/skills-remote-scan', '/__alma_go/skills-effect', '/__alma_go/settings-written',
    ]) {
        for (const method of ['GET','POST','PUT','DELETE']) {
            assertDenied(path, method);
        }
    }
});

test('unrelated preview calls pass unchanged and only health advertises the instance', () => {
    const normal = { next: 1, status: null, error: null, headers: { 'X-Tori-Source-Preview': '1' } };
    // Segment matching: a prefix collision is not itself a blocked family.
    for (const path of ['/api/threads', '/api/threads/a%20b', '/api/data/storage',
        '/api/models', '/api/herdr/accountship', '/api/secrets-notes', '/api/providersx',
        '/api/plugins-path-info', '/api/settings-info', '/api/healthy',
        '/api/tts-info', '/api/skills-notes', '/api/threads/synthetic/loop-info',
        '/api/threads/synthetic/scheduled-send-preview', '/__alma_go/cron-info',
        '/api/dingtalk-info', '/api/discordish', '/api/telegram-bots', '/api/raft-status', '/api/larkspur',
        '/api/chat/completions', '/api/channels/telegram', '/api/groups/synthetic', '/api/chat/synthetic/send-text']) {
        assert.deepEqual(request(path), normal, path);
    }
    assert.deepEqual(request('/api/health').headers, {
        'X-Tori-Source-Preview': '1', 'X-Tori-Instance': 'synthetic-instance',
    });
    assert.deepEqual(request('/api/health', 'GET', { TORI_SOURCE_PREVIEW: '1' }), normal);
});

test('non-preview retains original behavior without preview header or path inspection', () => {
    for (const marker of [undefined, '0', '', '01']) {
        const env = marker === undefined ? {} : { TORI_SOURCE_PREVIEW: marker, TORI_INSTANCE_ID: 'synthetic-instance' };
        for (const [prefix] of routes) {
            assert.deepEqual(request(prefix, 'POST', env), { next: 1, status: null, error: null, headers: {} });
        }
        assert.deepEqual(request('/api/%', 'POST', env), { next: 1, status: null, error: null, headers: {} });
    }
});


test('Go and Node list the same explicitly blocked route families', () => {
    const go = read('../server-go/internal/toripreview/policy.go');
    const nodeList = /const blocked = \[([\s\S]*?)\];/.exec(block);
    const goList = /var blocked = \[\]string\{([\s\S]*?)\n\}/.exec(go);
    assert.ok(nodeList && goList, 'actual route-prefix arrays must exist');
    const literals = text => [...text.matchAll(/['"]([^'"]+)['"]/g)].map(m => m[1]).sort();
    assert.deepEqual(literals(nodeList[1]), literals(goList[1]));
    // This checks the selected literal prefixes, not full router equivalence.
    for (const [prefix] of routes) assert.ok(literals(nodeList[1]).includes(prefix), prefix);
});

const wsStartMarker = '        this.wss = new WebSocketServer({\n';
const wsEndMarker = "        this.wss.on('connection', (ws, req) => {";
const wsStart = source.indexOf(wsStartMarker);
const wsEnd = source.indexOf(wsEndMarker, wsStart + wsStartMarker.length);
assert.ok(wsStart >= 0 && wsEnd > wsStart);
assert.equal(source.indexOf(wsStartMarker, wsStart + wsStartMarker.length), -1);
const wsBlock = source.slice(wsStart, wsEnd).replace('let normalized: string;', 'let normalized;');

function handshake(url, originOK = true, env = { TORI_SOURCE_PREVIEW: '1' }) {
    let options;
    let originChecks = 0;
    runInNewContext(wsBlock, {
        server: {},
        URL,
        WebSocketServer: class {
            constructor(config) { options = config; }
        },
        checkRequest: () => { originChecks += 1; return { ok: originOK }; },
        ORIGIN_REFUSED: 'synthetic-origin-refused',
        process: { env: Object.freeze(env) },
    }, { timeout: 1000 });
    assert.equal(typeof options?.verifyClient, 'function');
    const calls = [];
    options.verifyClient({ req: { url, headers: { host: 'localhost' } } }, (...args) => calls.push(args));
    assert.equal(calls.length, 1, 'handshake callback called exactly once');
    return { args: calls[0], originChecks };
}

test('preview refuses settings websocket before origin check or dispatch', () => {
    const denied = [
        '/ws/settings', '/ws/settings/', '/ws/settings/nested',
        '/WS/SETTINGS', '/ws/%73ettings', '/ws%2fsettings',
        '/ws/settings?get=synthetic', '/ws/settings#fragment',
        '/x/../ws/settings', '/x/%2e%2e/ws/settings', '/ws/./settings',
        '/ws//settings', '/ws%5csettings', '/ws/%2573ettings',
        '/ws/settings%00', '/w%09s/settings', '/ws/%', '/ws/%FF',
        'http://localhost/ws/settings', '//localhost/ws/settings',
    ];
    for (const url of denied) {
        const result = handshake(url);
        assert.equal(result.args[0], false, url);
        assert.equal(result.args[1], 403, url);
        assert.equal(result.originChecks, 0, url);
    }
});

test('unrelated preview websocket and nonpreview always retain existing origin check', () => {
    const normal = [
        ['/ws/threads', { TORI_SOURCE_PREVIEW: '1' }],
        ['/ws/providers', { TORI_SOURCE_PREVIEW: '1' }],
        ['/ws/settings-preview', { TORI_SOURCE_PREVIEW: '1' }],
        ['/ws/threads?note=%FF', { TORI_SOURCE_PREVIEW: '1' }],
        ['/ws/settings', {}],
        ['/ws/settings?record=synthetic', { TORI_SOURCE_PREVIEW: '0' }],
        ['/ws/%', { TORI_SOURCE_PREVIEW: '01' }],
    ];
    for (const [url, env] of normal) {
        for (const originOK of [true, false]) {
            assert.deepEqual(handshake(url, originOK, env), {
                args: [originOK, 403, 'synthetic-origin-refused'], originChecks: 1,
            }, url);
        }
    }
});
