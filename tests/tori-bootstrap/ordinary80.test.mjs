import assert from 'node:assert/strict';
import {test} from 'node:test';
import {spawnSync} from 'node:child_process';
import {isAbsolute} from 'node:path';
import {fileURLToPath} from 'node:url';
import {DatabaseSync} from 'node:sqlite';
import {prepareIndex,literalMatch} from '../../electron/tori-tokenizer/tokenizer.ts';

const root=fileURLToPath(new URL('../../server-go/',import.meta.url));
const go=process.env.TORI_TEST_GO;
if(!go||!isAbsolute(go))throw new Error('explicit absolute reviewed Go toolchain required');
// This helper can create ONLY its own temporary synthetic Tori directory;
// no user paths, external provider, lifecycle or application execution.
const run=spawnSync(go,['run','-mod=readonly','-p','2','./internal/torifts/testdata/ordinary_probe.go'],{
    cwd:root,env:{...process.env,GOTOOLCHAIN:'local',GOENV:'off',GOWORK:'off',GOPROXY:'off',GOSUMDB:'off',CGO_ENABLED:'0',GOMAXPROCS:'2'},
    encoding:'utf8',timeout:120000,maxBuffer:2*1024*1024
});
if(run.error||run.status!==0)throw new Error('Go synthetic ordinary bootstrap probe failed: '+String(run.stderr).slice(0,300));
const evidence=JSON.parse(run.stdout);
assert.equal(evidence.result.CandidateInitialized,true);
assert.equal(evidence.result.Committed,true);
assert.equal(evidence.result.ReadyForApp,false);
assert.equal(evidence.result.Reason,'ordinary80-fts-core-candidate');
assert.equal(evidence.result.Blockers.length,4);
const statements=evidence.statements;
assert.ok(Array.isArray(statements)&&statements.length>200&&statements.length<400);
function apply(d,fail=false){
    d.exec('PRAGMA foreign_keys=ON; BEGIN');
    try{
        for(const s of statements){
            assert.equal(typeof s.sql,'string');
            assert.ok(Array.isArray(s.args)&&s.args.every(a=>typeof a==='string'));
            if(s.args.length)d.prepare(s.sql).run(...s.args);
            else d.exec(s.sql); // fixed reviewed Go DDL, including trigger bodies
        }
        if(fail)d.exec('CREATE INDEX forced_failure ON nonexistent_fixture_table(id)');
        d.exec('COMMIT');
    }catch(e){d.exec('ROLLBACK');throw e;}
}
function catalog(d){return d.prepare("SELECT type,name,tbl_name,COALESCE(sql,'') AS sql FROM sqlite_schema ORDER BY type,name").all().map(v=>[v.type,v.name,v.tbl_name,v.sql]);}
test('actual Node SQLite equivalent 80 ordinary + atomic core FTS candidate', t=>{
    const d=new DatabaseSync(':memory:');
    try{
        apply(d);
        const ver=d.prepare('SELECT sqlite_version() AS v').get().v;
        t.diagnostic('Go SQLite '+evidence.sqlite_version+' / Node built-in '+ver);
        assert.equal(ver,evidence.sqlite_version);
        assert.deepEqual(catalog(d),evidence.catalog);
        const count=(type,prefix='')=>catalog(d).filter(x=>x[0]===type&&!x[1].startsWith(prefix||'sqlite_')).length;
        assert.equal(count('table'),88);
        assert.equal(count('index'),132);
        assert.equal(count('trigger'),8);
        for(const name of ['memory_embeddings','messages_fts_map','messages_fts_new','activity_ocr_fts','chat_threads_title_fts','providers_new','mcp_oauth_tokens_new']){
            assert.equal(d.prepare('SELECT count(*) AS n FROM sqlite_schema WHERE name=?').get(name).n,0);
        }
        const m=(table,key)=>d.prepare('SELECT value FROM '+table+' WHERE key=?').get(key).value;
        assert.equal(m('tori_database_identity','product'),'Tori');
        assert.equal(m('tori_database_identity','memory_state'),'vector-required-unavailable');
        assert.equal(m('fts_metadata','version'),'7');
        assert.equal(m('fts_metadata','tori_message_fts_generation'),'ordinary80-fts-core-candidate');
        assert.equal(m('fts_metadata','tori_message_tokenizer_profile'),'tori-cjk-scalar-grams-v1:2d27c7f93b1bbe94af1bb8e0a62128ce8b2320dfea546ceded328f066ba91ebc');
        for(const [kind,name] of catalog(d)){
            if(kind!=='table'||name.startsWith('messages_fts')||name==='tori_database_identity'||name==='fts_metadata')continue;
            assert.match(name,/^[a-z][a-z0-9_]*$/);
            assert.equal(d.prepare('SELECT count(*) AS n FROM "'+name+'"').get().n,0);
        }
        assert.equal(d.prepare('SELECT count(*) AS n FROM messages_fts').get().n,0);
        assert.equal(d.prepare('PRAGMA foreign_key_check').all().length,0);
        assert.equal(Object.values(d.prepare('PRAGMA integrity_check(1)').get())[0],'ok');
        // Constraint proof in current actual schema; original synthetic data,
        // no migration, profile marker remains deliberately incomplete.
        assert.throws(()=>d.exec("INSERT INTO chat_messages(id,thread_id,message,timestamp,created_at,updated_at) VALUES ('m','missing','{}','','','')"));
        d.exec("INSERT INTO chat_threads(id,title,created_at,updated_at) VALUES ('t','synthetic','',''); INSERT INTO chat_messages(id,thread_id,message,timestamp,created_at,updated_at) VALUES ('m','t','{}','','','')");
        assert.equal(d.prepare('SELECT count(*) AS n FROM chat_messages').get().n,1);
        d.exec("DELETE FROM chat_threads WHERE id='t'");
        assert.equal(d.prepare('SELECT count(*) AS n FROM chat_messages').get().n,0);
    }finally{d.close();}
});
test('actual Node SQLite failed final statement rolls back all ordinary/core markers',()=>{
    const d=new DatabaseSync(':memory:');
    try{assert.throws(()=>apply(d,true));assert.deepEqual(catalog(d),[]);}
    finally{d.close();}
});

