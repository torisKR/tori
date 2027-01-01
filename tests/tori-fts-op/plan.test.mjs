import assert from 'node:assert/strict';
import {test} from 'node:test';
import {readFileSync} from 'node:fs';
import {DatabaseSync} from 'node:sqlite';
import {VERSION,MAX_ID_BYTES,ERR_UNAVAILABLE,compileReview} from '../../electron/tori-fts/plan.ts';
import {PROFILE} from '../../electron/tori-tokenizer/tokenizer.ts';

const fixture=JSON.parse(readFileSync(new URL('./vectors.json',import.meta.url),'utf8'));
assert.equal(fixture.version,VERSION);assert.equal(fixture.profile,PROFILE);
for(const v of fixture.cases)test(v.name,()=>{
    if(v.error){
        assert.throws(()=>compileReview(v.snapshot,v.request),e=>e.message===v.error);
    }else{
        const p=compileReview(v.snapshot,v.request);
        assert.deepEqual(p,v.expected);
        assert.equal(p.execution_authorized,false);
    }
});
const hypothetical=()=>({owner:'verified-tori',version:VERSION,profile:PROFILE,generation:'complete',
    layout:'contentful-no-map',lease:'db-bound-exclusive',cross_language:'verified'});
const request=(operation,extra={})=>({operation,message_id:'',thread_id:'',text:'',query:'',mode:'',limit:0,...extra});

