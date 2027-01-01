// Offline regression against production Node source fragments. No dependency
// graph, server, user home, filesystem writes, network, timers or helper process.
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { stripTypeScriptTypes } from 'node:module';
import path from 'node:path';
import { runInNewContext } from 'node:vm';
import test from 'node:test';

const read = file => readFileSync(new URL('../' + file, import.meta.url), 'utf8');
const preview = { TORI_SOURCE_PREVIEW: '1' };
const server = read('electron/server.ts');
function method(file, name) {
    const text = read(file);
    const re = new RegExp('^    (?:private |public )?(?:async )?' + name + '\\(', 'm');
    const m = re.exec(text);
    assert.ok(m, name + ' must be production code');
    const rest = text.slice(m.index + m[0].length);
    const end = rest.search(/^    }$/m);
    assert.ok(end >= 0, name);
    return text.slice(m.index, m.index + m[0].length + end + '    }'.length);
}
function context(env = preview, extra = {}) {
    const seen = [];
    const forbid = name => { seen.push(name); throw Error('unexpected collaborator ' + name); };
    const forbidden = new Proxy({}, { get(_, key) { forbid(String(key)); } });
    return { seen, ctx: { process: { env, platform: 'darwin' }, console: {error(){},warn(){},log(){}},
        databaseService: forbidden, fs: forbidden, fsp: forbidden, app: forbidden, path: forbidden,
        personalStateDir: () => forbid('personalStateDir'),
        GO_CRON_URL: 'synthetic-go', GO_ARCHIVE_URL: '', GO_MAC_NOTIFICATIONS: '',
        setTimeout: () => forbid('timer'), setInterval: () => forbid('interval'),
        clearTimeout: () => forbid('clear timer'), clearInterval: () => forbid('clear interval'),
        goBridgePost: () => forbid('Go request'), setIntervalPhaseSource: () => forbid('phase source'),
        ...extra } };
}
function instance(file, names, ctx, fields = '') {
    return runInNewContext(stripTypeScriptTypes('new class {\n' + fields + '\n' +
        names.map(n => method(file,n)).join('\n') + '\n}()'), ctx, {timeout:1000});
}
const serverFile = 'electron/server.ts';
for (const name of ['initializeCronService','initializeGoCron','initializePersonalAgent',
    'initializeThreadArchiver','initializeActivityRecorder','resetStuckGenerations',
    'startNotificationWatcher','restoreLoops','restoreScheduledSends','ensureLoopTimer',
    'armScheduledSendTimer','tickLoops','tickScheduledSends']) {
    test('preview ' + name + ' never reaches scheduler, user state, helper or timer',async()=>{
        const {seen,ctx}=context(preview);
        const i=instance(serverFile,[name],ctx, 'loopTimer = null; loopingThreadIds = new Set(["loop"]); scheduledSendTimer = null; scheduledSendThreadIds = new Set(["send"]);');
        if(name==='initializeCronService') i.initializeGoCron=()=>{seen.push('start Go cron');throw Error('unexpected')};
        if(name==='startNotificationWatcher') i.notificationWatcher=null;
        await assert.doesNotReject(async()=>i[name]({}));
        assert.deepEqual(seen,[]);
    });
}
test('preview direct scheduler writes cannot mutate existing thread metadata',()=>{
    const {seen,ctx}=context();
    const i=instance(serverFile,['setLoop','setScheduledSend'],ctx,
        'loopingThreadIds = new Set(["loop"]); scheduledSendThreadIds = new Set(["send"]);');
    assert.throws(()=>i.setLoop('loop',null),/preview/i);
    assert.throws(()=>i.setScheduledSend('send',null),/preview/i);
    assert.equal(i.loopingThreadIds.has('loop'),true);
    assert.equal(i.scheduledSendThreadIds.has('send'),true);
    assert.deepEqual(seen,[]);
});
test('preview direct CronService.start cannot load existing jobs or arm a timer',()=>{
    const {seen,ctx}=context(preview,{WATCHDOG_INTERVAL_MS:100});
    const i=instance('electron/services/cronService.ts',['start'],ctx);
    i.loadFromFile=()=>{seen.push('cron read')};
    i.connectWebSocket=()=>{seen.push('cron websocket')};
    i.loadAndScheduleAll=()=>{seen.push('cron schedules')};
    i.start();
    assert.deepEqual(seen,[]);
});
test('preview direct CronService mutation/dispatch methods cannot create, remove, update, toggle or run jobs',async()=>{
    const {seen,ctx}=context();
    const i=instance('electron/services/cronService.ts',['addJob','removeJob','updateJob','toggleJob','runJobNow'],ctx);
    i.reloadJobsFromFile=()=>{seen.push('cron file read');};
    i.getJob=()=>{seen.push('cron job lookup');};
    assert.throws(()=>i.addJob({}),/preview/i);
    assert.throws(()=>i.removeJob('fixture'),/preview/i);
    assert.throws(()=>i.updateJob('fixture',{}),/preview/i);
    assert.throws(()=>i.toggleJob('fixture',true),/preview/i);
    await assert.rejects(i.runJobNow('fixture'),/preview/i);
    assert.deepEqual(seen,[]);
});
test('direct Go cron callback denies before dispatch or observer', async()=>{
    const {seen,ctx}=context();
    const i=instance(serverFile,['goCronOp'],ctx);
    i.cronSendToTelegram=()=>{seen.push('deliver');return Promise.resolve()};
    await assert.rejects(i.goCronOp({op:'deliver',target:'synthetic',text:'x'}),/preview/i);
    assert.deepEqual(seen,[]);
});
test('normal CronService initialization still builds and starts its own service',()=>{
    const calls=[];
    class CronService { constructor(){calls.push('construct')} setObserver(){} setSendToTelegram(){}
        setSendToDiscord(){} setSendToWeixin(){} setSendToFeishu(){} setSendToLark(){} setPostToThread(){}
        start(){calls.push('start')} }
    const {ctx}=context({}, {GO_CRON_URL:'', CronService});
    instance(serverFile,['initializeCronService'],ctx).initializeCronService();
    assert.deepEqual(calls,['construct','start']);
});
test('ordinary Go cron ownership still takes the Go path',()=>{
    const {ctx}=context({},{GO_CRON_URL:'synthetic'});
    const i=instance(serverFile,['initializeCronService'],ctx);
    let calls=0; i.initializeGoCron=()=>{calls++}; i.initializeCronService();
    assert.equal(calls,1);
});

