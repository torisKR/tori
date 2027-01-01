import {readFileSync} from 'node:fs';
import {createHash} from 'node:crypto';
import assert from 'node:assert/strict';
import {test} from 'node:test';
import {DatabaseSync} from 'node:sqlite';
import {PROFILE,MAX_INDEX_BYTES,MAX_QUERY_BYTES,MAX_QUERY_TERMS,tokenize,prepareIndex,literalMatch} from '../../electron/tori-tokenizer/tokenizer.ts';

const fixture=JSON.parse(readFileSync(new URL('./vectors.json',import.meta.url),'utf8'));
const spec=readFileSync(new URL('../../docs/tori/tori-cjk-scalar-grams-v1.json',import.meta.url));
test('profile digest',()=>{
    assert.equal(PROFILE,fixture.profile);
    assert.equal(PROFILE,'tori-cjk-scalar-grams-v1:'+createHash('sha256').update(spec).digest('hex'));
});
for(const v of fixture.tokenization)test('golden '+JSON.stringify(v.input),()=>assert.equal(tokenize(v.input),v.expected));

test('bounded input, invalid scalar and query admission',()=>{
    for(const [text,e] of [['\ud800',/invalid Unicode/],['x\0y',/NUL/],['a'.repeat(MAX_INDEX_BYTES+1),/byte limit/],['中'.repeat(Math.floor(MAX_INDEX_BYTES/3)+1),/byte limit/]])assert.throws(()=>prepareIndex(text),e);
    assert.equal(tokenize('x\0y'),'x\0y');
    for(const [text,mode,e] of [
        ['','all',/empty literal/],['\ufeff \t','phrase',/empty literal/],['a','raw',/unknown literal/],['x\0y','all',/NUL/],
        ['a'.repeat(MAX_QUERY_BYTES+1),'all',/byte limit/],['中'.repeat(65),'all',/term limit/],['x '.repeat(MAX_QUERY_TERMS+1),'phrase',/term limit/],['\udc00','all',/invalid Unicode/],
    ])assert.throws(()=>literalMatch(text,mode),e);
    assert.equal(prepareIndex('a'.repeat(MAX_INDEX_BYTES)),'a'.repeat(MAX_INDEX_BYTES));
    for(const text of ['中'.repeat(Math.floor(MAX_INDEX_BYTES/3)),'𠮷'.repeat(MAX_INDEX_BYTES/4),'葛'+'\u{E0100}'.repeat(MAX_INDEX_BYTES/4-2)+'城','한A'.repeat(MAX_INDEX_BYTES/4)]){
        const result=prepareIndex(text);assert.ok(Buffer.byteLength(result)<=4*Buffer.byteLength(text));
    }
});
test('bound literal MATCH query and fixed whitespace',()=>{
    for(const [input,mode,want] of [
        ['foo"bar 東京','all','"foo""bar" AND "東" AND "東京" AND "京"'],
        ['foo"bar 東京','phrase','"foo""bar  東 東京 京"'],
        ['x\u0085y\ufeffz','all','"x\u0085y" AND "z"'],
        ['AND OR NOT*','all','"AND" AND "OR" AND "NOT*"'],
    ])assert.equal(literalMatch(input,mode),want);
});

function dbFixture(){
    const d=new DatabaseSync(':memory:');
    d.exec('CREATE TABLE raw(id TEXT PRIMARY KEY,text TEXT NOT NULL); CREATE VIRTUAL TABLE messages_fts USING fts5(message_id UNINDEXED, thread_id UNINDEXED, content)');
    return d;
}
function insert(d,id,text){
    const prepared=prepareIndex(text);
    d.exec('BEGIN');
    try{
        d.prepare('INSERT INTO raw VALUES (?,?)').run(id,text);
        d.prepare("INSERT INTO messages_fts VALUES (?,'fixture',?)").run(id,prepared);
        d.exec('COMMIT');
    }catch(e){d.exec('ROLLBACK');throw e;}
}
function ids(d,query,mode){
    return d.prepare('SELECT message_id FROM messages_fts WHERE messages_fts MATCH ? ORDER BY message_id').all(literalMatch(query,mode)).map(x=>x.message_id);
}
test('actual built-in Node SQLite FTS5 fixture vectors',async t=>{
    const d=dbFixture();
    try{
        t.diagnostic('actual Node built-in SQLite '+d.prepare('SELECT sqlite_version() AS version').get().version);
        for(const v of fixture.documents)insert(d,v.id,v.text);
        for(const v of fixture.queries)await t.test(v.mode+'/'+v.text,()=>{
            const got=ids(d,v.text,v.mode);
            assert.ok(Array.isArray(v.expected),'fixture missing exact expected result');
            assert.deepEqual(got,v.expected);
        });
    }finally{d.close();}
});
test('same-profile synthetic replace, failed preparation, rollback rebuild and delete',()=>{
    const d=dbFixture();
    try{
        insert(d,'a','東京駅');insert(d,'b','한글 검색');
        const want=(q,...expected)=>assert.deepEqual(ids(d,q,'phrase'),expected);
        want('東京','a');
        assert.throws(()=>prepareIndex('x\0y'),/NUL/);want('東京','a');
        const replacement=prepareIndex('京都工具');
        d.exec('BEGIN');
        d.prepare("UPDATE raw SET text=? WHERE id='a'").run('京都工具');
        d.exec("DELETE FROM messages_fts WHERE message_id='a'");
        d.prepare("INSERT INTO messages_fts VALUES ('a','fixture',?)").run(replacement);
        d.exec('COMMIT');
        want('東京');want('京都','a');want('한글','b');
        assert.equal(d.prepare("SELECT count(*) AS n FROM messages_fts WHERE message_id='a'").get().n,1);
        const prepared=d.prepare('SELECT id,text FROM raw ORDER BY id').all().map(x=>[x.id,prepareIndex(x.text)]);
        for(const fail of [true,false]){
            d.exec('BEGIN; DELETE FROM messages_fts');
            for(const p of prepared){
                d.prepare("INSERT INTO messages_fts VALUES (?,'fixture',?)").run(...p);
                if(fail)break;
            }
            d.exec(fail?'ROLLBACK':'COMMIT');
            want('京都','a');want('한글','b');want('東京');
        }
        d.exec("BEGIN; DELETE FROM messages_fts WHERE message_id='a'; DELETE FROM raw WHERE id='a'; COMMIT");
        want('京都');want('한글','b');
        assert.equal(d.prepare('SELECT count(*) AS n FROM raw').get().n,1);
    }finally{d.close();}
});

test('largest admitted term count parses in actual FTS5',()=>{
    const d=dbFixture();
    try{
        const latin='alpha '.repeat(MAX_QUERY_TERMS).trim(),han='中'.repeat(64);
        insert(d,'a',latin);insert(d,'b',han);
        for(const [text,id] of [[latin,'a'],[han,'b']])for(const mode of ['all','phrase'])assert.deepEqual(ids(d,text,mode),[id]);
    }finally{d.close();}
});
