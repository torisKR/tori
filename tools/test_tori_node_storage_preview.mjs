// Offline checks against actual production TS functions/method bodies. Only
// selected credential APIs run, with injected synthetic collaborators; no
// actual server/database/keychain/user-directory/HTTP operation.
import assert from 'node:assert/strict';
import { readFileSync, existsSync } from 'node:fs';
import { createCipheriv, createDecipheriv, pbkdf2Sync, randomBytes } from 'node:crypto';
import { stripTypeScriptTypes } from 'node:module';
import { runInNewContext } from 'node:vm';
import test from 'node:test';

const root = new URL('../', import.meta.url);
const source = path => readFileSync(new URL(path, root), 'utf8');
const observed = [];
const forbidden = new Proxy({}, { get(_, key) { observed.push(String(key)); throw Error('unexpected collaborator: ' + String(key)); } });
test.beforeEach(() => { observed.length = 0; });
test.afterEach(() => assert.deepEqual(observed, [], 'credential collaborator must not be touched even inside a catch'));
const marker = { TORI_SOURCE_PREVIEW: '1' };
const keys = ['ALMA_SAFE_STORAGE_KEY', 'ALMA_SAFE_STORAGE_ELECTRON_KEY', 'ALMA_SAFE_STORAGE_ELECTRON_CBC_KEY'];
const secureNames = [...keys,'ALMA_KEYCHAIN_SERVICE','ALMA_NATIVE_IDENTIFIER'];
const variants = secureNames.flatMap(k=>[k,k.toLowerCase(),k.slice(0,5).toLowerCase()+k.slice(5)]);
const fakeKey = Buffer.alloc(32, 2).toString('base64');
const blocked = /Tori Source Preview.*credential/i;
const previewFile = new URL('electron/headless/preview-credentials.ts', root);
function context(env = marker, deps = {}) {
    const ctx = { Buffer, process: { env, platform: 'linux' }, console, createCipheriv, createDecipheriv, pbkdf2Sync, randomBytes, fs: forbidden, db: forbidden, databaseService: forbidden, safeStorage: forbidden, path: forbidden, ...deps };
    if (existsSync(previewFile)) {
        const policy = source('electron/headless/preview-credentials.ts').replace(/^export /gm, '');
        runInNewContext(stripTypeScriptTypes(policy), ctx);
    }
    return ctx;
}
function standalone(path, marker1, marker2, ctx, names) {
    const body = source(path);
    const start = body.indexOf(marker1);
    const end = body.indexOf(marker2, start + marker1.length);
    assert.ok(start >= 0 && end > start, 'production source bounds missing: ' + path);
    return runInNewContext(stripTypeScriptTypes(body.slice(start, end).replace(/^export /gm, '') + '\n;({' + names.join(',') + '});'), ctx);
}
function storage(env, platform) {
    const ctx = context(env);
    const body = source('electron/headless/safe-storage.ts').replace(/^import .*;\n/gm, '').replace(/^export /gm, '');
    return runInNewContext(stripTypeScriptTypes(body + '\n;createSafeStorage(process.env,' + JSON.stringify(platform) + ');'), ctx);
}
function methods(path, names, env = marker, extra = {}) {
    const body = source(path);
    const chunks = names.map(name => {
        const re = new RegExp('^    (?:private )?(?:async )?' + name + '[<(]', 'm');
        const match = re.exec(body);
        assert.ok(match, 'production method missing: ' + name);
        const start = match.index;
        const relative = body.slice(start).search(/^    }$/m);
        assert.ok(relative >= 0, 'method end missing: ' + name);
        return body.slice(start, start + relative + 5);
    });
    return runInNewContext(stripTypeScriptTypes('new class {\n' + chunks.join('\n') + '\n}()'), context(env, extra));
}
function same(v, want) { assert.equal(JSON.stringify(v), JSON.stringify(want)); }
for (const platform of ['linux', 'darwin', 'win32']) {
    for (const supplied of [false, true]) {
        test('preview safeStorage refuses raw/encrypted operations (' + platform + ', ambient key ' + supplied + ')', () => {
            const env = { ...marker, ...(supplied ? Object.fromEntries(keys.map(k => [k, fakeKey])) : {}) };
            const ss = storage(env, platform);
            assert.equal(ss.isEncryptionAvailable(), false);
            for (const key of keys) assert.ok(!(key in env));
            assert.throws(() => ss.encryptString('synthetic'), blocked);
            assert.throws(() => ss.decryptString(Buffer.from('synthetic')), blocked);
            assert.throws(() => ss.decryptString(Buffer.from('v10synthetic')), blocked);
            assert.throws(() => ss.decryptString(Buffer.from([0,0x61,0x6e,0x31])), blocked);
        });
    }
}
test('preview storage scrubs case aliases and inherited native identity without parsing', () => {
    const env = { ...marker, ...Object.fromEntries(variants.map(k=>[k,'synthetic'])) };
    const ss = storage(env,'linux');
    for(const key of variants) assert.ok(!(key in env),key);
    assert.equal(ss.isEncryptionAvailable(),false);
});
test('ambient preview marker cannot be bypassed with a separate key environment', () => {
    const ctx = context(marker);
    const body = source('electron/headless/safe-storage.ts').replace(/^import .*;\n/gm, '').replace(/^export /gm, '');
    const env = { [keys[0]]: fakeKey };
    ctx.callerEnv = env;
    const ss = runInNewContext(stripTypeScriptTypes(body + '\n;createSafeStorage(callerEnv,"linux");'), ctx);
    assert.equal(ss.isEncryptionAvailable(), false);
    assert.ok(!(keys[0] in env));
    assert.throws(() => ss.encryptString('synthetic'), blocked);
});
test('late process marker closes a previously constructed storage', () => {
    const env = { [keys[0]]: fakeKey };
    const ss = storage(env, 'linux');
    const sealed = ss.encryptString('synthetic');
    env.TORI_SOURCE_PREVIEW = '1';
    assert.equal(ss.isEncryptionAvailable(),false);
    assert.throws(()=>ss.decryptString(sealed),blocked);
});
test('non-preview safeStorage preserves keyed and keyless behavior', () => {
    for (const env of [{}, { [keys[0]]: fakeKey }, { TORI_SOURCE_PREVIEW: '0' }]) {
        const ss = storage(env, 'linux');
        assert.equal(ss.decryptString(ss.encryptString('synthetic')), 'synthetic');
    }
});
test('keyless shim directly refuses raw crypto in preview, keeps nonpreview unchanged', () => {
    for (const env of [marker, {}]) {
        const {safeStorage: ss} = standalone('electron/headless/electron-shim.ts', 'export const safeStorage =', '/**\n * Real OS-backed encryption', context(env), ['safeStorage']);
        assert.equal(ss.isEncryptionAvailable(), false);
        if (env === marker) {
            assert.throws(() => ss.encryptString('synthetic'), blocked);
            assert.throws(() => ss.decryptString(Buffer.from('synthetic')), blocked);
        } else assert.equal(ss.decryptString(ss.encryptString('synthetic')), 'synthetic');
    }
});
const secretMethods = ['list','set','updateMeta','remove','encryptStoredSecrets','loadCache','getEnvSecrets','redactSecretValues'];
test('preview secrets cannot read cached values or touch DB, rejects writes/metadata/deletes', () => {
    const svc = methods('electron/services/secretsService.ts', secretMethods);
    svc.cache = new Map([['FIXTURE', { value:'synthetic', env:true }]]);
    same(svc.list(), []);
    same(svc.getEnvSecrets(), {});
    assert.equal(svc.cache, null);
    svc.encryptStoredSecrets();
    for(const [name,args] of [['set',['FIXTURE','synthetic']],['updateMeta',['FIXTURE',{}]],['remove',['FIXTURE']]]) assert.throws(()=>svc[name](...args),blocked);
});
test('provider route key seal/restore refuses raw, presealed and cached previous key', () => {
    const ctx = context(marker);
    const body = source('electron/provider-key-routes.ts').replace(/^import .*;\n/gm, '').replace(/^export /gm, '');
    const routes = runInNewContext(stripTypeScriptTypes(body+'\n;({sealKey,openKey,sealKeyRoutes,providerForModel});'), ctx);
    const offered = { isEncryptionAvailable:()=>true, encryptString:()=>Buffer.from('synthetic'), decryptString:()=> 'synthetic' };
    for(const value of ['raw', 'plain:'+Buffer.from('synthetic').toString('base64'), 'enc:'+Buffer.from('synthetic').toString('base64')]) assert.equal(routes.openKey(value,offered),'');
    assert.throws(()=>routes.sealKey('synthetic',offered),blocked);
    assert.throws(()=>routes.sealKeyRoutes([{id:'x',apiKey:'',models:['m']}],[{id:'x',apiKey:'raw',models:['m']}],offered),blocked);
    assert.throws(()=>routes.providerForModel({apiKey:'synthetic',keyRoutes:[{id:'a',apiKey:'other',models:['m']}]},'m',offered),blocked);
});
const reads = {
    getAllProviders:[], getProviderByIdFromDatabaseOnly:undefined, getEnabledProviders:[],
    listSecrets:[], getSecret:undefined, getMCPOAuthTokenByServerId:undefined, getAllMCPOAuthTokens:[],
};
const writes = ['createProvider','updateProvider','deleteProvider','upsertSecret','deleteSecret','saveMCPOAuthToken','updateMCPOAuthToken','deleteMCPOAuthToken','migrateMCPOAuthToken','clearAllData'];
for(const [name,want] of Object.entries(reads)) test('preview DB credential read '+name+' hides records before DB access',()=>{
    const instance = methods('electron/database-sqlite.ts',[name]); instance.db=forbidden;
    same(instance[name]('fixture'),want);
});
for(const name of writes) test('preview DB credential mutation '+name+' is refused before DB access',()=>{
    const instance=methods('electron/database-sqlite.ts',[name]); instance.db=forbidden;
    assert.throws(()=>instance[name]('fixture',{}),blocked);
});
for(const name of ['migrateDuplicatePredefinedProviders','migrateProvidersTableRemoveTypeConstraint','migrateMCPOAuthTokensRemoveForeignKey']) test('preview skips legacy credential copying '+name,()=>{
    const instance=methods('electron/database-sqlite.ts',[name],marker,{console:forbidden}); instance.sqlite=forbidden;
    assert.doesNotThrow(()=>instance[name]());
});
test('plugin secret factory cannot read/migrate or overwrite an existing secret file', async ()=>{
    const ctx = context(marker);
    const {createPluginSecretStorage} = standalone('electron/plugins/context.ts','const SECRETS_FORMAT =','const settingsListeners =',ctx,['createPluginSecretStorage']);
    const storage=createPluginSecretStorage('/dummy','fixture',forbidden);
    assert.equal(await storage.get('x'),undefined);
    await assert.rejects(storage.set('x','synthetic'),blocked);
    await assert.rejects(storage.delete('x'),blocked);
});
for(const [path,reads,writes] of [
    ['electron/copilot-service.ts',{ getAccountAccessToken:null,getAccountMeta:null,listAccounts:[],isAccountAuthenticated:false,isAuthenticated:false,migrateLegacyToken:undefined }, ['saveAccountToken','saveAccountMeta','saveCopilotToken','saveAccount','removeAccount','logout','getTokenForAccount','getToken','getAuthMessage','getCopilotToken','getUser']],
    ['electron/claude-subscription-service.ts',{ getStoredTokens:null,getCliOAuthCredentials:null,isAuthenticated:false,isTokenValid:false,getAccountUuid:'',detectCliLogin:false },['saveTokens','importTokens','logout','refreshTokens','getAccessToken','getAuthorizationUrl','startAuthorization','completeAuthorization','exchangeCodeForTokens','getDeviceId','getUserProfile','getUsageQuota']],
    ['electron/mcp-oauth-service.ts',{ clientInformation:undefined,tokens:undefined,startPeriodicRefresh:undefined,refreshAllTokens:undefined,refreshTokenIfNeeded:'no_token',hasOAuthConfig:false,getOAuthStatus:{isAuthorized:false,needsReauth:false} },['saveClientInformation','saveTokens','saveCodeVerifier','codeVerifier','invalidateCredentials','redirectToAuthorization','revokeOAuth','recordError','clearError']],
]) {
    for(const [name,want] of Object.entries(reads)) test(path+' preview read '+name+' hides existing state and skips collaborator',async()=>{
        const instance=methods(path,[name],marker,{console:forbidden});
        instance.goPost=forbidden; instance.cachedTokens={access_token:'synthetic'};
        same(await instance[name]('fixture'),want);
    });
    for(const name of writes) test(path+' preview operation '+name+' refuses direct credential access',async()=>{
        const instance=methods(path,[name],marker,{console:forbidden});
        instance.goPost=forbidden; instance.cachedTokens={access_token:'synthetic'};
        await assert.rejects(async()=>instance[name]('fixture',{}),blocked);
    });
}
test('shared file helper refuses credential writes and chmod in preview', async()=>{
    const body=source('electron/secret-file.ts').replace(/^import .*;\n/gm,'').replace(/^export /gm,'');
    const funcs=runInNewContext(stripTypeScriptTypes(body+'\n;({writeSecretFile,closeSecretFile});'),context());
    await assert.rejects(funcs.writeSecretFile('/dummy','synthetic'),blocked);
    await assert.doesNotReject(funcs.closeSecretFile('/dummy'));
});
test('actual Node entry scrubs all inherited secure-storage identities before dynamic server import', ()=>{
    const text=source('electron/headless/server-entry.ts');
    const marker=text.indexOf("process.env.TORI_SOURCE_PREVIEW = '1';");
    const load=text.indexOf("await import('../server.js')");
    assert.ok(marker>=0&&load>marker);
    const startup=text.slice(marker, text.indexOf('// Run under the Go',marker));
    const env={...Object.fromEntries(variants.map(k=>[k,'fixture']))};
    runInNewContext(stripTypeScriptTypes(startup),context(env));
    for(const key of variants) assert.ok(!(key in env),key);
});
test('normal secret service preserves sealed and keyless encode/read behavior on synthetic rows', () => {
    for (const key of ['', fakeKey]) {
        const env = key ? { [keys[0]]: key } : {};
        const ss = storage(env, 'linux');
        const rows = new Map();
        const databaseService = {
            listSecrets: () => [...rows.values()],
            getSecret: name => rows.get(name),
            upsertSecret: row => rows.set(row.name, { ...row, createdAt: 'c', updatedAt: 'u' }),
        };
        const ctx = context({}, { databaseService, electron: { keychainSafeStorage: ss } });
        const body = source('electron/services/secretsService.ts').replace(/^import .*;\n/gm, '').replace(/^export /gm, '');
        const svc = runInNewContext(stripTypeScriptTypes(body+'\n;secretsService;'),ctx);
        svc.set('FIXTURE','not-a-real-key');
        assert.equal(rows.get('FIXTURE').encryptedValue.startsWith(key ? 'enc:' : 'plain:'), true);
        same(svc.getEnvSecrets(), { FIXTURE:'not-a-real-key' });
        assert.equal(svc.redactSecretValues('x not-a-real-key y'), 'x [REDACTED:FIXTURE] y');
    }
});
test('normal provider key routes preserve selection, sealed and previous key behavior', () => {
    const ss = storage({}, 'linux');
    const body = source('electron/provider-key-routes.ts').replace(/^import .*;\n/gm, '').replace(/^export /gm, '');
    const ctx=context({}, { electron: { keychainSafeStorage:ss } });
    const routes = runInNewContext(stripTypeScriptTypes(body+'\n;({sealKey,openKey,sealKeyRoutes,providerForModel});'),ctx);
    const saved=routes.sealKeyRoutes([{ id:'f',apiKey:'not-a-real-key',models:['m'] }],[],ss);
    assert.equal(routes.openKey(saved[0].apiKey,ss),'not-a-real-key');
    const updated=routes.sealKeyRoutes([{ id:'f',apiKey:'',models:['m'] }],saved,ss);
    assert.equal(updated[0].apiKey,saved[0].apiKey);
    assert.equal(routes.providerForModel({apiKey:'other',keyRoutes:updated},'m',ss).apiKey,'not-a-real-key');
});
test('ordinary plugin secret storage preserves synthetic legacy read/write and migration, never real fs', async () => {
    const memory = new Map([['/dummy/secrets.json',JSON.stringify({ fixture:'synthetic' })]]);
    const fs = {
        existsSync: p=>memory.has(p),
        readFileSync: p=>memory.get(p),
        writeFileSync: (p,data)=>memory.set(p,data),
        chmodSync:()=>{},
    };
    const {createPluginSecretStorage}=standalone('electron/plugins/context.ts','const SECRETS_FORMAT =','const settingsListeners =',context({}, { fs, path:{join:(a,b)=>a+'/'+b}, console:{warn(){},log(){} } }),['createPluginSecretStorage']);
    const ss=storage({[keys[0]]:fakeKey},'linux');
    const store=createPluginSecretStorage('/dummy','fixture',ss);
    assert.equal(await store.get('fixture'),'synthetic');
    assert.equal(JSON.parse(memory.get('/dummy/secrets.json')).format,'alma-safestorage-v1');
    await store.set('second','synthetic-2');
    const reopen=createPluginSecretStorage('/dummy','fixture',ss);
    assert.equal(await reopen.get('second'),'synthetic-2');
    await reopen.delete('fixture');
    assert.equal(await reopen.get('fixture'),undefined);
});
test('normal shared file helper writes only via synthetic collaborator',async()=>{
    const mem=[];
    const fs={promises:{stat:async()=>({mode:0o644}),chmod:async(p,m)=>mem.push(['chmod',p,m]),writeFile:async(p,d,o)=>mem.push(['write',p,d,o.mode])}};
    const body=source('electron/secret-file.ts').replace(/^import .*;\n/gm,'').replace(/^export /gm,'');
    const funcs=runInNewContext(stripTypeScriptTypes(body+'\n;({writeSecretFile,closeSecretFile});'),context({}, {fs}));
    await funcs.writeSecretFile('/fixture','not-a-real-key');
    same(mem,[['chmod','/fixture',0o600],['write','/fixture','not-a-real-key',0o600]]);
});
test('normal DB credential reads still reach their selected synthetic store',()=>{
    const rows=[{id:'fixture'}];
    const chain={select:()=>chain,from:()=>chain,orderBy:()=>chain,where:()=>chain,all:()=>rows,get:()=>rows[0]};
    const deps={providers:{createdAt:'a',id:'b'},secrets:{name:'c'},mcpOAuthTokens:{serverId:'d'},eq:()=>true,desc:()=>true};
    const names=['getAllProviders','getProviderByIdFromDatabaseOnly','listSecrets','getSecret','getMCPOAuthTokenByServerId'];
    const instance=methods('electron/database-sqlite.ts',names,{},deps);
    instance.db=chain;
    same(instance.getAllProviders(),rows);
    same(instance.getProviderByIdFromDatabaseOnly('fixture'),rows[0]);
    same(instance.listSecrets(),rows);
    same(instance.getSecret('fixture'),rows[0]);
    same(instance.getMCPOAuthTokenByServerId('fixture'),rows[0]);
});
test('normal MCP OAuth stores and reads synthetic tokens via existing fallback format', async()=>{
    let row;
    const db={getMCPOAuthTokenByServerId:()=>row,saveMCPOAuthToken:(_id,patch)=>{row={...row,...patch}}};
    const body=source('electron/mcp-oauth-service.ts').replace(/^import .*;\n/gm,'').replace(/^export /gm,'');
    const provider=runInNewContext(stripTypeScriptTypes(body+'\n;new MCPServerOAuthProvider("fixture","fixture");'),context({}, {db,safeStorage:storage({},'linux')}));
    await provider.saveTokens({access_token:'not-a-real-key',token_type:'Bearer',refresh_token:'not-a-real-refresh'});
    assert.equal(row.accessToken,Buffer.from('not-a-real-key').toString('base64'));
    assert.equal((await provider.tokens()).access_token,'not-a-real-key');
    assert.equal((await provider.tokens()).refresh_token,'not-a-real-refresh');
    await provider.saveCodeVerifier('synthetic-code');
    assert.equal(await provider.codeVerifier(),'synthetic-code');
});
test('preview syntax and active imports of every changed credential module',()=>{
    const modules=['headless/safe-storage.ts','headless/electron-shim.ts','services/secretsService.ts','provider-key-routes.ts','database-sqlite.ts','secret-file.ts','copilot-service.ts','claude-subscription-service.ts','mcp-oauth-service.ts','plugins/context.ts'];
    for (const mod of modules) {
        const ts=source('electron/'+mod);
        const js=stripTypeScriptTypes(ts,{mode:'transform'});
        assert.match(js,/^import \{[^\n]+\} from ['"][^'"]*preview-credentials['"];/m,mod);
    }
});