const skillsFile = 'electron/skills/skillsManager.ts';
test('preview skill load, legacy deletion sweep and remote scan never see disk or collaborators', async()=>{
    const {seen,ctx}=context();
    const i=instance(skillsFile,['loadSkills','cleanupLegacyBundledSkills','goSkillsEnv','goScanRemoteProjectSkills'],ctx,'skills = new Map()');
    i.getDisabledFolders=()=>{seen.push('settings getter');throw Error('unexpected')};
    i.resolveBundledSkillsDir=()=>{seen.push('ambient resource');throw Error('unexpected')};
    i.scanRemoteProjectSkills=()=>{seen.push('remote');throw Error('unexpected')};
    assert.equal(JSON.stringify(await i.loadSkills('/synthetic/alma')), '[]');
    await i.cleanupLegacyBundledSkills([]);
    assert.equal(JSON.stringify(await i.goSkillsEnv()),'{"bundledDir":null}');
    assert.equal(JSON.stringify(await i.goScanRemoteProjectSkills('fixture','/synthetic')), '[]');
    assert.deepEqual(seen,[]);
});
test('preview direct skill writes fail before any file or remote lookup', async()=>{
    const {seen,ctx}=context();
    const i=instance(skillsFile,['ensurePersonalSkillsDir','writableSkillDir','importSkill','deleteSkill'],ctx,'skills = new Map()');
    i.resolveBundledSkillsDir=()=>{seen.push('ambient resource');throw Error('unexpected')};
    assert.throws(()=>i.ensurePersonalSkillsDir(), /preview/i);
    await assert.rejects(i.writableSkillDir('/synthetic'), /preview/i);
    await assert.rejects(i.importSkill('/synthetic','project','/synthetic'),/preview/i);
    await assert.rejects(i.deleteSkill('fixture'),/preview/i);
    assert.deepEqual(seen,[]);
});
function taskModule(env) {
    const seen=[];
    const fixture={id:'old-alma-task',status:'running',updatedAt:new Date().toISOString()};
    const body=read('electron/tools/taskManager.ts').replace(/^import .*;\n/gm,'').replace(/^export /gm,'');
    const ctx={process:{env}, homedir:()=>'/synthetic/home',join:path.posix.join,
        existsSync:p=>{seen.push(['exists',p]);return true;},
        readFileSync:p=>{seen.push(['read',p]);return JSON.stringify([fixture]);},
        writeFileSync:p=>seen.push(['write',p]),
        appendFileSync:p=>seen.push(['append',p]),
        mkdirSync:p=>seen.push(['mkdir',p]),
        syncTaskResultToCrew:()=>seen.push(['crew']),
        console:{log(){},warn(){},error(){}},
    };
    const api=runInNewContext(stripTypeScriptTypes(body+'\n;({tasks,persistTasks,persistTasksLocally,loadTasks,syncTaskFromDisk,appendTaskLog,appendTaskLogLocally,getTaskMessages,setTaskPersistence});'),ctx,{timeout:1000});
    return {seen,api};
}
test('preview task module import never reads or cleanup-writes inherited tasks.json',()=>{
    const {seen,api}=taskModule(preview);
    assert.deepEqual(seen,[]);
    assert.equal(api.tasks.size,0);
    const owned={id:'local-in-memory',messages:[{role:'user',content:'fixture',timestamp:'now'}]};
    api.tasks.set(owned.id,owned);
    api.setTaskPersistence({persist:()=>seen.push('mirror persist'), log:()=>seen.push('mirror log')});
    api.loadTasks(); api.persistTasks(); api.persistTasksLocally();
    api.appendTaskLog(owned.id,'fixture'); api.appendTaskLogLocally(owned.id,'fixture');
    assert.equal(api.syncTaskFromDisk(owned.id),owned);
    assert.equal(api.syncTaskFromDisk('old-alma-task'),undefined);
    assert.equal(JSON.stringify(api.getTaskMessages(owned.id)),JSON.stringify(owned.messages));
    assert.deepEqual(seen,[]);
});
test('non-preview module retains ordinary synthetic interrupted-task cleanup and persistence',()=>{
    const {seen,api}=taskModule({});
    assert.equal(api.tasks.get('old-alma-task').status,'failed');
    assert.ok(seen.some(([op,p])=>op==='read'&&p.endsWith('/.config/alma/tasks/tasks.json')));
    assert.ok(seen.some(([op,p])=>op==='write'&&p.endsWith('/.config/alma/tasks/tasks.json')));
    assert.ok(seen.some(([op])=>op==='crew'));
});
test('preview Go task mirror cannot register listeners or push inherited snapshots even with a store hint',()=>{
    const src=read('electron/go-tasks-mirror.ts').replace(/^import .*;\n/gm,'').replace(/^export /gm,'');
    const seen=[];
    const api=runInNewContext(stripTypeScriptTypes(src+'\n;({startGoTasksMirror,goTasksMirrorOn});'),{
        process:{env:preview},
        onTaskRecordChange:()=>{seen.push('listener')},setTaskPersistence:()=>{seen.push('persistence')},
        listTasks:()=>{seen.push('snapshot');return[]},queueMicrotask:()=>{seen.push('microtask')},
    });
    api.startGoTasksMirror(()=>{seen.push('post');return Promise.resolve()},{store:true});
    assert.equal(api.goTasksMirrorOn(),false);
    assert.deepEqual(seen,[]);
});

