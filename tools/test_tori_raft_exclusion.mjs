import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { stripTypeScriptTypes } from 'node:module';
import { runInNewContext } from 'node:vm';
import test from 'node:test';

const root = new URL('../', import.meta.url);
const read = path => readFileSync(new URL(path, root), 'utf8');
const server = read('electron/server.ts');
const bridge = read('electron/channels/raft-bridge.ts');
const message = 'Raft is unavailable in this independent Tori build.';
const code = 'raft_unavailable';

function route(path, deps = {}) {
    const prefix = "this.app.get('" + path + "', ";
    const i = server.indexOf(prefix);
    assert.ok(i >= 0 && server.indexOf(prefix, i + prefix.length) < 0);
    const end = server.indexOf('\n        });', i + prefix.length);
    assert.ok(end > i);
    return runInNewContext(stripTypeScriptTypes('(' + server.slice(i + prefix.length, end + '\n        }'.length) + ')'), deps);
}

function response() {
    return {
        statusCode: 200, value: null,
        status(n) { this.statusCode = n; return this; },
        json(v) { this.value = JSON.parse(JSON.stringify(v)); return this; },
    };
}

test('restricted SDK is not in root package resolver or lock inventory', () => {
    const pkg = JSON.parse(read('package.json'));
    for (const key of ['dependencies','optionalDependencies','devDependencies','peerDependencies']) {
        assert.ok(!Object.hasOwn(pkg[key] || {}, '@botiverse/raft-sdk'), key);
    }
    const lock = read('pnpm-lock.yaml');
    assert.doesNotMatch(lock, /@botiverse\/raft-sdk/);
});

test('legacy helper module is pure source and no longer imports SDK or performs service I/O', () => {
    assert.doesNotMatch(bridge, /@botiverse\/raft-sdk|createRaftAgent|\bclass RaftBridge\b/);
    assert.doesNotMatch(bridge, /^import\s.+from\s/m);
    assert.doesNotMatch(bridge, /\b(?:WebSocket|fetch|readFileSync|writeFileSync|setTimeout|setInterval)\b/);
    const data = stripTypeScriptTypes(bridge.replace(/\bexport\s+/g, ''));
    const helpers = runInNewContext(data + '\n({raftUserText, raftConversationTitle, raftAnswerText})');
    assert.equal(helpers.raftConversationTitle('#fixture'), 'Raft #fixture');
    assert.equal(helpers.raftUserText([{target:'dm:synthetic',sender:{name:'test'},content:'hello',attachments:[]}]), 'hello');
    assert.equal(helpers.raftAnswerText([{type:'text',text:'synthetic'}]), 'synthetic');
});

test('actual Node server has no Raft bridge import or lifecycle/listener registration', () => {
    assert.doesNotMatch(server, /from ['"]\.\/channels\/raft-bridge['"]|\bnew RaftBridge\b|\braftBridge\b/);
    assert.doesNotMatch(server, /\b(?:initializeRaftBot|restartRaftBot)\b|channelSettingsChanged\('raft'\)|\[\s*'raft',\s*\(\)\s*=>/);
});

test('Raft status handler is explicit static unavailable, independent of ambient preview flags', () => {
    for (const env of [{},{TORI_SOURCE_PREVIEW:'1'},{TORI_SOURCE_PREVIEW:'0',ALMA_GO_RAFT_OWNED:'1'}]) {
        const res = response();
        const handler = route('/api/raft/status', {process:{env}});
        handler({},res);
        assert.equal(res.statusCode,503);
        assert.equal(res.value.error,message);
        assert.equal(res.value.code,code);
    }
});

test('Raft known-channel route fails before stored mappings, unrelated channel still works', () => {
    let calls = 0;
    const handler = route('/api/channels/:platform',{databaseService:{
        getDistinctChannels(platform) { calls++; assert.equal(platform,'telegram'); return [{externalChatId:'synthetic'}]; },
    }});
    let res=response();
    handler({params:{platform:'raft'}},res);
    assert.equal(res.statusCode,503);
    assert.equal(res.value.code,code);
    assert.equal(calls,0);
    res=response();
    handler({params:{platform:'telegram'}},res);
    assert.equal(res.statusCode,200);
    assert.deepEqual(res.value.channels,[{externalChatId:'synthetic'}]);
    assert.equal(calls,1);
});

test('actual Go server has no linked Raft bridge or settings/boot/close calls', () => {
    const s = read('server-go/internal/server/server.go');
    const ownership = read('server-go/internal/server/raft.go');
    const lazy = read('server-go/internal/server/lazy.go');
    const status = read('server-go/internal/server/g189_raft.go');
    assert.doesNotMatch(s, /internal\/raftbridge|\braftbridge\.|s\.Raft\b|\braftOwned\(/);
    assert.doesNotMatch(ownership, /internal\/raftbridge|\braftbridge\./);
    assert.doesNotMatch(lazy, /sec\("raft"\)|return "raft"/);
    assert.doesNotMatch(status, /s\.Raft\b|idleFor\("RAFT"\)|ErrDefer/);
    assert.match(status, /http\.StatusServiceUnavailable/);
});

test('native Raft panel explains unavailable without polling, credential UI or actions', () => {
    const panel = read('desktop-native/internal/app/settings_channels_raft.go');
    assert.match(panel, /Raft is unavailable in this independent Tori build\./);
    assert.doesNotMatch(panel, /chSecretRow\(|chModelRow\(|chBindings\(|chUpdate\(|CHRaftStatus\(|chRaftFetchStatus\(|https?:\/\//);
});
