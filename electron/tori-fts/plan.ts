/** Scoped inert FTS review plans. Not a DB adapter, lease or runtime permit. */
import {PROFILE,prepareIndex,literalMatch,type MatchMode} from '../tori-tokenizer/tokenizer.ts';
export const VERSION='7';
export const MAX_ID_BYTES=1024;
export const MAX_SEARCH_LIMIT=50;
export const ERR_UNAVAILABLE='Tori message FTS unavailable: verified independent generation required; no automatic reindex or fallback';
export const ERR_INVALID_REQUEST='invalid scoped FTS operation request';
export const ERR_UNSUPPORTED='FTS operation unsupported in review contract';

// Descriptive and untrusted; these strings never grant execution authority.
export type Snapshot=Readonly<{
    owner:string;version:string;profile:string;generation:string;layout:string;lease:string;cross_language:string;
}>;
export type Request=Readonly<{
    operation:string;message_id:string;thread_id:string;text:string;query:string;mode:string;limit:number;
}>;
export type Statement=Readonly<{sql:string;args:readonly (string|number)[]}>;
export type Check=Readonly<{statement:Statement;expect_count:number}>;
export type Plan=Readonly<{
    operation:string;status:'blocked-review-plan';execution_authorized:false;requires_same_transaction:true;
    checks:readonly Check[];writes:readonly Statement[];query:Statement|null;
}>;
const snapshotFields=['owner','version','profile','generation','layout','lease','cross_language'] as const;
const requestFields=['operation','message_id','thread_id','text','query','mode','limit'] as const;
// Capture own data descriptors exactly once, reject getters, symbols,
// non-enumerable/extra/inherited properties. Otherwise a changing accessor
// could make a checked ID differ from the bound write ID. A hostile JS
// Proxy may still run its own traps; this is not a process sandbox.
// The fresh plain snapshot prevents later property re-reads in compilation.
function dataSnapshot(v:unknown,keys:readonly string[]):Record<string,unknown>|undefined{
    try{
        if(typeof v!=='object'||v===null||Array.isArray(v))return undefined;
        const proto=Object.getPrototypeOf(v);
        if(proto!==Object.prototype&&proto!==null)return undefined;
        const descriptors=Object.getOwnPropertyDescriptors(v);
        const actual=Reflect.ownKeys(descriptors);
        if(actual.length!==keys.length||actual.some(k=>typeof k!=='string'||!keys.includes(k)))return undefined;
        const out:Record<string,unknown>=Object.create(null);
        for(const k of keys){
            const d=Object.getOwnPropertyDescriptor(descriptors,k)?.value as PropertyDescriptor|undefined;
            if(!d||!d.enumerable||!Object.prototype.hasOwnProperty.call(d,'value'))return undefined;
            out[k]=d.value;
        }
        return Object.freeze(out);
    }catch{return undefined;}
}
function reviewable(s:Record<string,unknown>|undefined):boolean{
    return s!==undefined&&s.owner==='verified-tori'&&s.version===VERSION&&
        s.profile===PROFILE&&s.generation==='complete'&&s.layout==='contentful-no-map'&&
        s.lease==='db-bound-exclusive'&&s.cross_language==='verified';
}
function validID(s:string):boolean{
    if(!s||s.length>MAX_ID_BYTES||s.includes('\0'))return false;
    let bytes=0;
    for(const scalar of s){
        const cp=scalar.codePointAt(0)!;
        if(cp>=0xd800&&cp<=0xdfff)return false;
        bytes+=cp<=0x7f?1:cp<=0x7ff?2:cp<=0xffff?3:4;
        if(bytes>MAX_ID_BYTES)return false;
    }
    return true;
}
function stmt(sql:string,...args:(string|number)[]):Statement{return Object.freeze({sql,args:Object.freeze(args)});}
function count(sql:string,expect_count:number,...args:(string|number)[]):Check{
    return Object.freeze({statement:stmt(sql,...args),expect_count});
}
function plan(operation:string,checks:Check[]=[],writes:Statement[]=[],query:Statement|null=null):Plan{
    return Object.freeze({operation,status:'blocked-review-plan',execution_authorized:false,requires_same_transaction:true,
        checks:Object.freeze(checks),writes:Object.freeze(writes),query});
}
// Match the raw TEXT primary key and exact BLOB byte alias (both
// indexable). FTS5 UNINDEXED has no affinity; CAST checks only the requested
// logical candidate scope in an existing FTS scan, then rejects non-TEXT
// storage. A global typed-ID/uniqueness invariant remains mandatory before
// any complete generation; no whole-table raw CAST or repair is authorized.
const WRONG_THREAD_FTS="SELECT count(*) FROM messages_fts WHERE CAST(thread_id AS TEXT) = ? AND (typeof(message_id) != 'text' OR typeof(thread_id) != 'text')";
const SAME_RAW="SELECT count(*) FROM chat_messages WHERE id = ? AND thread_id = ? AND typeof(id) = 'text' AND typeof(thread_id) = 'text'";
const WRONG_RAW="SELECT count(*) FROM chat_messages WHERE (id = ? OR id = CAST(? AS BLOB)) AND (thread_id IS NOT ? OR typeof(id) != 'text' OR typeof(thread_id) != 'text')";
const WRONG_FTS="SELECT count(*) FROM messages_fts WHERE CAST(message_id AS TEXT) = ? AND (thread_id IS NOT ? OR typeof(message_id) != 'text' OR typeof(thread_id) != 'text')";
const DELETE_ONE="DELETE FROM messages_fts WHERE message_id = ? AND thread_id = ?";
const INSERT_ONE="INSERT INTO messages_fts(message_id, thread_id, content) VALUES (?, ?, ?)";
const DELETE_THREAD="DELETE FROM messages_fts WHERE thread_id = ?";
const SEARCH_SCOPED="SELECT messages_fts.message_id FROM messages_fts JOIN chat_messages m ON m.id = messages_fts.message_id AND m.thread_id = messages_fts.thread_id WHERE messages_fts MATCH ? AND messages_fts.thread_id = ? AND typeof(messages_fts.message_id) = 'text' AND typeof(messages_fts.thread_id) = 'text' AND typeof(m.id) = 'text' AND typeof(m.thread_id) = 'text' ORDER BY messages_fts.rank, messages_fts.message_id LIMIT ?";