// Same literal/profile shape on the actual full ordinary schema, test-only.
// This does not turn the review marker into a production FTS authorization.
test('actual Node full-schema scoped raw/index query and rollback fixture',()=>{
    const d=new DatabaseSync(':memory:');
    try{
        apply(d);
        for(const [id,thread,text] of [['a','red','東京駅'],['b','blue','東京駅']]){
            d.prepare("INSERT INTO chat_threads(id,title,created_at,updated_at) VALUES (?,'fixture','','')").run(thread);
            d.prepare("INSERT INTO chat_messages(id,thread_id,message,timestamp,created_at,updated_at) VALUES (?,?,?,'','','')").run(id,thread,text);
            d.prepare("INSERT INTO messages_fts VALUES (?,?,?)").run(id,thread,prepareIndex(text));
        }
        const q=literalMatch('東京','all');
        const scoped=thread=>d.prepare('SELECT messages_fts.message_id FROM messages_fts JOIN chat_messages m ON m.id=messages_fts.message_id AND m.thread_id=messages_fts.thread_id WHERE messages_fts MATCH ? AND messages_fts.thread_id=?').all(q,thread).map(r=>r.message_id);
        assert.deepEqual(scoped('red'),['a']);
        d.exec("BEGIN; DELETE FROM messages_fts WHERE message_id='a' AND thread_id='red'");
        assert.throws(()=>d.exec('INSERT INTO nonexistent_fixture VALUES (1)'));d.exec('ROLLBACK');
        assert.deepEqual(scoped('red'),['a']);
        d.exec("BEGIN; DELETE FROM messages_fts WHERE thread_id='red'; DELETE FROM chat_threads WHERE id='red'; COMMIT");
        assert.deepEqual(scoped('red'),[]);assert.deepEqual(scoped('blue'),['b']);
        assert.equal(d.prepare("SELECT value FROM fts_metadata WHERE key='tori_message_fts_generation'").get().value,'ordinary80-fts-core-candidate');
    }finally{d.close();}
});
