// Offline regression for the actual Node server startup blocks. Evaluate only
// those small JavaScript fragments with fake managers; never import or launch
// electron/server.ts, its dependency graph, or an actual user's config.
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { setImmediate } from 'node:timers/promises';
import test from 'node:test';
import { runInNewContext } from 'node:vm';

const source = readFileSync(new URL('../electron/server.ts', import.meta.url), 'utf8');

function startupBlock(startMarker, endMarker) {
    const start = source.indexOf(startMarker);
    assert.notEqual(start, -1, 'startup block start must exist');
    assert.equal(source.indexOf(startMarker, start + startMarker.length), -1, 'startup marker must be unique');
    const end = source.indexOf(endMarker, start + startMarker.length);
    assert.ok(end > start, 'startup block end must follow start');
    return source.slice(start, end);
}

const fileHooksBlock = startupBlock(
    '        // Initialize file-based hooks manager',
    '        // Initialize plugin manager with database callbacks'
);
const pluginBootBlock = startupBlock(
    '        pluginManager.setPluginActivatedListener(id => {',
    '        // Subscribe to provider registry changes'
);

async function runStartup(env, fail = null) {
    const calls = [];
    const record = name => calls.push(name);
    const attempt = name => {
        record(name);
        return fail === name ? Promise.reject(new Error('synthetic failure')) : Promise.resolve();
    };
    const context = {
        process: { env: Object.freeze(env) },
        hooksManager: {
            initialize: () => attempt('fileHooks.initialize'),
        },
        pluginManager: {
            setPluginActivatedListener: () => record('setPluginActivatedListener'),
            loadPlugins: () => attempt('loadPlugins'),
            activateEnabledPlugins: () => attempt('activateEnabledPlugins'),
        },
        pluginHooks: {
            triggerExcept: (id, event, args) => attempt(`triggerExcept:${id}:${event}:${args.version}`),
            trigger: (event, args) => attempt(`trigger:${event}:${args.version}`),
        },
        app: { getVersion: () => 'synthetic-version' },
        markPluginsBootSettled: () => record('markPluginsBootSettled'),
        reportPluginLiveness: () => record('reportPluginLiveness'),
        console: { error: message => record(message) },
    };
    runInNewContext(fileHooksBlock + '\n' + pluginBootBlock, context, { timeout: 1000 });
    // Wait for the tested background Promise chain and its catch/finally.
    await setImmediate();
    return calls;
}

const settled = ['markPluginsBootSettled', 'reportPluginLiveness'];

for (const goAlreadyRanFileHooks of [undefined, '0', '1']) {
    const go = goAlreadyRanFileHooks === undefined ? {} : { ALMA_GO_APP_READY: goAlreadyRanFileHooks };
    test(`preview skips inherited hooks, plugin boot and app.ready even with Go flag ${goAlreadyRanFileHooks}`, async () => {
        const calls = await runStartup({ TORI_SOURCE_PREVIEW: '1', ...go });
        assert.deepEqual(calls, ['setPluginActivatedListener', ...settled]);
    });
    test(`non-preview preserves ordinary boot and app.ready delegation for Go flag ${goAlreadyRanFileHooks}`, async () => {
        const calls = await runStartup(go);
        const dispatch = goAlreadyRanFileHooks === '1'
            ? 'triggerExcept:__file-hooks__:app.ready:synthetic-version'
            : 'trigger:app.ready:synthetic-version';
        assert.deepEqual(calls, [
            'fileHooks.initialize', 'setPluginActivatedListener', 'loadPlugins', 'activateEnabledPlugins',
            ...settled, dispatch,
        ]);
    });
}

test('non-preview preserves load failure handling and does not fire app.ready', async () => {
    assert.deepEqual(await runStartup({ TORI_SOURCE_PREVIEW: '0' }, 'loadPlugins'), [
        'fileHooks.initialize', 'setPluginActivatedListener', 'loadPlugins', ...settled,
        '[Plugins] Background initialization failed:',
    ]);
});

test('non-preview preserves activation failure handling and does not fire app.ready', async () => {
    assert.deepEqual(await runStartup({ TORI_SOURCE_PREVIEW: '0', ALMA_GO_APP_READY: '1' }, 'activateEnabledPlugins'), [
        'fileHooks.initialize', 'setPluginActivatedListener', 'loadPlugins', 'activateEnabledPlugins', ...settled,
        '[Plugins] Background initialization failed:',
    ]);
});

test('non-preview preserves hook initialization rejection logging without aborting plugin boot', async () => {
    const calls = await runStartup({}, 'fileHooks.initialize');
    assert.deepEqual(calls, [
        'fileHooks.initialize', 'setPluginActivatedListener', 'loadPlugins',
        '[Hooks] Background initialization failed:', 'activateEnabledPlugins',
        ...settled, 'trigger:app.ready:synthetic-version',
    ]);
});

test('actual Node entrypoint enables preview before importing the server', () => {
    const entry = readFileSync(new URL('../electron/headless/server-entry.ts', import.meta.url), 'utf8');
    const mark = entry.indexOf("process.env.TORI_SOURCE_PREVIEW = '1';");
    const load = entry.indexOf("await import('../server.js')");
    assert.ok(mark >= 0 && load > mark);
});
