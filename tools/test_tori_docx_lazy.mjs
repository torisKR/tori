// Pure reviewed DOCX branch fixture only; no app, provider, mammoth package,
// document parsing, file or network execution. Test bytes are inert text.
import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { createHash } from 'node:crypto';
const source = readFileSync(new URL('../electron/server.ts', import.meta.url), 'utf8');
const graph = JSON.parse(readFileSync(new URL('../scripts/tori_stage_node_compile_sources.json', import.meta.url), 'utf8'));
const start = '                // Handle DOCX files\n';
const end = '                // Skip audio file parts';
const i = source.indexOf(start);
const j = source.indexOf(end, i);
assert.ok(i >= 0 && j > i && source.indexOf(start, i + 1) < 0);
const branch = source.slice(i,j).trimEnd();
// Bind the pure executable fixture to this exact reviewed branch. A changed
// source shape fails before evaluating it; the dynamic package import is
// replaced with an injected in-memory loader, never executed as written.
const expected = [
'                // Handle DOCX files',
"                if (isDocx(filePart.mediaType) && dataStr?.startsWith('data:')) {",
'                    const decoded = decodeDataUrl(dataStr);',
'                    if (decoded) {',
'                        const input = { buffer: decoded.data };',
'                        // Loading the optional parser is not a parse failure: a missing',
'                        // runtime dependency must surface instead of hiding the problem.',
"                        const { default: mammoth } = await import('mammoth');",
'                        try {',
'                            const result = await mammoth.extractRawText(input);',
"                            const prefix = filename ? `[File: ${filename}]\\n` : '';",
"                            newContent.push({ type: 'text', text: prefix + result.value } as TextPart);",
'                            continue;',
'                        } catch (e) {',
"                            console.error('Failed to extract text from DOCX:', e);",
'                            // Fall through to keep original part',
'                        }',
'                    }',
'                }',
].join('\n');
function fixture(){
    assert.equal(branch, expected);
    const body = branch.replace("await import('mammoth')", 'await loadParser()').replace(' as TextPart','');
    const AsyncFunction = Object.getPrototypeOf(async function(){}).constructor;
    return new AsyncFunction('parts','isDocx','decodeDataUrl','loadParser','console',
        `const newContent=[]; for (const {filePart,dataStr,filename} of parts) { ${body}\nnewContent.push({type:'fixture-fallback'}); } return newContent;`);
}
const mime = 'application/vnd.openxmlformats-officedocument.wordprocessingml.document';
const input = (mediaType=mime, dataStr='data:fixture,synthetic', filename='fixture.docx') => ({filePart:{mediaType},dataStr,filename});
const fallback = [{type:'fixture-fallback'}];
const isDocx = s=>s===mime;
const inert = Buffer.from('synthetic non-document fixture bytes');
const silent = {error(){throw new Error('unexpected diagnostic');}};

test('exact source retains literal dependency and only DOCX branch imports',()=>{
    assert.ok(!/^import\s+[^\n]*\bfrom\s+['"]mammoth['"]/m.test(source));
    assert.equal(source.split("await import('mammoth')").length-1,1);
    assert.equal(branch, expected);
    const row=graph.files.find(r=>r.path==='electron/server.ts');
    const data=Buffer.from(source);
    assert.equal(row.sha256,createHash('sha256').update(data).digest('hex'));
    assert.equal(row.blob,createHash('sha1').update(`blob ${data.length}\0`).update(data).digest('hex'));
    assert.ok(graph.external_specifiers.includes('mammoth'));
});
test('non-DOCX, non-inline and failed decode never load optional parser',async()=>{
    const run=fixture();let loads=0;
    const out=await run([input('text/plain'),input(mime,'file://fixture'),input()],isDocx,()=>undefined,async()=>{loads++;},silent);
    assert.equal(loads,0);assert.deepEqual(out,[...fallback,...fallback,...fallback]);
});
test('valid DOCX fixture preserves exact buffer and filename prefix',async()=>{
    const run=fixture();let loads=0,parses=0;
    const out=await run([input()],isDocx,()=>({data:inert}),async()=>{loads++;return {default:{extractRawText:async args=>{parses++;assert.equal(args.buffer,inert);return {value:'synthetic text'};}}};},silent);
    assert.equal(loads,1);assert.equal(parses,1);assert.deepEqual(out,[{type:'text',text:'[File: fixture.docx]\nsynthetic text'}]);
});
test('actual parse error retains original branch diagnostic/fallthrough',async()=>{
    const run=fixture();const failure=new Error('fixture parse error');const logs=[];
    const out=await run([input()],isDocx,()=>({data:inert}),async()=>({default:{extractRawText:async()=>{throw failure;}}}),{error(...a){logs.push(a);}});
    assert.deepEqual(out,fallback);assert.deepEqual(logs,[['Failed to extract text from DOCX:',failure]]);
});
test('missing parser import rejects explicitly and never falls through',async()=>{
    const run=fixture();const failure=new Error('fixture unavailable dependency');
    await assert.rejects(run([input()],isDocx,()=>({data:inert}),async()=>{throw failure;},silent),e=>e===failure);
});
