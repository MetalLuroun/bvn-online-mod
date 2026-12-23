// Native registration and outline landmarks. All palette entries come from the local fighter.
export const clamp=(v,a,b)=>Math.max(a,Math.min(b,v))
export const mix=(a,b,t)=>a+(b-a)*t
export const norm=Math.hypot
export const point=(x=0,y=0)=>({x,y})
export const valid=(value)=>value!==undefined&&Number.isFinite(value)
export const pitch=(a,b)=>norm(a.x-b.x,a.y-b.y)
export function seat(row){
 const [,index,im,x,y,a,b,c,d,,,dx,dy]=row
 return {x:x+a*dx+c*dy,y:y+b*dx+d*dy,a,b,c,d,index,im}
}
export function local(r,p){
 const det=r.a*r.d-r.b*r.c
 const x=p.x-r.x,y=p.y-r.y
 return point((x*r.d-y*r.c)/det,(y*r.a-x*r.b)/det)
}
export function global(r,p){return point(r.x+p.x*r.a+p.y*r.c,r.y+p.x*r.b+p.y*r.d)}
export function rgb(c){return [c>>>16&255,c>>>8&255,c&255]}
export function mark(c){
 if(c>>>24<85)return 0
 const r=c>>>16&255,g=c>>>8&255,b=c&255
 if(Math.max(r,g,b)<50)return 1
 if(r>235&&g>225&&b>214)return 2
 if(Math.max(r,g,b)-Math.min(r,g,b)<24)return 3
 if(r>228&&g>174&&b>97&&b<194)return 4
 if(r>220&&g>202&&b<93)return 5
 if(r>193&&g>91&&g<190&&b<78)return 6
 if(r>102&&g<79&&b<61)return 7
 if(g>140&&b-r>45)return 8
 if(g<120&&b>r+48)return 9
 return 10
}
function centre(xs,defaultPoint){
 if(xs.length==0)return defaultPoint
 let x=0,y=0,n=0
 for(const p of xs){
   let k=p.k||1
   x+=p.x*k;y+=p.y*k;n+=k
 }
 return point(x/n,y/n)
}
function hairGroup(points,r=10){
 if(!points.length)return []
 const buckets=[]
 for(const p of points){
   let best=-1,d2=r*r
   for(let j=0;j<buckets.length;j++){
     let b=buckets[j],d=(b.x-p.x)**2+(b.y-p.y)**2
     if(d<d2){d2=d;best=j}
   }
   if(best<0){buckets.push({x:p.x,y:p.y,pts:[p]});continue}
   const v=buckets[best];v.pts.push(p)
   v.x+=(p.x-v.x)/v.pts.length;v.y+=(p.y-v.y)/v.pts.length
 }
 return buckets.sort((a,b)=>b.pts.length-a.pts.length)
}
function splitExtent(list,p,q,c){
 let a=list.filter(v=>v.y>p&&v.y<=q)
 return centre(a,c)
}
const effectIds=new Set([63,65,67,69,72,74,76,77,78,79,80,82,88,90,92,94,96,98,100,116,117,118,119,179,180,184,
    249,250,251,252,253,254,255,256,257,258,259,260,262,263,265,
    296,298,341,343,344,345,346,347,348,360,368,369,370,371,393,394,395,396,
    445,446,447,448,449,450,451,452,453,454,455,456,457,458,482,483,484,485,486,487,488,489,
    490,491,492,493,494,496,533,534,535,536,544,545])
