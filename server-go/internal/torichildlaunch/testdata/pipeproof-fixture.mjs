// Synthetic handoff fixture ONLY: no application, provider, DB or external
// network. fd 3 is the Go parent's prebound loopback listening socket.
// stdin is one private parent-init frame followed only by watchdog EOF.
import { createHmac, createHash } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { createServer } from 'node:http';

const MAX=512;
const approvedNodeDigest='33a44002e9325102d5c6b62ded489d780fa5de598991538bc3c83187718ce48f';
const syntheticCommit='a'.repeat(40);
const sha=b=>createHash('sha256').update(b).digest('hex');
const ownScriptDigest=sha(readFileSync(new URL(import.meta.url)));
const expectedStage=sha('TORI_SYNTHETIC_STAGE_V1\n'+approvedNodeDigest+'\n'+ownScriptDigest+'\n');
let chunks=Buffer.alloc(0), initialized=false, key, launch, binding, usedProbe=false, server;
const fail=()=>{key?.fill(0);process.exit(2);};
const hex=(s,n)=>typeof s==='string'&&s.length===n&&/^[0-9a-f]+$/.test(s)&&!/^0+$/.test(s);
const decimal=(s,max)=>/^[1-9][0-9]*$/.test(s)&&Number.isSafeInteger(Number(s))&&Number(s)<=max;
function proof(purpose,nonce,marker){
    const message=['TORI_PIPE_PROOF_V1',purpose,...binding,launch,nonce,''].join('\n');
    const mac=createHmac('sha256',key).update(message,'utf8').digest('hex');
    return marker+' '+binding[5]+' '+binding[6]+' '+mac+'\n';
}
function begin(frame){
    if(initialized||frame.length>MAX)return fail();
    const body=frame.toString('ascii');
    if(!frame.equals(Buffer.from(body,'ascii')))return fail();
    const f=body.split('\n');
    if(f.length!==11||f[10]!==''||f[0]!=='TORI_PIPE_INIT_V1'||!hex(f[1],64)||!hex(f[2],64))return fail();
    binding=f.slice(3,10);
    const [commit,stage,target,version,parent,child,port]=binding;
    if(commit!==syntheticCommit||stage!==expectedStage||target!=='linux-x64'||version!=='0.1.0-dev'||
       !decimal(parent,2147483647)||!decimal(child,2147483647)||!decimal(port,65535)||
       Number(parent)!==process.ppid||Number(child)!==process.pid||parent===child)return fail();
    key=Buffer.from(f[1],'hex');
    launch=f[2];
    chunks.fill(0);
    chunks=Buffer.alloc(0);
    initialized=true;
    server=createServer({maxHeaderSize:4096,requestTimeout:1000,headersTimeout:1000,keepAliveTimeout:100},(req,res)=>{
        const pairs=req.rawHeaders;
        const nonces=[];
        for(let i=0;i<pairs.length;i+=2)if(pairs[i].toLowerCase()==='x-tori-handoff-nonce')nonces.push(pairs[i+1]);
        const nonce=nonces[0];
        if(req.method!=='GET'||req.url!=='/proof'||nonces.length!==1||!hex(nonce,64)||nonce===launch||
           ['authorization','proxy-authorization','cookie','content-length','transfer-encoding','trailer'].some(h=>req.headers[h]!==undefined)){
            res.writeHead(400,{'Connection':'close'});res.end();return;
        }
        if(usedProbe){res.writeHead(409,{'Connection':'close'});res.end();return;}
        usedProbe=true;
        const body=proof('probe',nonce,'TORI_PIPE_PROBE_V1');
        key.fill(0);
        res.writeHead(200,{'Content-Type':'text/plain','Content-Length':Buffer.byteLength(body),'Connection':'close'});
        res.end(body);
    });
    server.maxHeadersCount=32;
    server.maxRequestsPerSocket=1;
    server.on('error',fail);
    // No free-port discovery, no bind by pathname or ambient environment.
    server.listen({fd:3,exclusive:true},()=>{
        const a=server.address();
        if(!a||a.address!=='127.0.0.1'||a.family!=='IPv4'||a.port!==Number(port))return fail();
        process.stdout.write(proof('ready','-','TORI_PIPE_READY_V1'));
    });
}
process.stdin.on('data',chunk=>{
    if(initialized||chunks.length+chunk.length>MAX)return fail();
    chunks=Buffer.concat([chunks,chunk]);
    let lines=0;for(const b of chunks)if(b===10)lines++;
    if(lines>10)return fail();
    if(lines===10){if(chunks[chunks.length-1]!==10)return fail();begin(chunks);}
});
process.stdin.on('error',fail);
process.stdin.on('end',()=>{key?.fill(0);chunks.fill(0);process.exit(initialized?0:2);});
process.stdin.resume();
