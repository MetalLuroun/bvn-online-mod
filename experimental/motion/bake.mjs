// Offline generation for developer-supplied timeline data only.
import assert from 'node:assert/strict'
import {plan} from './plan.mjs'
import {traits,point} from './ink.mjs'
import {nativeCel} from './rig.mjs'
import {Writer,encode} from './pack.mjs'

export const dodge=/瞬步|空前瞬|招1瞬身|闪避|替身|躲避|回避|后撤|闪身/u
export function protect(actor,ref){
 const dash=new Set(),through=new Set(),hits=new Set(),borders=new Set(),spawns=new Set(),entries=new Set()
 const add=(set,n)=>{if(n>=1&&n<=actor.length)set.add(n)}
 for(const [i,[n,k]] of actor.marks.entries())if(dodge.test(k)){
   for(let j=n;j<(actor.marks[i+1]?.[0]||actor.length+1);j++)dash.add(j)
 }
 for(let [key,clip] of Object.entries(ref)){
    const occur=new Set((clip.objects||[]).map(o=>o.at))
    let last='',prev=0
    for(const [i,r] of clip.frames.entries()){
       if(!r.n||r.n>actor.length){prev=0;last='';continue}
       if(dodge.test(key))add(dash,r.n)
       if(r.safe&&r.cross)add(through,r.n)
       if(r.hits?.length)add(hits,r.n)
       const creates=occur.has(i),contact=r.hits?.length?JSON.stringify(r.hits):''
       if(creates)add(spawns,r.n)
       if((i===0||Math.abs(r.n-prev)>1)&&key!=='站立'&&key!=='走')add(entries,r.n)
       // Some actors reset an old hit ID on entering idle. This does not
       // create a hit. A permanent lock on frame 1 would hide the entire
       // child loop even after hundreds of confirmed idle ticks.
       const repeat=r.rehit!=null&&(key!=='站立'&&key!=='走'||contact!=='')
       if(contact!==last||creates||repeat){
          add(borders,r.n)
          if(prev===r.n-1)add(borders,prev)
       }
       last=contact;prev=r.n
    }
 }
 return {dash,through,hits,borders,spawns,entries}
}
// Detect a compact opaque upper silhouette, independent of a particular
// hair colour. Keep old landmarks for the previously tuned drawings.
function learn(a){
 const samples=new Set(),times=new Map(),seen=new Set()
 function pick(rows,depth){
    if(depth>5)return
    for(const row of rows){
       let best=null,max=0
       for(const s of row){
          if(!s[10]||s[9]<.8)continue
          if(s[0]){
             if(!seen.has(s[2])){seen.add(s[2]);pick(a.children[s[2]].rows,depth+1)}
             continue
          }
          let pic=a.images[s[2]]
          if(pic.w>175||pic.h>146||pic.h<20||pic.opaque<205||pic.alpha>pic.opaque*.56)continue
          const score=pic.opaque/(1+Math.abs(pic.h-54)/43+Math.abs(pic.w-42)/55)
          if(score>max){max=score;best=pic}
       }
       if(best)samples.add(best)
    }
 }
 for(const [j,[n,key]] of a.marks.entries())if(/^(站立|走|防御|跳中|落地|起跳|被打)$/.test(key))
    pick(a.rows.slice(n-1,(a.marks[j+1]?.[0]||n+1)-1),0)
 for(const p of samples){
   const colors=new Set()
   for(const k of p.px)if(k>>>24>=248)colors.add(k)
   for(const c of colors)times.set(c,(times.get(c)||0)+1)
 }
 const sizes=Array.from(samples,v=>v.opaque).sort((a,b)=>a-b)
 const mass=sizes[sizes.length>>1]||970
 return pic=>{
   if(samples.has(pic))return true
   if(pic.w>170||pic.h>136||pic.opaque<mass*.42||pic.opaque>mass*2.35)return false
   let votes=0
   for(const k of pic.px)if(k>>>24>=248&&(times.get(k)||0)>=Math.max(2,samples.size*.17))votes++
   return votes>.54*pic.opaque
 }
}
function detect(pic,id,candidate){
 if(pic.tags?.calibrated===id)return pic.tags
 let t=traits(pic,id)
 t.calibrated=id
 if(/^(ichigo|naruto)/.test(id))return t
 const w=pic.hi-pic.lo+1,h=pic.bot-pic.top+1
 const learned=candidate(pic)
 if(w<12||h<18||w>165||h>126||pic.opaque<205||pic.alpha>pic.opaque*(learned?.56:.36)||
    t.weight<.06*w*h||t.weight>9200||(!learned&&(t.mixed||t.area<140))){
   t.hasBody=t.humanoid=t.faceSafe=false
   return t
 }
 t.hasBody=learned||t.hasBody||t.outline>66&&h>26&&w>13&&t.area>250&&t.area/t.weight>.43
 if(learned)t.mixed=false
 if(!t.hasBody)return t
 // Localise the most coherent patch in the upper third. An upright sword,
 // a scarf or a spark is rarely filled across 9 successive rows.
 const px=pic.px,S=pic.w+1,prev=new Uint32Array((pic.h+1)*S)
 for(let y=0;y<pic.h;y++){
   let sum=0
   for(let x=0;x<pic.w;x++){
     sum+=px[y*pic.w+x]>>>24>189?1:0
     prev[(y+1)*S+x+1]=prev[y*S+x+1]+sum
   }
 }
 let best=-1,found
 for(let y=pic.top+4;y<Math.min(pic.bot-4,pic.top+h*.42);y++)for(let x=pic.lo+4;x<=pic.hi-4;x++){
   const i=(y-4)*S+x-4,fill=prev[i+9*S+9]-prev[i+9*S]-prev[i+9]+prev[i]
   const score=fill-(y-pic.top)*.97-Math.abs(x-t.torso.x)*.58
   if(score>best){best=score;found=point(x,y)}
 }
 if(best>=46&&h>=27&&found.y<=t.body.y&&Math.abs(found.x-t.torso.x)<=22){
   t.head=found;t.humanoid=t.faceSafe=true
 }else{t.faceSafe=t.humanoid=false}
 return t
}
function bounds(p){return [p.x0,p.y0,p.x0+p.w,p.y0+p.h]}
function quality(s,p){
 if(!p)return true
 const v=nativeCel(s.pic)
 if(!v||p.mass<v.mass*.9||p.mass>v.mass*1.10||p.w*p.h>42000||p.w>238||p.h>178)return false
 const a=bounds(v),b=bounds(p)
 let max=0
 for(let i=0;i<4;i++)max=Math.max(max,Math.abs(a[i]-b[i]))
 if(max>(s.kind==='track'?6:9))return false
 return s.t.hasBody
}
function make(a,ref,rejects,blocked){
 const masks=protect(a,ref)
 const candidate=learn(a)
 plan(a,{clips:ref,traits:(p,id)=>detect(p,id,candidate)})
 const locked=new Set([...masks.dash,...masks.through,...masks.hits,...masks.borders])
 const stats={rejected:0,noCue:0,locked:locked.size,masked:0,platform:0}
 for(let [k,set]of Object.entries(masks))stats[k]=set.size
 for(const t of a.seqs)for(const f of t.frames){
   // A missing root prevents descent into any nested timeline in this pose.
   const hold=!t.depth&&locked.has(f.n)||dodge.test(f.name)||blocked.has(f.sequence-1)
   if(hold)f.subs=[]
   for(const s of f.leaves){
     if(!s.pics[0]&&!s.pics[1])continue
     if(hold){s.pics=[null,null];stats.masked++;continue}
     if(rejects.has(s.pic.id)){s.pics=[null,null];stats.platform++;continue}
     if(!t.depth&&masks.entries.has(f.n)||t.depth&&f.n===1){s.pics[0]=null;stats.noCue++}
     if(!quality(s,s.pics[0])||!quality(s,s.pics[1])||!s.row[10]||s.row[9]<.15||
        s.row[15]||s.row[16]!=='normal'||Math.abs(s.s.a*s.s.d-s.s.b*s.s.c)>3.5){
        stats.rejected++;s.pics=[null,null];continue
     }
   }
 }
 a.protections=stats
 return a
}

