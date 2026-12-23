// Encode developer-provided local pixel data into PC62. No filesystem or network I/O.
import {deflateSync,inflateSync} from 'node:zlib'
import {createHash} from 'node:crypto'
import assert from 'node:assert/strict'
import {same,nativeCel} from './rig.mjs'
const offset=(n)=>Math.max(-32767,Math.min(32767,Math.round(n*8)))
const digest=b=>createHash('sha256').update(b).digest('hex')
export class Writer{
 constructor(){this.list=[];this.size=0}
 add(b){this.list.push(b);this.size+=b.length;return b}
 u8(n){const v=Buffer.alloc(1);v.writeUInt8(n);this.add(v)}
 u16(n){const v=Buffer.alloc(2);v.writeUInt16BE(n);this.add(v)}
 i16(n){const v=Buffer.alloc(2);v.writeInt16BE(n);this.add(v)}
 u32(n){const v=Buffer.alloc(4);v.writeUInt32BE(n);this.add(v)}
 utf(s){const b=Buffer.from(s);this.u16(b.length);this.add(b)}
 finish(){return Buffer.concat(this.list)}
}
export function pixels(pic){
 const buf=Buffer.alloc(pic.w*pic.h*4)
 for(let k=0;k<pic.px.length;k++)buf.writeUInt32BE(pic.px[k],4*k)
 return buf
}
export function encode(a){
 const index=new Map(),cels=[],memo=new Map()
 const register=(v,s)=>{
   if(!v||same(nativeCel(s.pic),v))return 0
   if(memo.has(v))return memo.get(v)
   assert(v.w>0&&v.h>0&&v.w<2048&&v.h<2048&&v.mass>0)
   const pack=pixels(v)
   // A detached pixel cannot come from another character or a guessed colour.
   if(!s.pic.ink)s.pic.ink=new Set(s.pic.px)
   for(const q of v.px)assert(q===0||s.pic.ink.has(q),'foreign ink '+s.pic.id+' '+s.kind)
   const fingerprint=[v.x0,v.y0,v.w,v.h,digest(pack)].join('/')
   if(!index.has(fingerprint)){
      const data=deflateSync(pack,{level:6})
      assert(inflateSync(data).equals(pack))
      cels.push({x:v.x0,y:v.y0,w:v.w,h:v.h,data})
      index.set(fingerprint,cels.length)
   }
   const code=index.get(fingerprint);memo.set(v,code);return code
 }
 const stock=Array.from(a.marks,([start,name],i)=>({name,start,end:(a.marks[i+1]?.[0]||a.length+1)-1,visual:0,replaced:0,extra:0,changes:0,holds:0,kinds:{}}))
 const b=new Writer(),layers=a.seqs
 // Do not inspect a live effect (for example a randomly placed RotaStorm)
 // if its entire branch uses stock graphics.
 const used=new Map()
 function draws(id){
    if(used.has(id))return used.get(id)
    const value=layers[id].frames.some(fr=>fr.leaves.some(e=>e.pics.some(pic=>pic&&!same(pic,nativeCel(e.pic))))||
       fr.subs.some(c=>draws(c[2]+1)))
    used.set(id,value);return value
 }
 const summary={id:a.id,name:a.name,type:a.type,main:a.length,labels:stock.length,children:0,secondaryFrames:0,
     keys:0,subposes:0,trueExtra:0,secondaries:0,tracked:0,doubles:0,slots:0}
 b.u16(layers.length)
 const directories=[]
 for(const t of layers){
    b.utf(t.source.type)
    b.u16(t.frames.length)
    directories.push(b.add(Buffer.alloc(t.frames.length*4)))
    if(t.depth>0){summary.children++;summary.secondaryFrames+=t.frames.length}
 }
 for(let i=0;i<layers.length;i++){
   const t=layers[i]
   for(const fr of t.frames){
     const changes=[]
     for(const entry of fr.leaves){
       const [u,v]=entry.pics
       const codes=[register(u,entry),register(v,entry)]
       entry.codes=codes
       if(!codes[0]&&!codes[1])continue
       if(codes[0])summary.keys++
       if(codes[1])summary.subposes++
       if(codes[0]!==codes[1])summary.trueExtra++
       if(entry.kind==='secondary')summary.secondaries++
       if(entry.kind==='track')summary.tracked++
       if(codes[0]===codes[1])summary.doubles++
       changes.push(entry)
     }
     const children=fr.subs.filter(c=>draws(c[2]+1))
     const count=children.length+changes.length
     if(count===0)continue
     summary.slots++
     directories[i].writeUInt32BE(b.size,(fr.n-1)*4)
     b.u8(count)
     for(const c of children){
        b.u8(c[1]);b.u16(32768+c[2]+1)
        b.i16(offset(c[3]));b.i16(offset(c[4]))
     }
     for(const e of changes){
        b.u8(e.row[1]);b.u16(e.codes[0]);b.u16(e.codes[1])
        b.u16(e.pic.w);b.u16(e.pic.h)
        b.i16(offset(e.s.x));b.i16(offset(e.s.y))
     }
   }
 }
 // Index every label through the actual child references, even when a
 // jump and fall reuse the same child clip.
 for(const stat of stock){
   const visited=new Set()
   const traverse=fr=>{
     let visible=false,shown=false,extra=false,changed=false
     for(let e of fr.leaves){
       if(!e.row[10]||!e.row[9]||!e.t.weight)continue
       visible=true
       if(e.codes[0]||e.codes[1]){
         stat.kinds[e.kind]=(stat.kinds[e.kind]||0)+1
         shown=true
       }
       if(e.codes[1])extra=true
       if(e.codes[1]!==e.codes[0])changed=true
     }
     for(const p of fr.subs){
       if(!p[10]||!p[9]||visited.has(p[2]))continue
       visited.add(p[2])
       for(const child of layers[p[2]+1].frames)traverse(child)
     }
     if(visible)stat.visual++
     if(shown)stat.replaced++
     if(extra)stat.extra++
     if(changed)stat.changes++
     if(visible&&!shown)stat.holds++
   }
   for(let n=stat.start;n<=stat.end;n++)traverse(layers[0].frames[n-1])
 }
 const out=new Writer()
 out.u32(b.size);out.add(b.finish());out.u16(cels.length)
 const dir=out.add(Buffer.alloc(cels.length*16))
 cels.forEach((v,i)=>{
    const o=i*16
    dir.writeInt16BE(v.x,o);dir.writeInt16BE(v.y,o+2)
    dir.writeUInt16BE(v.w,o+4);dir.writeUInt16BE(v.h,o+6)
    dir.writeUInt32BE(out.size,o+8);dir.writeUInt32BE(v.data.length,o+12)
    out.add(v.data)
 })
 assert(cels.length<32767)
 Object.assign(summary,{unique:cels.length,bytes:out.size,covered:stock.filter(v=>v.changes>0).length,
                         noArt:stock.filter(v=>!v.visual).length,actions:stock})
 return {summary,bytes:out.finish()}
}