// The early database gate is tested through the actual initialize() method,
// using a synthetic in-memory SQLite database for the read-only SQL and spies
// for the separate writable connection. No user's database is opened, and the
// real native driver/SQLite sidecar behavior is not exercised by this fixture.
const { DatabaseSync } = await import('node:sqlite');
const protectedRows = ['providers','providers_new','mcp_oauth_tokens','mcp_oauth_tokens_new','secrets'];
const triggerProbe = "SELECT 1 FROM main.sqlite_schema WHERE type = 'trigger' AND lower(tbl_name) IN (?, ?, ?, ?, ?) LIMIT 1";
const sidecarStats = ['lstat','lstat:-wal','lstat:-shm','lstat:-journal'];
async function previewDatabaseFixture({ddl = '', env = marker, file = 'regular', sidecars = {}, probeFailure = ''} = {}) {
    const fixture = new DatabaseSync(':memory:');
    fixture.exec(ddl);
    const calls = [];
    let openedReadOnly = false;
    class SyntheticDatabaseConstructor {
        constructor(_path, opts) {
            if (!opts) {
                calls.push('writable-open');
                return { pragma: sql => calls.push('writable-pragma:' + sql) };
            }
            calls.push('readonly-open');
            same(opts, { readonly:true, fileMustExist:true });
            openedReadOnly = true;
            if (probeFailure === 'open') throw Error('synthetic database error');
            return {
                prepare: sql => {
                    calls.push(sql);
                    if (sql !== triggerProbe) assert.match(sql, /^PRAGMA main\.table_list$|^SELECT 1 FROM main\."(?:providers|providers_new|mcp_oauth_tokens|mcp_oauth_tokens_new|secrets)" LIMIT 1$/);
                    if (probeFailure === 'query') throw Error('synthetic lookup error');
                    if (probeFailure === 'empty-metadata') return {all:()=>[]};
                    return fixture.prepare(sql);
                },
                close: () => calls.push('readonly-close'),
            };
        }
    }
    const fs = {
        lstatSync: path => {
            const suffix = path.slice('/synthetic/chat_threads.db'.length);
            calls.push(suffix ? 'lstat:' + suffix : 'lstat');
            const kind = suffix ? sidecars[suffix] ?? 'missing' : file;
            if (kind === 'missing' || kind === 'stat-error') {
                throw Object.assign(Error('synthetic stat error'), {code:kind === 'missing' ? 'ENOENT' : 'EACCES'});
            }
            return {size:kind === 'zero' ? 0 : 4096,isFile:()=>kind === 'regular' || kind === 'zero'};
        },
        existsSync: () => file !== 'missing',
        statSync: () => ({size:file === 'zero' ? 0 : 4096}),
    };
    const names = ['initialize'];
    // Extract the new helper only when present so the regression actually
    // reaches the ungated startup on the original source (red case).
    if (source('electron/database-sqlite.ts').includes('private preflightPreviewDatabase(')) names.push('preflightPreviewDatabase');
    const instance = methods('electron/database-sqlite.ts',names,env,{
        fs, DatabaseConstructor:SyntheticDatabaseConstructor,
        drizzle:()=>{ calls.push('drizzle'); return {}; },
        console:{log:()=>{},error:()=>{},warn:()=>{}},
        setTimeout:()=>({unref:()=>{}}),
    });
    instance.dbPath = '/synthetic/chat_threads.db';
    instance.createTables = () => calls.push('createTables');
    instance.ensureGalleryCacheReady = () => calls.push('gallery');
    instance.initializeMemoryAndEmbeddings = () => calls.push('memory');
    try {
        await instance.initialize();
        return {calls,openedReadOnly,error:null};
    } catch (err) {
        return {calls,openedReadOnly,error:err.message};
    } finally {
        fixture.close();
    }
}
const previewDbBlocked = /Tori Source Preview: .*credential/i;
for (const table of protectedRows) {
    test('preview populated '+table+' stops before writable DB and migrations',async()=>{
        const result = await previewDatabaseFixture({ddl:`CREATE TABLE ${table}(opaque TEXT); INSERT INTO ${table} VALUES(NULL);`});
        assert.match(result.error ?? '',previewDbBlocked);
        assert.deepEqual(result.calls,[...sidecarStats,'readonly-open','PRAGMA main.table_list',triggerProbe,`SELECT 1 FROM main."${table}" LIMIT 1`,'readonly-close']);
    });
}
for(const ddl of [
    'CREATE TABLE PROVIDERS(opaque TEXT); INSERT INTO PROVIDERS VALUES(\'synthetic\');',
    'CREATE VIEW secrets AS SELECT 1;',
    'CREATE VIRTUAL TABLE mcp_oauth_tokens USING fts5(opaque);',
]) test('preview rejects protected case aliases and non-ordinary schema objects: '+ddl.split(';')[0],async()=>{
    const result=await previewDatabaseFixture({ddl});
    assert.match(result.error ?? '',previewDbBlocked);
    assert.ok(result.calls.includes('readonly-close'));
    assert.ok(!result.calls.includes('writable-open'));
});
for (const probeFailure of ['open','query','empty-metadata']) test('preview fails closed on readonly preflight failure: '+probeFailure,async()=>{
    const result=await previewDatabaseFixture({probeFailure});
    assert.match(result.error ?? '',previewDbBlocked);
    assert.ok(!result.calls.includes('writable-open'));
    assert.equal(result.calls.includes('readonly-close'),probeFailure!=='open');
});
for (const file of ['non-file','stat-error']) test('preview refuses nonregular/inaccessible database: '+file,async()=>{
    const result=await previewDatabaseFixture({file});
    assert.match(result.error ?? '',previewDbBlocked);
    assert.deepEqual(result.calls,['lstat']);
});
test('preview admits empty protected ordinary tables and existing ordinary data',async()=>{
    const ddl=protectedRows.map(name=>`CREATE TABLE ${name}(opaque TEXT);`).join('')+'CREATE TABLE app_settings(settings_data TEXT); INSERT INTO app_settings VALUES(\'{}\');';
    const r=await previewDatabaseFixture({ddl});
    assert.equal(r.error,null);
    assert.deepEqual(r.calls.slice(0,14), [...sidecarStats,'readonly-open','PRAGMA main.table_list',triggerProbe,...protectedRows.map(name=>`SELECT 1 FROM main."${name}" LIMIT 1`),'readonly-close','writable-open']);
    assert.ok(r.calls.includes('writable-pragma:journal_mode = WAL'));
    assert.ok(r.calls.includes('createTables'));
});
for (const file of ['missing','zero']) test('preview fresh '+file+' database remains initializable',async()=>{
    const r=await previewDatabaseFixture({file});
    assert.equal(r.error,null);
    assert.deepEqual(r.calls.slice(0,7),[...sidecarStats,'writable-open','writable-pragma:auto_vacuum = INCREMENTAL','writable-pragma:journal_mode = WAL']);
    assert.ok(r.calls.includes('createTables'));
});
test('ordinary startup does not preflight/reject an existing populated database',async()=>{
    const r=await previewDatabaseFixture({ddl:'CREATE TABLE providers(opaque TEXT); INSERT INTO providers VALUES(\'synthetic\');',env:{TORI_SOURCE_PREVIEW:'0'}});
    assert.equal(r.error,null);
    assert.equal(r.calls[0],'writable-open');
    assert.ok(r.calls.includes('createTables'));
});

