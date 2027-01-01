import {createInterface} from 'node:readline';
import {tokenize,prepareIndex,literalMatch} from '../../electron/tori-tokenizer/tokenizer.ts';
for await(const line of createInterface({input:process.stdin,crlfDelay:Infinity})){
    const {text,operation,mode}=JSON.parse(line);
    if(!['tokenize','index','query'].includes(operation))throw new Error('unknown test operation');
    try{
        const result=operation==='tokenize'?tokenize(text):operation==='index'?prepareIndex(text):literalMatch(text,mode);
        console.log(JSON.stringify({text:result}));
    }catch(e){console.log(JSON.stringify({error:e.message}));}
}