test('immutable, explicit runtime shape and malformed identifiers',()=>{
    const p=compileReview(hypothetical(),request('replace-message',{message_id:'m',thread_id:'t',text:'東京'}));
    for(const f of [()=>p.execution_authorized=true,()=>p.writes[0].args[0]='other',()=>p.checks[0].statement.args[0]='other'])assert.throws(f,TypeError);
    assert.equal(p.writes[0].args[0],'m');
    const q=compileReview(hypothetical(),request('search-thread',{thread_id:'t',query:'東京',mode:'all',limit:1}));
    assert.throws(()=>q.query.args[0]='arbitrary SQL',TypeError);
    for(const id of ['中'.repeat(Math.floor(MAX_ID_BYTES/3)+1),'\ud800'])
        assert.throws(()=>compileReview(hypothetical(),request('delete-message',{message_id:id,thread_id:'t'})),/invalid scoped/);
    assert.throws(()=>compileReview({...hypothetical(),arbitrary:true},request('delete-thread',{thread_id:'t'})),e=>e.message===ERR_UNAVAILABLE);
    assert.throws(()=>compileReview(hypothetical(),{...request('delete-thread',{thread_id:'t'}),raw_sql:'DELETE'}),/invalid scoped/);
    assert.throws(()=>compileReview(hypothetical(),request('search-thread',{thread_id:'t',query:'x',mode:'all',limit:1.5})),/invalid scoped/);
    // Read-only own snapshot: no getter can change IDs between validation,
    // preconditions and writes; unknown hidden/symbol/prototype state denied.
    const getter=request('replace-message',{message_id:'m',thread_id:'t',text:'東京'});
    let reads=0;
    Object.defineProperty(getter,'message_id',{enumerable:true,get(){return ++reads===1?'safe':'different';}});
    assert.throws(()=>compileReview(hypothetical(),getter),/invalid scoped/);
    assert.equal(reads,0);
    const hidden=request('delete-thread',{thread_id:'t'});
    Object.defineProperty(hidden,'extra',{value:true,enumerable:false});
    assert.throws(()=>compileReview(hypothetical(),hidden),/invalid scoped/);
    const symbol=request('delete-thread',{thread_id:'t'});symbol[Symbol('extra')]=true;
    assert.throws(()=>compileReview(hypothetical(),symbol),/invalid scoped/);
    const inherited=Object.assign(Object.create({extra:true}),request('delete-thread',{thread_id:'t'}));
    assert.throws(()=>compileReview(hypothetical(),inherited),/invalid scoped/);
    const ambiguous=hypothetical();
    Object.defineProperty(ambiguous,'lease',{enumerable:true,get(){throw new Error('must not run');}});
    assert.throws(()=>compileReview(ambiguous,request('delete-thread',{thread_id:'t'})),e=>e.message===ERR_UNAVAILABLE);

});
function data(d,sql){return d.prepare(sql).all().map(r=>({...r}));}
function raw(d){return data(d,'SELECT id,thread_id,message FROM chat_messages ORDER BY id');}
function derived(d){return data(d,'SELECT message_id,thread_id,content FROM messages_fts ORDER BY message_id,thread_id,content');}
function specimen(op,args){const p=compileReview(hypothetical(),request(op,args));assert.equal(p.execution_authorized,false);return p;}
// Test interpreter ONLY. A real adapter must independently bind owner,
// generation, lease, raw content and access scope to THIS transaction.
function fixtureApply(d,p,failAfterFirst=false){
    assert.equal(p.status,'blocked-review-plan');assert.equal(p.execution_authorized,false);assert.equal(p.requires_same_transaction,true);
    d.exec('BEGIN');
    try{
        for(const c of p.checks){
            const v=d.prepare(c.statement.sql).get(...c.statement.args);
            if(Object.values(v)[0]!==c.expect_count)throw new Error('precondition mismatch');
        }
        for(let i=0;i<p.writes.length;i++){
            const w=p.writes[i];d.prepare(w.sql).run(...w.args);
            if(failAfterFirst&&i===0)throw new Error('synthetic forced failure');
        }
        d.exec('COMMIT');
    }catch(e){d.exec('ROLLBACK');throw e;}
}
function fixtureSearch(d,p){
    assert.equal(p.execution_authorized,false);assert.equal(p.writes.length,0);assert.ok(p.query);
    d.exec('BEGIN');
    try{const r=d.prepare(p.query.sql).all(...p.query.args).map(v=>v.message_id);d.exec('COMMIT');return r;}
    catch(e){d.exec('ROLLBACK');throw e;}
}
test('actual Node SQLite synthetic scoped checks, raw preservation and rollback',t=>{
    const d=new DatabaseSync(':memory:');
    try{
        d.exec('CREATE TABLE chat_messages(id TEXT PRIMARY KEY, thread_id TEXT, message TEXT NOT NULL); CREATE VIRTUAL TABLE messages_fts USING fts5(message_id UNINDEXED, thread_id UNINDEXED, content)');
        t.diagnostic('synthetic Node built-in SQLite '+d.prepare('SELECT sqlite_version() AS v').get().v);
        // No identity/profile/complete marker is created, only synthetic rows
        // and hypothetical descriptive snapshots compile inert specimens.
        for(const [message_id,thread_id,text] of [['a','red','東京駅'],['b','blue','東京駅'],['c','red','한글 검색']]){
            d.prepare('INSERT INTO chat_messages VALUES (?,?,?)').run(message_id,thread_id,text);
            fixtureApply(d,specimen('replace-message',{message_id,thread_id,text}));
        }
        const rawBefore=raw(d);let before=derived(d);
        const unchanged=()=>{assert.deepEqual(raw(d),rawBefore);assert.deepEqual(derived(d),before);};
        for(const [op,args] of [
            ['replace-message',{message_id:'a',thread_id:'blue',text:'invalid-scope'}],
            ['replace-message',{message_id:'missing',thread_id:'red',text:'invalid-missing-raw'}],
            ['delete-message',{message_id:'b',thread_id:'red'}],
        ]){assert.throws(()=>fixtureApply(d,specimen(op,args)),/precondition mismatch/);unchanged();}
        assert.throws(()=>fixtureApply(d,specimen('replace-message',{message_id:'a',thread_id:'red',text:'京都'}),true),/synthetic forced failure/);unchanged();
        for(const s of [{},{...hypothetical(),version:'6'},{...hypothetical(),generation:'core-candidate-complete'}]){
            assert.throws(()=>compileReview(s,request('delete-thread',{thread_id:'red'})),e=>e.message===ERR_UNAVAILABLE);unchanged();
        }
        d.exec("INSERT INTO messages_fts VALUES ('a','blue','stale')");before=derived(d);
        assert.throws(()=>fixtureApply(d,specimen('replace-message',{message_id:'a',thread_id:'red',text:'東京駅'})),/precondition mismatch/);unchanged();
        assert.throws(()=>fixtureApply(d,specimen('delete-message',{message_id:'a',thread_id:'red'})),/precondition mismatch/);unchanged();
        d.exec("DELETE FROM messages_fts WHERE message_id='a' AND thread_id='blue'");
        d.exec("INSERT INTO messages_fts VALUES ('orphan','red','東 東京 京'),('b','red','東 東京 京')");
        const want=(thread_id,query,...ids)=>assert.deepEqual(fixtureSearch(d,specimen('search-thread',{thread_id,query,mode:'all',limit:50})),ids);
        want('red','東京','a');want('blue','東京','b');want('red','東京 OR *');
        fixtureApply(d,specimen('replace-message',{message_id:'c',thread_id:'red',text:''}));want('red','한글');
        fixtureApply(d,specimen('delete-message',{message_id:'a',thread_id:'red'}));want('red','東京');
        fixtureApply(d,specimen('delete-thread',{thread_id:'red'}));want('blue','東京','b');
        assert.deepEqual(raw(d),rawBefore);
        const f=derived(d);assert.equal(f.length,1);assert.equal(f[0].message_id,'b');assert.equal(f[0].thread_id,'blue');
        assert.equal(d.prepare("SELECT count(*) AS n FROM sqlite_schema WHERE name IN ('fts_metadata','tori_database_identity')").get().n,0);
    }finally{d.close();}
});

