// Registered pixel in-betweens. Shoulder, crown, foot and wrist have
// separate paths. Select a single ink at each pixel, never cross-fade cels.
import {pitch,clamp,mix,norm,point,global,local,anchor} from './ink.mjs'
const round=Math.round
function limit(x,y,len){
 const k=Math.min(1,len/(Math.sqrt(x*x+y*y)||1))
 return point(x*k,y*k)
}
function vector(a,b,key,cap){
 let q=anchor(a.s,b.s,b.t[key]),p=a.t[key]
 return limit(q.x-p.x,q.y-p.y,cap)
}
const curves=(a,b,t)=>a+(b-a)*t
const cubic=x=>(x=clamp(x,0,1),x*x*(3-2*x))
function rawAt(p,x,y){return x>=0&&x<p.w&&y>=0&&y<p.h?p.px[x+y*p.w]:0}
function rect(pic,x0=0,y0=0){
 return {x0,y0,w:pic.w,h:pic.h,px:pic.px}
}
export function trim(img){
 const {w,h,px}=img
 let l=w,r=-1,t=h,b=-1,mass=0
 for(let i=0;i<px.length;i++)if(px[i]>>>24){
   const x=i%w,y=(i/w)|0
   l=Math.min(l,x);t=Math.min(t,y);r=Math.max(r,x);b=Math.max(b,y)
   mass+=px[i]>>>24
 }
 if(r<l||b<t)return null
 const nw=r-l+1,nh=b-t+1
 if(nw===w&&nh===h)return {...img,mass}
 const out=new Uint32Array(nw*nh)
 for(let y=0;y<nh;y++)out.set(px.subarray((y+t)*w+l,(y+t)*w+l+nw),y*nw)
 return {x0:img.x0+l,y0:img.y0+t,w:nw,h:nh,px:out,mass}
}
export function nativeCel(p){
 return p.cut||(p.cut=trim(rect(p)))
}
export function same(a,b){
 if(!a||!b)return a===b
 if(a.w!==b.w||a.h!==b.h||a.x0!==b.x0||a.y0!==b.y0)return false
 return Buffer.from(a.px.buffer).equals(Buffer.from(b.px.buffer))
}
function pupil(t){
 const v=t.head
 return point(v.x,v.y+(t.ichi?3:5))
}
function foot(t){
 return point(t.feet.x,t.low)
}
// A local search for rigid patches in the gloves, shoes, torso and accessory.
// Body registration supplies the prior. Unstable matches (e.g. a disappearing
// slash) do not feed back into the face, shoulder or step.
function block(a,b,px,py,dx,dy){
 const u=a.pic,v=b.pic,x0=round(px),y0=round(py)
 const field=a.t.klass,other=b.t.klass
 let n=0
 for(let y=y0-3;y<=y0+3;y++)for(let x=x0-3;x<=x0+3;x++)
   if(x>=0&&x<u.w&&y>=0&&y<u.h&&field[y*u.w+x])n++
 if(n<6)return point(dx,dy)
 const xref=round(dx),yref=round(dy)
 const w=u.w,h=u.h,bw=v.w,bh=v.h
 let best=Infinity,bx=xref,by=yref
 const offset=local(b.s,global(a.s,point(0,0))),ox=round(offset.x),oy=round(offset.y)
 for(let sy=yref-4;sy<=yref+4;sy++){
  for(let sx=xref-4;sx<=xref+4;sx++){
   let cost=(Math.abs(sy-dy)+Math.abs(sx-dx))*3
   const ox1=sx+ox,oy1=sy+oy
   for(let ry=-3;ry<=3&&cost<best;ry++){
    let y=ry+y0,yy=y+oy1
    for(let rx=-3;rx<=3;rx++){
     const x=x0+rx,xx=x+ox1
     const ca=x<0||x>=w||y<0||y>=h?0:field[y*w+x]
     const cb=xx<0||xx>=bw||yy<0||yy>=bh?0:other[yy*bw+xx]
     if(ca===cb)continue
     cost+=!ca||!cb?3:ca===1||cb===1?2:1
    }
   }
   if(cost<best){best=cost;bx=sx;by=sy}
  }
 }
 const trust=clamp((59-best)/47,0,.76)
 return point(mix(dx,bx,trust),mix(dy,by,trust))
}
function driver(a,b,span,ctx){
 const u=a.t,v=b.t
 const fixed=ctx.ground&&Math.abs(foot(u).y-anchor(a.s,b.s,foot(v)).y)<4
 const hard=ctx.hard||u.effect||v.effect||u.mixed||v.mixed
 const fast=span<=1
 const cap=hard?(fast?4.6:6.4):fast?7.5:10
 const neck=u.faceSafe&&v.faceSafe?vector(a,b,'head',cap):vector(a,b,'torso',cap*.76)
 let ribs=vector(a,b,'torso',cap*.79),heel=vector(a,b,'feet',cap*.68)
 if(fixed){heel.x*=.25;heel.y=0}
 if(u.faceSafe&&v.faceSafe){
   ribs.x=mix(ribs.x,neck.x,.22);ribs.y=mix(ribs.y,neck.y,.23)
 }
 if(u.mixed||v.mixed){neck.x*=.35;neck.y*=.35;ribs.x*=.37;ribs.y*=.37}
 const reach=clamp((Math.abs(neck.x)+Math.abs(ribs.y))*.18,.38,1.1)
 const h=Math.max(10,u.low-u.high)
 const c=pupil(u)
 const up=u.low-h*.58,down=u.low-h*.20
 const sample=(x,y)=>{
   const s=cubic((y-up)/Math.max(8,down-up))
   let dx=mix(ribs.x,heel.x,s),dy=mix(ribs.y,heel.y,s)
   let alpha=u.faceSafe?1-cubic((y-c.y-3)/14):1-cubic((y-u.high)/Math.max(h*.65,10))
   if(!u.faceSafe)alpha*=.72
   dx=mix(dx,neck.x,alpha);dy=mix(dy,neck.y,alpha)
   if(!u.ichi&&!u.fox&&!u.light&&y>up-2&&y<down-2){
     const side=(x-u.torso.x)/18
     dx+=clamp(side,-1,1)*.36*(1-s)
   }
   return point(dx,dy)
 }
 const canTrack=!hard&&Math.abs(a.s.a-b.s.a)+Math.abs(a.s.b-b.s.b)+Math.abs(a.s.c-b.s.c)+Math.abs(a.s.d-b.s.d)<.09
 const size=5,x0=u.hasBody?a.pic.lo-3:0,y0=a.pic.top-3
 const w=Math.ceil((a.pic.hi-x0+9)/size)+1,hg=Math.ceil((a.pic.bot-y0+9)/size)+1
 const grid=[]
 for(let j=0;j<hg;j++)for(let i=0;i<w;i++){
    const x=x0+i*size,y=y0+j*size
    const base=sample(x,y)
    let dest=base
    if(canTrack&&pitch(c,{x,y})>7)dest=block(a,b,x,y,base.x,base.y)
    if(fixed&&y>=u.low-3){dest.y=0}
    grid.push(dest)
 }
 for(let j=0;j<hg;j++)for(let i=0;i<w;i++){
  const f=grid[i+j*w]
  let k=0,x=0,y=0
  for(let n of [i>0?-1:0,i<w-1?1:0,j>0?-w:0,j<hg-1?w:0]){
    const pt=grid[i+j*w+n];x+=pt.x;y+=pt.y;k++
  }
  f.x=mix(f.x,x/k,.38);f.y=mix(f.y,y/k,.38)
 }
 function field(x,y,into){
  const gx=clamp((x-x0)/size,0,w-1.001),gy=clamp((y-y0)/size,0,hg-1.001)
  const ix=gx|0,iy=gy|0,lo=ix+iy*w,tx=gx-ix,ty=gy-iy
  const a0=grid[lo],a1=grid[lo+1],b0=grid[lo+w],b1=grid[lo+w+1]
  let dx=mix(mix(a0.x,a1.x,tx),mix(b0.x,b1.x,tx),ty)
  let dy=mix(mix(a0.y,a1.y,tx),mix(b0.y,b1.y,tx),ty)
  const ixh=x-c.x,iyh=y-c.y
  if(u.faceSafe){
   // Keep the eye line, band and hair mass on one integer translation.
   const r2=ixh*ixh+iyh*iyh
   if(r2<400){
    const k=cubic((r2-95)/270)
    dx=mix(neck.x,dx,k);dy=mix(neck.y,dy,k)
   }
  }
  if(fixed&&y>u.low-6)dy*=cubic((u.low-y)/6)
  into[0]=dx;into[1]=dy
 }
 return {field,neck,reach,fixed,hard}
}
// Discrete source strokes, nearest ink only. Coordinates are reconstructed
// relative to the native Shape's own registration, never the world position.
function draw(a,drive,t,ctx){
 const u=a.t,p=a.pic,c=pupil(u)
 const margin=12,lo=p.lo-margin,hi=p.hi+margin,top=p.top-margin,bot=p.bot+margin
 const w=hi-lo+1,h=bot-top+1
 const px=new Uint32Array(w*h)
 const {field,reach,fixed}=drive
 const bow=Math.sin(Math.PI*t)*reach
 const temp=[0,0]
 for(let y=top;y<=bot;y++){
   const weight=fixed?cubic((u.low-y)/14):.91
   for(let x=lo;x<=hi;x++){
    let vx=x,vy=y
    for(let it=0;it<2;it++){
      field(vx,vy,temp)
      const lim=clamp((Math.abs(vx-u.body.x)-10)/20,0,1)
      vx=x-temp[0]*t
      vy=y-temp[1]*t+bow*weight*(ctx.land?-.55:.58)+lim*bow*.66
    }
    const sx=round(vx),sy=round(vy)
    if(sx>=0&&sx<p.w&&sy>=0&&sy<p.h)px[(y-top)*w+x-lo]=p.px[sy*p.w+sx]
   }
 }
 return trim({x0:lo,y0:top,w,h,px})
}
function stable(a,b){
 if(!b||!a||a.s.im!==b.s.im||a.s.a*b.s.a<0)return false
 const x=local(a.s,global(b.s,point(0,0))),ang=Math.abs(a.s.a-b.s.a)+Math.abs(a.s.b-b.s.b)+Math.abs(a.s.c-b.s.c)+Math.abs(a.s.d-b.s.d)
 return Math.abs(x.x)+Math.abs(x.y)<.14&&ang<.001
}
export {stable}
function fit(out,source){
 if(!out||!source)return false
 const ratio=out.mass/source.mass
 return ratio>=.84&&ratio<=1.14&&Math.abs(out.w-source.w)<22&&Math.abs(out.h-source.h)<22
}
// A short settling stroke on existing loose outlines. Never change a whole
// pose on a stop, give a held attack a new reach, or loop a frozen impact.
export function settle(a,phase=1,kind='settle'){
 const p=a.pic,u=a.t,c=pupil(u),src=nativeCel(p)
 if(!src||u.weight<20)return null
 const pad=2,w=src.w+pad*2,h=src.h+pad*2
 const x0=src.x0-pad,y0=src.y0-pad,px=new Uint32Array(w*h)
 const amp=phase===1?.76:phase===2?1:phase===3?.68:.84
 const direction=(kind==='down'?1:-1)
 const vertical=u.faceSafe?u.head.y:u.high+(u.low-u.high)*.15
 const base=u.faceSafe?u.head.x:u.body.x
 // Re-draw the interrupted tips of a lock of hair or headband. The first
 // few lines move together. A second, softer motion follows at the hem.
 const left=base-(u.ichi?4:2),bottom=vertical-(u.ichi?2:0)
 for(let y=0;y<h;y++){
  const yy=y+y0
  for(let x=0;x<w;x++){
   const xx=x+x0
   const t=cubic((bottom+3-yy)/5)*cubic((xx-left+11)/7)*cubic((base+10-xx)/6)
   const tail=cubic((base-xx-8)/9)*cubic((yy-vertical+5)/6)*cubic((u.low-yy)/9)
   const veil=(u.ichi||u.fox||u.light)?tail:tail*cubic((vertical+19-yy)/10)
   let sx=xx,sy=yy
   if(u.faceSafe){
     sx+=round(t*amp*(phase===3?-1:1))
     sy+=round(direction*veil*(phase===2?1.12:phase===3?.97:.63))
   }else{
     const high=cubic((u.low-yy)/Math.max(6,(u.low-u.high)*.8))
     const back=cubic((u.body.x-xx)/9)*high
     sx+=round(direction*amp*back)
   }
   px[x+y*w]=rawAt(p,sx,sy)
  }
 }
 const out=trim({x0,y0,w,h,px})
 return fit(out,src)&&!same(src,out)?out:null
}
function shifted(a,b,t){
 const p=nativeCel(a.pic),s=anchor(a.s,b.s,point())
 if(!p||norm(s.x,s.y)>32)return null
 const dx=round(s.x*t),dy=round(s.y*t)
 if(!dx&&!dy)return null
 return {...p,x0:p.x0+dx,y0:p.y0+dy}
}
export function middle(a,b,n,ctx){
 let src=nativeCel(a.pic)
 if(!src)return []
 if(a.row[2]===b.row[2]){
    return Array.from({length:n-1},(_,i)=>shifted(a,b,(i+1)/n))
 }
 if(!a.t.hasBody||!b.t.hasBody||!b.t.weight||a.t.weight<40||a.t.weight>18000||src.w*src.h>64000)return []
 const f=driver(a,b,n/2,ctx)
 const result=[]
 for(let k=1;k<n;k++){
   let img=draw(a,f,k/n,ctx)
   if(!fit(img,src)||same(img,src))img=settle(a,Math.min(k,3))
   if(!img||same(result.at(-1),img))img=null
   result.push(img)
 }
 return result
}
