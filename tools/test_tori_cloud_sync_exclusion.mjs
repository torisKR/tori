/** Source and pure inert-module tests. Never import the Node API server. */
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { stripTypeScriptTypes } from 'node:module';
import { runInNewContext } from 'node:vm';
import test from 'node:test';
const read = path => readFileSync(new URL('../'+path, import.meta.url), 'utf8');
const svc = read('electron/cloud-sync/cloudSyncService.ts');
const constants = read('electron/cloud-sync/constants.ts');
const server = read('electron/server.ts');
const native = read('desktop-native/internal/app/settings_data.go');
const go = read('server-go/internal/cloudsync/cloudsync.go');
const message = 'Cloud sync is unavailable in this independent Tori build.';
const code = 'cloud_sync_unavailable';
function requirePureService() {
    // Guard before any dynamic import: the previous module had a top-level
    // DB import and read a config path during singleton construction.
    assert.doesNotMatch(svc, /\bimport\b|\brequire\s*\(|\bnew\s+CloudSyncService\b|homedir|readFile|writeFile|mkdir|existsSync|databaseService|process\.|setTimeout|setInterval|fetch\(|WebSocket|console\./);
    assert.doesNotMatch(constants, /\bimport\b|homedir|AlmaSync|CloudDocs|Documents|\bfs\./);
    assert.match(svc,/export function cloudSyncUnavailable\(/);
}
test('Node service and former constants cannot resolve legacy config or cloud directories', () => {
    requirePureService();
});
test('actual pure unavailable module returns fresh static response only', async () => {
    requirePureService();
    const { cloudSyncUnavailable } = await import('../electron/cloud-sync/cloudSyncService.ts');
    const first = cloudSyncUnavailable(), second = cloudSyncUnavailable();
    assert.deepEqual(first,{ error:message,code });
    assert.deepEqual(second,first);
    assert.notEqual(first,second);
});
test('API server constructor and lifecycle contain no cloud start, read or mutator', () => {
    assert.doesNotMatch(server,/cloudSyncService\.(?:start|getState|setSyncDir|setEnabled|pushSnapshot)\(/);
    assert.doesNotMatch(server,/\bcloudSyncService\s*\.\s*(?:start|stop|restart|[A-Za-z]*Callback)\s*\(/);
});
test('actual Node route bodies return 503 for all direct calls without inspecting request', () => {
    requirePureService();
    const pure = runInNewContext(stripTypeScriptTypes(svc.replace(/\bexport\s+/g,''))+'\ncloudSyncUnavailable');
    for (const method of ['getCloudSyncState','enableCloudSync','disableCloudSync','pushCloudSyncSnapshot']) {
        const re = new RegExp('    private (?:async )?'+method+'\\([^\\n]+\\) \\{([\\s\\S]*?)\\n    \\}');
        const found = server.match(re);
        assert.ok(found,method);
        const handler = runInNewContext(stripTypeScriptTypes('(function(_req, res) {'+found[1]+'})'),{cloudSyncUnavailable:pure});
        const req = new Proxy({}, {get(){throw Error('request must not be read')}});
        const res = { code:0, body:null, status(n){this.code=n;return this},json(b){this.body=JSON.parse(JSON.stringify(b));return this;} };
        handler(req,res);
        assert.equal(res.code,503,method);assert.deepEqual(res.body,{error:message,code});
    }
    // Generic preview prefix denial stays in place, not weakened into a
    // direct legacy configuration read by any of the handlers.
    assert.match(server, /['"]\/api\/cloud-sync['"]/);
});
test('actual first preview middleware refuses every cloud route before dispatch with generic 403', () => {
    const startMarker = '    private setupMiddleware() {\n';
    const endMarker = '        // Lifecycle endgame (server-go/PLAN.md):';
    const start = server.indexOf(startMarker), end = server.indexOf(endMarker, start + startMarker.length);
    assert.ok(start >= 0 && end > start);
    const block = server.slice(start+startMarker.length,end).replace('let normalized: string;','let normalized;');
    const middleware = [];
    runInNewContext(block,{app:{use:fn=>middleware.push(fn)},process:{env:Object.freeze({TORI_SOURCE_PREVIEW:'1',TORI_INSTANCE_ID:'fixture-only'})}},{timeout:1000});
    assert.equal(middleware.length,1);
    for (const path of ['/api/cloud-sync/state','/api/cloud-sync/enable','/api/cloud-sync/disable','/api/cloud-sync/push-snapshot']) {
        for (const method of ['GET','POST','PUT','DELETE']) {
            let called = false;
            const res = { code:0, body:null, status(n){this.code=n;return this},json(b){this.body=JSON.parse(JSON.stringify(b));return this},setHeader(){} };
            middleware[0]({path,method},res,()=>{called=true});
            assert.equal(called,false,path);
            assert.equal(res.code,403,path);
            assert.deepEqual(res.body,{error:'Unavailable in Tori local source preview'},path);
        }
    }
});
test('Go source registers only static unavailable without legacy path or DB call', () => {
    assert.doesNotMatch(go,/os\.UserHomeDir|os\.ReadFile|os\.WriteFile|os\.MkdirAll|filepath\.|QueryRowContext|\.db\(|ErrDefer|AlmaSync|cloud-sync\.json/);
    assert.match(go,/http\.StatusServiceUnavailable/);
    assert.match(go,/cloud_sync_unavailable/);
    for (const route of ['state','enable','disable','push-snapshot']) assert.ok(go.includes('/api/cloud-sync/'+route),route);
});
test('native Data UI does not start polling, pick cloud folders or read legacy snapshots', () => {
    assert.doesNotMatch(native,/dataSLoadCloud|dataSCloudAction|dataSCloudPicked|dataSCloudFolder|CloudSyncState\(|CloudSyncEnable\(|\.CloudSync\(|AlmaSync/);
    assert.match(native,/Cloud sync is unavailable in this independent Tori build\./);
});

test('unavailable notice and untouched-files message exist in all eight native locale catalogs', () => {
    const expected = ['en','ko','ja','zh','zh-TW','ru','vi','tr'];
    for (const lang of expected) {
        const data = JSON.parse(read('desktop-native/internal/i18n/locales/'+lang+'.json')).settings.data;
        assert.equal(typeof data.cloudSyncUnavailable, 'string', lang);
        assert.ok(data.cloudSyncUnavailable.length > 8 && data.cloudSyncUnavailableDescription.length > 8, lang);
        if (lang === 'en') assert.equal(data.cloudSyncUnavailable, message);
        else assert.notEqual(data.cloudSyncUnavailable, message, lang);
        if (lang === 'ko') {
            assert.equal(data.cloudSyncUnavailable, '독립 Tori 빌드에서는 클라우드 동기화를 사용할 수 없습니다.');
            assert.equal(data.cloudSyncUnavailableDescription, '기존 설정과 파일은 변경하지 않습니다.');
        }
    }
});