export function compileReview(snapshot:Snapshot,request:Request):Plan{
    if(!reviewable(dataSnapshot(snapshot,snapshotFields)))throw new Error(ERR_UNAVAILABLE);
    const data=dataSnapshot(request,requestFields);
    if(!data||!requestFields.slice(0,6).every(k=>typeof data[k]==='string')||
        typeof data.limit!=='number'||!Number.isSafeInteger(data.limit))throw new Error(ERR_INVALID_REQUEST);
    const r=data as Request;
    switch(r.operation){
        case 'replace-message':{
            if(!validID(r.message_id)||!validID(r.thread_id)||r.query!==''||r.mode!==''||r.limit!==0)throw new Error(ERR_INVALID_REQUEST);
            const tok=prepareIndex(r.text);
            const writes=[stmt(DELETE_ONE,r.message_id,r.thread_id)];
            if(r.text!=='')writes.push(stmt(INSERT_ONE,r.message_id,r.thread_id,tok));
            return plan(r.operation,[count(SAME_RAW,1,r.message_id,r.thread_id),count(WRONG_RAW,0,r.message_id,r.message_id,r.thread_id),count(WRONG_FTS,0,r.message_id,r.thread_id)],writes);
        }
        case 'delete-message':
            if(!validID(r.message_id)||!validID(r.thread_id)||r.text!==''||r.query!==''||r.mode!==''||r.limit!==0)throw new Error(ERR_INVALID_REQUEST);
            return plan(r.operation,[count(WRONG_RAW,0,r.message_id,r.message_id,r.thread_id),count(WRONG_FTS,0,r.message_id,r.thread_id)],[stmt(DELETE_ONE,r.message_id,r.thread_id)]);
        case 'delete-thread':
            if(r.message_id!==''||!validID(r.thread_id)||r.text!==''||r.query!==''||r.mode!==''||r.limit!==0)throw new Error(ERR_INVALID_REQUEST);
            return plan(r.operation,[count(WRONG_THREAD_FTS,0,r.thread_id)],[stmt(DELETE_THREAD,r.thread_id)]);
        case 'search-thread':
            if(r.message_id!==''||!validID(r.thread_id)||r.text!==''||r.limit<1||r.limit>MAX_SEARCH_LIMIT)throw new Error(ERR_INVALID_REQUEST);
            return plan(r.operation,[],[],stmt(SEARCH_SCOPED,literalMatch(r.query,r.mode as MatchMode),r.thread_id,r.limit));
        default:throw new Error(ERR_UNSUPPORTED);
    }
}