// No manual cel overrides, game data, or capture APIs in the public library.
// Compute coverage from the supplied ARGB planes. Never mutate the caller's
// pixel data or retain it on the input object.
function prepare({w,h,px},id){
 assert(Number.isInteger(w)&&Number.isInteger(h)&&w>0&&h>0&&
        px instanceof Uint32Array&&px.length===w*h,'Invalid ARGB plane')
 let alpha=0,opaque=0,lo=w,hi=-1,top=h,bot=-1
 for(let j=0;j<px.length;j++){
   const a=px[j]>>>24
   if(!a)continue
   if(a<248)alpha++
   else opaque++
   const x=j%w,y=(j/w)|0
   if(a>80){lo=Math.min(lo,x);hi=Math.max(hi,x);top=Math.min(top,y);bot=Math.max(bot,y)}
 }
 return {w,h,px,id,alpha,opaque,lo,hi,top,bot}
}

export function buildAtlas(entries){
 assert(Array.isArray(entries)&&entries.length>0,'Expected at least one form')
 const root=new Writer(), stats=[], ids=new Set()
 root.u32(0x50433632);root.u16(entries.length)
 for(const {actor,clips,rejects=[],blocked=[]} of entries){
   assert(actor.id&&actor.type&&actor.marks.length&&actor.length===actor.rows.length,'Incomplete timeline')
   assert(!ids.has(actor.id),'Duplicate form')
   ids.add(actor.id)
   assert(clips&&Object.values(clips).some(c=>c.frames?.length),'Supply matching action traces')
   const a=make({...actor,images:actor.images.map(prepare)},clips,new Set(rejects),new Set(blocked))
   const {summary,bytes}=encode(a)
   assert(!summary.actions.some(r=>dodge.test(r.name)&&r.changes))
   root.utf(a.type);root.utf(a.id);root.u16(a.length);root.u32(bytes.length);root.add(bytes)
   stats.push({...summary,safety:a.protections})
 }
 return {bytes:root.finish(),stats}
}
