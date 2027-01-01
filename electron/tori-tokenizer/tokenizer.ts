/** Independent proposed message FTS profile. No existing DB or app hook. */
export const PROFILE = 'tori-cjk-scalar-grams-v1:2d27c7f93b1bbe94af1bb8e0a62128ce8b2320dfea546ceded328f066ba91ebc';
export const MAX_INDEX_BYTES = 1 << 20;
export const MAX_QUERY_BYTES = 4096;
export const MAX_QUERY_TERMS = 128;

const EAST = [[0x3005,0x3005],[0x3007,0x3007],[0x3041,0x3096],[0x309d,0x309f],[0x30a1,0x30fa],[0x30fc,0x30ff],[0x31f0,0x31ff],[0x3400,0x4dbf],[0x4e00,0x9fff],[0xf900,0xfaff],[0xff66,0xff9d],[0x1b000,0x1b16f],[0x20000,0x3347f]] as const;
const HANGUL = [[0x1100,0x11ff],[0x3130,0x318f],[0xa960,0xa97f],[0xac00,0xd7a3],[0xd7b0,0xd7ff],[0xffa0,0xffdc]] as const;
const SUFFIX = [[0x3099,0x309a],[0xfe00,0xfe0f],[0xff9e,0xff9f],[0xe0100,0xe01ef]] as const;
type Range = readonly [number, number];
function within(cp:number,ranges:readonly Range[]):boolean {
    for(const r of ranges)if(cp>=r[0]&&cp<=r[1])return true;
    return false;
}
const family = (cp:number):number => cp<0x1100 ? 0 : within(cp,EAST) ? 1 : within(cp,HANGUL) ? 2 : 0;

function validateBytes(text:string,max:number):void {
    // UTF-16 length is a lower bound on valid UTF-8 size. No allocate/encode
    // of huge input; reject unpaired surrogates and count exact UTF-8 bytes.
    if (text.length>max) throw new Error('tokenizer input exceeds byte limit');
    let bytes=0;
    for(const scalar of text) {
        const cp=scalar.codePointAt(0)!;
        if(cp>=0xd800&&cp<=0xdfff) throw new Error('invalid Unicode scalar input');
        bytes+=cp<=0x7f?1:cp<=0x7ff?2:cp<=0xffff?3:4;
        if(bytes>max) throw new Error('tokenizer input exceeds byte limit');
    }
}

/** Exact scalar profile with separate bounded admission, no truncation. */
export function tokenize(text:string):string {
    validateBytes(text,MAX_INDEX_BYTES);
    return tokenizeValid(text);
}
function tokenizeValid(text:string):string {
    // At most two pending CJK offsets and one plain span. Batch the small
    // emitted strings so a large CJK run does not retain a giant array of
    // individual substrings until the final join.
    const chunks:string[]=[],pieces:string[]=[];
    let prevStart=-1,prevEnd=0,curStart=-1,curEnd=0;
    let runFamily=0,plainStart=-1,plainEnd=0,offset=0,foundCJK=false;
    function flushPieces(){
        if(pieces.length){chunks.push(pieces.join(' '));pieces.length=0;}
    }
    function emit(s:string){
        pieces.push(s);if(pieces.length===512)flushPieces();
    }
    function advance(){
        if(curStart<0)return;
        if(prevStart>=0){
            emit(text.slice(prevStart,prevEnd));
            emit(text.slice(prevStart,curEnd));
        }
        prevStart=curStart;prevEnd=curEnd;curStart=-1;
    }
    function flushRun(){
        advance();if(prevStart>=0)emit(text.slice(prevStart,prevEnd));
        prevStart=-1;runFamily=0;
    }
    function flushPlain(){
        if(plainStart>=0){emit(text.slice(plainStart,plainEnd));plainStart=-1;}
    }
    for(const scalar of text){
        const start=offset;offset+=scalar.length;
        const cp=scalar.codePointAt(0)!;
        const f=family(cp);
        if(f){
            foundCJK=true;flushPlain();
            if(runFamily&&f!==runFamily)flushRun();else advance();
            runFamily=f;curStart=start;curEnd=offset;
        }else if(curStart>=0&&within(cp,SUFFIX)){
            curEnd=offset;
        }else{
            flushRun();if(plainStart<0)plainStart=start;plainEnd=offset;
        }
    }
    if(!foundCJK)return text;
    flushRun();flushPlain();flushPieces();return chunks.join(' ');
}

/** Proposed derived-index input boundary; error must be reported, never skipped. */
export function prepareIndex(text:string):string {
    validateBytes(text,MAX_INDEX_BYTES);
    if(text.includes('\0'))throw new Error('FTS input contains NUL');
    return tokenizeValid(text);
}

// Identical explicit ECMAScript whitespace set as Go, no dynamic properties.
const QUERY_SPACE=/[\u0009-\u000d\u0020\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000\ufeff]+/u;
const quote=(s:string):string=>'"'+s.replaceAll('"','""')+'"';
export type MatchMode='all'|'phrase';
/** Value for a bound FTS MATCH parameter, never SQL. Emitted-term semantics. */
export function literalMatch(query:string,mode:MatchMode):string {
    if(mode!=='all'&&mode!=='phrase')throw new Error('unknown literal FTS query mode');
    validateBytes(query,MAX_QUERY_BYTES);
    if(query.includes('\0'))throw new Error('FTS input contains NUL');
    const text=tokenizeValid(query);
    const terms=text.split(QUERY_SPACE).filter(Boolean);
    if(!terms.length)throw new Error('empty literal FTS query');
    if(terms.length>MAX_QUERY_TERMS)throw new Error('literal FTS query exceeds term limit');
    return mode==='phrase'?quote(text):terms.map(quote).join(' AND ');
}
