import assert from 'node:assert/strict'
import {global,local,traits,seat,affinity} from './ink.mjs'
import {middle,stable} from './rig.mjs'

function label(a,f){
 let active=''
 for(const [k,name] of a.marks)if(f>=k)active=name
 return active
}
function findNext(item,frame){
 let best=Infinity,who=null
 for(let target of frame.leaves){
    if(!target.row[10]||target.row[9]<.01||!target.t.weight)continue
    const d=affinity(item,target)
    if(d<0||d>=best)continue
    best=d;who=target
 }
 return who
}
function feature(a,seq){
 const seen=new Map()
 for(const e of seq.frames){
   for(let s of e.leaves){
     if(s.t.weight===0||s.row[9]<.01||!s.row[10]||Math.abs(s.s.a*s.s.d-s.s.b*s.s.c)<.015){s.kind='hidden';continue}
     if(s.kind)continue
     const run=[s];let next=null,cut=false
     for(let j=e.n;j<seq.frames.length;j++){
       const to=seq.frames[j]
       if(to.name!==e.name)break
       const q=findNext(run.at(-1),to)
       if(!q||q.kind)break
       if(!stable(s,q)){next=q;break}
       if(!seq.depth&&a.cues.has(to.n)){cut=true;break}
       run.push(q)
     }
     // Only a documented cycle can wrap. Never continue into another move.
     if(!next&&seq.depth===1&&e.n+run.length-1===seq.frames.length&&seq.source.length>1&&seq.source.marks.length===0){
       const q=findNext(s,seq.frames[0])
       if(q&&!stable(s,q))next=q
     }
     if(!seq.depth&&e.name==='走'&&seq.walkEnd&&e.n-1<seq.walkEnd&&e.n+run.length-1>=seq.walkEnd){
       const stop=seq.walkEnd-e.n+1
       run.splice(stop)
       next=findNext(s,seq.frames[seq.walkStart-1])
     }
     let hard=e.name.includes('必杀')||/^(砍|招|跳招|跳砍|摔|击飞|被打|万解|瞬步)/u.test(e.name)
     let ground=/^(站立|走|开场|胜利|防御|砍|招|落地|失败|摔|万解)/u.test(e.name)
     const land=/^(被打|落地|击飞_落)/u.test(e.name)
     const M=run.length
     for(let q of run){q.kind='hold';q.pics=[null,null]}
     if(cut&&M===1)continue
     if(!s.t.hasBody&&!next)continue
     // Long holds keep their weight. The final two ticks ease into the next
     // picture without pre-rolling a whole charge or an unrequested branch.
     let duration=M>4?2:M
     if(!s.t.hasBody&&next&&next.s.im!==s.s.im)continue
     if(next){
       const first=M-duration
       const pos=local(s.s,global(next.s,{x:0,y:0}))
       const key=[s.s.im,next.s.im,duration,Math.round(pos.x*20),Math.round(pos.y*20),
         s.s.a,s.s.b,s.s.c,s.s.d,next.s.a,next.s.b,next.s.c,next.s.d,+ground,+hard,+land].join('/')
       let drawings=seen.get(key)
       if(!drawings){
          drawings=middle(s,next,2*duration,{hard,ground,land,name:e.name})
          seen.set(key,drawings)
       }
       let last=null
       for(let k=0;k<drawings.length;k++){
          const frame=run[first+((k+1)>>1)]
          const sub=(k+1)%2
          const pic=drawings[k]||last
          if(!pic)continue
          frame.pics[sub]=pic;last=pic;frame.kind=s.s.im===next.s.im?'track':'arc'
       }
     }
   }
 }
}
export function plan(a,options={}){
 const clips=options.clips
 const walk=clips?.['走']?.frames
 // The game frequently seeks a label and advances before the first
 // presentation. Preserve that opening drawing, as well as the instant
 // of each hit-box change, even in a sequence of repeated Shapes.
 a.cues=new Set()
 for(let [name,clip] of Object.entries(clips)){
    if(name==='走'||name==='站立')continue
    // A confirmed combo can jump into another label, or enter a move by
    // numeric frame. The live playhead is authoritative in both cases.
    // Preserve the first presentation on re-hit and spawn boundaries too.
    const births=new Set((clip.objects||[]).map(o=>o.at))
    let prev=null
    for(let [tick,frame] of clip.frames.entries()){
       if(!frame.n||frame.n>a.length){prev=null;continue}
       let hit=JSON.stringify(frame.hits||[])
       if(prev!==hit||frame.rehit!=null||births.has(tick))a.cues.add(frame.n)
       prev=hit
    }
 }
 const slots=[a,...a.children].map(source=>({source,depth:-1,frames:[]}))
 function visit(idx,depth,name){
   const seq=slots[idx]
   if(seq.depth>=0)return
   seq.depth=depth
   const rows=seq.source.rows
   for(let j=0;j<rows.length;j++){
     const n=j+1
     const mark=idx?name:label(a,n)
     const e={n,name:mark,leaves:[],subs:[],sequence:idx}
     for(let row of rows[j]){
       if(row[0]){
         visit(row[2]+1,depth+1,mark)
         e.subs.push(row);continue
       }
       const pic=a.images[row[2]],t=(options.traits||traits)(pic,a.id)
       const l={row,pic,t,s:seat(row),pics:[null,null],kind:null}
       e.leaves.push(l)
     }
     seq.frames.push(e)
   }
   if(!idx&&walk?.length){
     const start=a.marks.find(r=>r[1]==='走')?.[0]
     const last=Math.max(...walk.map(r=>r.n))
     if(start&&last>=start&&last<=start+60&&label(a,last)==='走'){seq.walkStart=start;seq.walkEnd=last}
   }
 }
 visit(0,0,'')
 // Some identified attack helpers contain no art. Keep an empty index
 // for their full duration, even though no drawing points to them.
 for(let i=1;i<slots.length;i++)if(slots[i].depth<0){
   assert(slots[i].source.rows.every(row=>!row.length))
   visit(i,1,'')
 }
 for(const seq of slots)if(seq.depth>=0)feature(a,seq)
 a.seqs=slots
 for(let n of a.cues)for(let s of slots[0].frames[n-1].leaves)s.pics[0]=null
 return a
}
