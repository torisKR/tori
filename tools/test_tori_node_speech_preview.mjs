// Focused compile-graph and fail-closed speech tests. Never import/launch the
// actual server, database, providers or audio runtime; use isolated source
// fragments and inert request/response doubles only.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { stripTypeScriptTypes } from 'node:module';
import test from 'node:test';
import { runInNewContext } from 'node:vm';

const read = name => readFileSync(new URL('../'+name, import.meta.url), 'utf8');
const server = read('electron/server.ts');
const tts = read('electron/channels/tts-utils.ts');
const readPolicy = () => read('electron/headless/preview-speech.ts');
const unavailable = 'Speech synthesis is unavailable in Tori source preview';

test('the actual Node backend and bot TTS entry do not resolve held voice files', () => {
    for (const source of [server, tts]) {
        assert.ok(!/(?:from|import\s*\()\s*['"][^'"]*(?:tts\/mlx\/|tts\/sherpa\/engine)/.test(source), 'held speech import');
    }
    assert.ok(!/ct-voice\.wav|ALMA_TEST_AUTH_BASE/.test(tts), 'legacy test-file dependency');
    assert.ok(!/\bregisterB89GoBridge\s*\(/.test(server), 'legacy Go speech bridge');
});

function routeCapture() {
    const records = [];
    const app = { use: (p, h) => records.push(['USE', p, h]), post: (p, h) => records.push(['POST', p, h]) };
    return { records, app };
}
function response() {
    const result = { status: null, body: null, ended: false };
    const res = {
        status(value) { result.status = value; return this; },
        json(body) { result.body = JSON.parse(JSON.stringify(body)); result.ended = true; return this; },
        end() { result.ended = true; return this; },
    };
    return { result, res };
}
function policy() {
    const pure = readPolicy().replace(/^import type .*;\n/gm,'').replace(/^export /gm,'');
    return runInNewContext(stripTypeScriptTypes(pure + '\n;({registerUnavailableSpeechRoutes,registerUnavailableSpeechBridge});'), {});
}

test('actual server registers public speech denials without importing speech engines', () => {
    assert.ok(/registerUnavailableSpeechRoutes\(this\.app\);/.test(server), 'server still lacks speech unavailability routes');
    const { records, app } = routeCapture();
    policy().registerUnavailableSpeechRoutes(app);
    assert.deepEqual(records.map(([method,path]) => [method,path]), [
        ['USE','/api/tts/speech'],
        ['POST','/api/tts/generate'],
    ]);
    for (const [, , handler] of records) {
        const { result, res } = response();
        handler(Object.create(null), res);
        assert.deepEqual(result,{ status:503, body:{error:unavailable}, ended:true });
    }
});

test('Go speech bridge checks authorization first, then unavailable without inspecting or using the operation payload', () => {
    assert.ok(/registerUnavailableSpeechBridge\(this\.app, authorized\);/.test(server), 'server still lacks unavailable Go speech bridge');
    const { records, app } = routeCapture();
    let access = 0;
    policy().registerUnavailableSpeechBridge(app, req => { access++; return req.authorized; });
    assert.deepEqual(records.map(([method,path]) => [method,path]), [['POST','/__alma_go/tts']]);
    for (const authorized of [false,true]) {
        for (const op of ['paths','runtime','synthesize','generate','prewarm','ensure-model','install','cancel','release','unknown']) {
            const req = { authorized, get body() { throw new Error('request body must not be read: '+op); } };
            const { result,res } = response();
            records[0][2](req,res);
            assert.deepEqual(result, authorized
                ? {status:503,body:{error:unavailable},ended:true}
                : {status:403,body:null,ended:true});
        }
    }
    assert.equal(access,20);
});

function loadBotTts() {
    // Run only the actual exported function declarations; no top-level imports
    // or collaborating service implementation is evaluated. Any attempted
    // DB, disk, OS, subprocess, logger or module import is recorded and denied.
    const names = ['shouldSendVoiceReply','shouldSendVoiceSmart','getTtsSettings','textToSpeech'];
    const touched = [];
    const blocked = new Proxy({}, { get(_, key) { touched.push(String(key)); throw new Error('forbidden: '+String(key)); } });
    const source = names.map(name => {
        const re = new RegExp('^export (?:async )?function '+name+'\\(','m');
        const start = tts.search(re);
        assert.ok(start >= 0,name);
        const end = tts.indexOf('\n}',start);
        assert.ok(end > start,name);
        return tts.slice(start,end+2).replace(/^export /,'');
    }).join('\n');
    // The policy constant is read from the pure module in the green version.
    const ctx = {
        TORI_SPEECH_UNAVAILABLE: unavailable,
        databaseService: blocked, fs: blocked, os: blocked, path: blocked, execFileAsync: blocked,
        process: { env:{ ALMA_TEST_AUTH_BASE:'synthetic' } },
        debugLog() { touched.push('debugLog'); },
    };
    const fns = runInNewContext(stripTypeScriptTypes(source+'\n;({'+names.join(',')+'});'),ctx);
    return {fns,touched};
}

test('bot voice decisions always preserve text without reading stale settings or requesting an AI decision', async () => {
    const {fns,touched}=loadBotTts();
    for(const voiceInput of [undefined,false,true]) {
        assert.equal(fns.shouldSendVoiceReply(voiceInput),false);
        assert.equal(await fns.shouldSendVoiceSmart('synthetic text',!!voiceInput,false),false);
    }
    assert.equal(fns.getTtsSettings(),null);
    assert.deepEqual(touched,[]);
});
test('bot synthesis is null best effort, explicit failure when requested, even with old test marker', async () => {
    const {fns,touched}=loadBotTts();
    assert.equal(await fns.textToSpeech('synthetic text'),null);
    await assert.rejects(fns.textToSpeech('synthetic text',{throwErrors:true}),{message:unavailable});
    assert.deepEqual(touched,[]);
});

test('actual plugin context transforms with type-only re-exports and parses as ESM without linking', () => {
    const context = read('electron/plugins/context.ts');
    const transformed = stripTypeScriptTypes(context, { mode:'transform' });
    // --check parses the emitted module from stdin, never imports its source,
    // resolves any dependency, reads application config, or starts the server.
    const checked = spawnSync(process.execPath, ['--check','--input-type=module','-'], { input:transformed, encoding:'utf8' });
    assert.equal(checked.status,0,checked.stderr.slice(0,500));
    assert.ok(!/export\s*\{[^}]*PluginThemeColors/.test(transformed), 'type must not leak as a value export');
});