test('actual Node logical ID storage aliases are refused without derived or raw mutation',()=>{
    const cases=[
        ['integer message','123','red',"INSERT INTO messages_fts VALUES (123,'blue','stale')"],
        ['real message','123.0','red',"INSERT INTO messages_fts VALUES (123.0,'blue','stale')"],
        ['blob message','123','red',"INSERT INTO messages_fts VALUES (CAST('123' AS BLOB),'red','stale')"],
        ['blob raw','123','red',"INSERT INTO chat_messages VALUES(CAST('123' AS BLOB),'blue','stale')"],
        ['numeric thread','m','456',"INSERT INTO messages_fts VALUES ('m',456,'stale')"],
    ];
    const typed=d=>[
        ...data(d,"SELECT typeof(id) AS it,hex(id) AS id,typeof(thread_id) AS tt,hex(thread_id) AS tid,hex(message) AS body FROM chat_messages ORDER BY rowid"),
        ...data(d,"SELECT typeof(message_id) AS it,hex(message_id) AS id,typeof(thread_id) AS tt,hex(thread_id) AS tid,hex(content) AS body FROM messages_fts ORDER BY rowid"),
    ];
    const fresh=()=>{const d=new DatabaseSync(':memory:');d.exec('CREATE TABLE chat_messages(id TEXT PRIMARY KEY, thread_id TEXT, message TEXT NOT NULL);CREATE VIRTUAL TABLE messages_fts USING fts5(message_id UNINDEXED,thread_id UNINDEXED,content)');return d;};
    for(const [name,message_id,thread_id,insert] of cases){
        const d=fresh();
        try{
            d.prepare("INSERT INTO chat_messages VALUES(?,?,'raw')").run(message_id,thread_id);d.exec(insert);
            const before=typed(d);
            assert.throws(()=>fixtureApply(d,specimen('replace-message',{message_id,thread_id,text:'fixture'})),/precondition mismatch/,name);
            assert.deepEqual(typed(d),before);
            assert.throws(()=>fixtureApply(d,specimen('delete-message',{message_id,thread_id})),/precondition mismatch/,name);
            assert.deepEqual(typed(d),before);
            if(name==='numeric thread'||name==='blob message'){
                assert.throws(()=>fixtureApply(d,specimen('delete-thread',{thread_id})),/precondition mismatch/,name);
                assert.deepEqual(typed(d),before);
            }
        }finally{d.close();}
    }
    const d=fresh();
    try{
        const message_id='123',thread_id='456';
        d.exec("INSERT INTO chat_messages VALUES('123','456','raw')");
        fixtureApply(d,specimen('replace-message',{message_id,thread_id,text:'fixture'}));
        const find=()=>fixtureSearch(d,specimen('search-thread',{thread_id,query:'fixture',mode:'all',limit:3}));
        assert.deepEqual(find(),[message_id]);
        d.exec("INSERT INTO messages_fts VALUES(123,'456','fixture')");
        assert.deepEqual(find(),[message_id]);
        d.exec("DELETE FROM messages_fts WHERE typeof(message_id)='integer'");
        fixtureApply(d,specimen('delete-message',{message_id,thread_id}));
        assert.deepEqual(find(),[]);assert.equal(raw(d).length,1);
    }finally{d.close();}
});