test('preview API spec cannot touch original Alma path even directly',()=>{
    const raw=read('electron/api-spec-generator.ts');
    const prefix=raw.slice(raw.indexOf('export function generateApiSpec('),raw.indexOf('    const spec ='));
    const {seen,ctx}=context();
    const fn=runInNewContext(stripTypeScriptTypes(prefix.replace('export ','')+'\nreturn "synthetic-path"; }\n;generateApiSpec'),ctx);
    assert.throws(()=>fn(23001),/preview/i);
    assert.deepEqual(seen,[]);
});
test('preview route-table dump ignores arbitrary inherited output file',()=>{
    const body=read('electron/route-table.ts').replace(/^import .*;\n/gm,'').replace(/^export /gm,'');
    const {seen,ctx}=context({...preview,ALMA_NODE_ROUTE_TABLE:'/synthetic/alma/private'});
    const api=runInNewContext(stripTypeScriptTypes(body+'\n;({recordRouteTable,writeRouteTable});'),ctx);
    api.recordRouteTable({});
    api.writeRouteTable();
    assert.deepEqual(seen,[]);
});
test('preview direct Mac computer-use resolver/connection never touches ambient helper or socket',async()=>{
    const file = 'electron/tools/computerUseManager.ts';
    const body = read(file);
    const from=body.indexOf('function resolveHelperBinary()');
    const until=body.indexOf('function defaultSocketPath()',from);
    assert.ok(from>=0&&until>from);
    const {seen,ctx}=context({...preview,ALMA_TEST_COMPUTER_USE_HELPER:'/synthetic/alma-helper'}, {
        ComputerUseError:class extends Error {constructor(payload){super(payload.message)}},
        fileURLToPath:()=>'/synthetic/module',
        path:path.posix,
    });
    ctx.existsSync=p=>{seen.push(['helper lookup',p]);return true;};
    // Only replace module URL; the VM does not import or evaluate a helper.
    const resolve=runInNewContext(stripTypeScriptTypes(body.slice(from,until).replace('import.meta.url','"file:///synthetic/module"')+'\n;resolveHelperBinary'),ctx);
    assert.equal(resolve(),null);
    const i=instance(file,['ensureConnected','shutdown'],ctx,
        'conn={usable:true}; child={}; connecting=null; quitting=false;');
    i.call=()=>{seen.push('shutdown request');throw Error('unexpected')};
    i.teardown=()=>{seen.push('teardown')};
    await assert.rejects(i.ensureConnected(),/preview/i);
    await i.shutdown();
    assert.deepEqual(seen,[]);
});