for (const file of ['missing','zero']) for(const suffix of ['-wal','-shm','-journal']) test('preview refuses orphan sidecar even on '+file+' database: '+suffix,async()=>{
    const r=await previewDatabaseFixture({file,sidecars:{[suffix]:'zero'}});
    assert.match(r.error ?? '',previewDbBlocked);
    assert.ok(!r.calls.includes('readonly-open') && !r.calls.includes('writable-open'));
});
for(const suffix of ['-wal','-shm','-journal']) for(const kind of ['non-file','stat-error']) test('preview refuses inaccessible/nonregular sidecar '+suffix+': '+kind,async()=>{
    const r=await previewDatabaseFixture({sidecars:{[suffix]:kind}});
    assert.match(r.error ?? '',previewDbBlocked);
    assert.ok(!r.calls.includes('readonly-open') && !r.calls.includes('writable-open'));
});
test('preview existing regular database with regular sidecars still uses readonly preflight',async()=>{
    const r=await previewDatabaseFixture({sidecars:{'-wal':'regular','-shm':'regular'}});
    assert.equal(r.error,null);
    assert.deepEqual(r.calls.slice(0,7),[...sidecarStats,'readonly-open','PRAGMA main.table_list',triggerProbe]);
});
for(const table of protectedRows) test('preview refuses trigger attached to empty protected table: '+table,async()=>{
    const r=await previewDatabaseFixture({ddl:`CREATE TABLE ${table.toUpperCase()}(opaque TEXT); CREATE TRIGGER synthetic_insert AFTER INSERT ON ${table.toUpperCase()} BEGIN SELECT 1; END;`});
    assert.match(r.error ?? '',previewDbBlocked);
    assert.deepEqual(r.calls,[...sidecarStats,'readonly-open','PRAGMA main.table_list',triggerProbe,'readonly-close']);
});
test('preview does not reject unrelated ordinary table triggers in this scoped gate',async()=>{
    const r=await previewDatabaseFixture({ddl:'CREATE TABLE unrelated(id TEXT); CREATE TRIGGER unrelated_insert AFTER INSERT ON unrelated BEGIN SELECT 1; END;'});
    assert.equal(r.error,null);
    assert.ok(r.calls.includes(triggerProbe) && r.calls.includes('createTables'));
});