export function traits(pic,owner){
 if(pic.tags?.owner===owner)return pic.tags
 const {w,h,px}=pic
 const klass=new Uint8Array(w*h),hist=new Uint32Array(11)
 const main=[],hair=[],skin=[],bone=[],sash=[],edge=[]
 const ichi=owner.startsWith('ichigo')
 const fox=owner.startsWith('naruto_ver2')
 const light=owner.startsWith('naruto_kyubi')
 let weight=0,outline=0
 const masks=new Set()
 for(let j=0;j<px.length;j++){
   const k=klass[j]=mark(px[j])
   if(!k)continue
   const x=j%w,y=(j/w)|0
   hist[k]++
   const v=px[j],r=v>>>16&255,g=v>>>8&255,b=v&255
   let warm=ichi?(k===5||k===6):owner==='naruto'? r>=139&&r<173&&g>=56&&g<80&&b<18:k===5
   if(warm)hair.push({x,y,k:k===5?2:1})
   if(k===4)skin.push({x,y})
   if((k===2||k===3)&&ichi&&r>120)edge.push({x,y})
   if(k===1||k===9||k===10||k===4||k===5||k===6||k===7||
      (k===3&&r<140)||fox&&r>55&&g<72||light&&r>=210&&b<170){
     main.push({x,y})
     if(k===1||k===7||k===9||k===3)bone.push({x,y})
     if(ichi?k===10&&(g>b+8):k===9)sash.push({x,y})
   }
   if(k===1||k===9||k===7&&g<18)outline++
   weight++
   if(v>>>24===255)masks.add(v)
 }
 const mid=point((pic.lo+pic.hi)/2,(pic.top+pic.bot)/2)
 const body=centre(main,mid)
 const hgroups=hairGroup(hair,ichi?11:9)
 const crown=hgroups[0]?.pts||[]
 let head=centre(crown,body)
 const humanoid=crown.length>=(ichi?16:10)&&outline>80&&main.length>=180
 const mixed=Boolean(humanoid&&hgroups[1]&&hgroups[1].pts.length>Math.max(crown.length*.42,15)&&pitch(hgroups[0],hgroups[1])>15)
 const tight=pic.hi-pic.lo<130&&pic.bot-pic.top<116
 const hasBody=(owner==='ichigo'||owner==='naruto')?!effectIds.has(pic.id):
    humanoid||tight&&(outline>=120&&main.length>210||fox&&hist[7]+hist[1]>370||
        light&&weight>245&&(hist[6]+hist[4]+hist[10]>150)||owner==='ichigo_hmb'&&pic.id===232||
        owner==='ogihci_old'&&weight>480)
 if(!humanoid)head=splitExtent(main,pic.top-1,mix(pic.top,pic.bot,.36),point(body.x,mix(pic.top,pic.bot,.23)))
 const torso=centre(main.filter(p=>Math.abs(p.x-body.x)<18&&Math.abs(p.y-body.y)<11),body)
 const hip=splitExtent(bone,body.y+4,body.y+12,point(body.x,body.y+7))
 const feet=splitExtent(bone,pic.bot-7,pic.bot,point(body.x,pic.bot))
 const spread=norm(pic.hi-pic.lo,pic.bot-pic.top)
 const blade=ichi&&hist[2]>=18&&humanoid&&!mixed
 const faceSafe=humanoid&&!mixed
 const low=pic.bot,high=pic.top
 const effect=hist[8]>20||hist[2]>230||weight-main.length>Math.max(225,main.length*.45)
 const traits={owner,ichi,fox,light,klass,hist,body,torso,hip,head,feet,mid,mixed,blade,hasBody,humanoid,faceSafe,
   weight,outline,effect,low,high,spread,crown,edge,skin,sash,masks,area:main.length}
 pic.tags=traits;return traits
}
// A different pose on an unrelated layer (a cloud, beam or clone being
// summoned) cannot supply the next key for the current fighter.
export function affinity(A,B){
 let u=A.t,v=B.t
 if(A===B||Math.abs(A.s.a*A.s.d-A.s.b*A.s.c)<.01)return -1
 if(A.row[2]===B.row[2]&&A.row[1]===B.row[1])return 0
 if(u.hasBody!==v.hasBody||u.mixed!==v.mixed)return -1
 if(u.humanoid!==v.humanoid&&!u.light&&!u.fox)return -1
 if(u.weight<25||v.weight<25||u.weight>v.weight*3.6||v.weight>u.weight*3.6)return -1
 if(A.s.a*B.s.a<-.05||A.s.d*B.s.d<-.05)return -1
 const da=norm(A.s.a-B.s.a,A.s.b-B.s.b,A.s.c-B.s.c,A.s.d-B.s.d)
 const d=pitch(global(A.s,u.body),global(B.s,v.body))
 if(!Number.isFinite(d)||da>1||d>52)return -1
 return d+6*Math.abs(Math.log(u.weight/v.weight))+da*15+(A.row[1]===B.row[1]?0:8)
}
export function anchor(f,s,t){
 // Convert a landmark from one registered key into the other's local canvas.
 return local(f,global(s,t))
}