test('actual Node serve is blocked before data-root creation, even with Go/native/instance markers', async()=>{
    const entry = read('electron/headless/server-entry.ts');
    const from = entry.indexOf('async function serve(options: CliOptions)');
    const until = entry.indexOf('    locateResources();', from);
    assert.ok(from >= 0 && until > from && entry.indexOf("await import('../server.js')", until) > until);
    const readiness = entry.match(/^const TORI_REVIEWED_BACKEND_STAGE = .*;$/m)?.[0] ?? '';
    const prefix = stripTypeScriptTypes(readiness + '\n' + entry.slice(from, until) + '\n}\nserve(options);');
    for (const env of [{}, {TORI_SOURCE_PREVIEW:'1'}, {
        TORI_SOURCE_PREVIEW:'0', TORI_INSTANCE_ID:'fake', ALMA_NATIVE_BUNDLE:'1', ALMA_GO_BRIDGE_SECRET:'fixture',
        ALMA_STDIN_WATCHDOG:'1', TORI_BACKEND_READY:'1',
    }]) {
        const calls=[];
        const ctx={
            process:{env, exit(code){calls.push(['exit',code]);throw Error('exit '+code)}},
            console:{error:(message)=>calls.push(['message',String(message)])},
            configurePreviewDataRoot:()=>{calls.push(['data root']);throw Error('unexpected data root')},
            PREVIEW_DATA_ROOT_ERROR:'synthetic denied',
            options:{command:'serve',port:1234,dataDir:'/synthetic/Tori'},
        };
        await assert.rejects(runInNewContext(prefix,ctx,{timeout:1000}),/exit 2/);
        assert.equal(calls.some(c=>c[0]==='data root'),false);
        assert.ok(calls.some(c=>c[0]==='message'&&/stage|disabled/i.test(c[1])));
    }
});

test('actual Node main informational help/version remain local; remote or daemon commands are refused', async()=>{
    const entry=read('electron/headless/server-entry.ts');
    const {parseArgs}=await import('../electron/headless/cli.ts');
    const from=entry.indexOf('async function main()');
    assert.ok(from>=0);
    const main=stripTypeScriptTypes(entry.slice(from));
    async function run(args,env={}) {
        const seen=[];
        let error;
        try {
            await runInNewContext(main,{
                parseArgs,version:'fixture-build-version',
                process:{argv:['node','server',...args],env,exit(code){throw Error('exit '+code)}},
                console:{log:s=>seen.push(['log',s]),error:s=>seen.push(['error',s])},
                serve:()=>{seen.push('serve');throw Error('unexpected serve')},
                runPair:()=>{seen.push('pair');throw Error('unexpected pair')},
                runUpdate:()=>{seen.push('update');throw Error('unexpected update')},
            },{timeout:1000});
        } catch(cause){error=String(cause);}
        return {seen,error};
    }
    const help=await run(['--help'],{ALMA_DAEMON:'1',ALMA_VERSION:'foreign'});
    assert.equal(help.error,undefined);
    assert.equal(help.seen.length,1);
    assert.match(help.seen[0][1],/serving.*disabled/i);
    assert.deepEqual(await run(['--version'],{ALMA_DAEMON:'1',ALMA_VERSION:'foreign'}),
        {seen:[['log','fixture-build-version']],error:undefined});
    for(const args of [['pair'],['update'],['--daemon','serve']]){
        const result=await run(args);
        assert.match(result.error,/exit 2/);
        assert.equal(result.seen.length,1);
        assert.equal(result.seen[0][0],'error');
    }
});
