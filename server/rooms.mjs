import {WebSocketServer,WebSocket} from 'ws'
import {randomBytes,randomInt,createHmac} from 'node:crypto'
const rulesVersion='dvn-02'
const alphabet='ABCDEFGHJKLMNPQRSTUVWXYZ23456789'
const randomCode=()=>Array.from({length:6},()=>alphabet[randomInt(alphabet.length)]).join('')
const safeInt=(x,lo=0,hi=0xffffffff)=>Number.isInteger(x)&&x>=lo&&x<=hi
const send=(p,m)=>{if(p?.ws.readyState===WebSocket.OPEN)p.ws.send(JSON.stringify(m))}
function reject(p,msg){send(p,{t:'error',msg})}
function active(r){return !!(r.players[0]&&r.players[1])}
function overview(r){
 for(const p of r.players)if(p)send(p,{t:'room',code:r.code,seat:p.seat,paired:active(r)})
}
function iceConfig(opts){
 if(!opts.secret)return []
 const username=(Math.floor(Date.now()/1000)+3600)+':'+randomBytes(10).toString('hex')
 const credential=createHmac('sha1',opts.secret).update(username).digest('base64')
 return [{urls:['udp','tcp'].map(p=>'turn:'+opts.domain+':'+opts.port+'?transport='+p),username,credential}]
}
function handle(p,m,rooms,opts){
 if(!m||typeof m!=='object'||Array.isArray(m))return
 if(m.t==='ping'&&safeInt(m.seq))return send(p,{t:'pong',seq:m.seq,now:Date.now()})
 if(!p.room){
  if(m.version!==rulesVersion)return reject(p,'版本不同，请双方使用同一版最新客户端。')
  if(typeof m.build!=='string'||!(/^[a-f0-9]{12}$/.test(m.build)))return reject(p,'请使用完整的联机客户端。')
  if(m.t==='create'){
   if(rooms.size>=32)return reject(p,'房间已满，请稍后重试。')
   let code=randomCode()
   while(rooms.has(code))code=randomCode()
   const room={code,players:[p,null],build:m.build}
   p.seat=0;p.room=room
   rooms.set(code,room);overview(room);return
  }
  if(m.t==='join'){
   const r=typeof m.code==='string'?rooms.get(m.code):null
   if(!r||r.players[1])return reject(p,'找不到空闲房间，请核对房间码。')
   if(r.build!==m.build)return reject(p,'版本不同，请核对双方的原版完整版本号和 Mod 版本。')
   r.players[1]=p;p.room=r;p.seat=1
   p.ready=p.loaded=false
   overview(r)
   for(const x of r.players)send(x,{t:'peer',ice:iceConfig(opts),relay:!!opts.secret})
   return
  }
  return
 }
 const r=p.room,other=r.players[1-p.seat]
 if(m.t==='signal'&&other&&typeof m.value==='object'&&m.value&&++p.signals<128){
  if(m.value.sdp&&typeof m.value.sdp==='string'&&['offer','answer'].includes(m.value.type)){
   if(m.value.type!==(p.seat===0?'offer':'answer'))return
   send(other,{t:'signal',value:{sdp:m.value.sdp,type:m.value.type}})
  }else if(typeof m.value.candidate==='string'&&m.value.candidate.length<1000&&(m.value.sdpMid===null||typeof m.value.sdpMid==='string')&&safeInt(m.value.sdpMLineIndex,0,16)){
   send(other,{t:'signal',value:{candidate:m.value.candidate,sdpMid:m.value.sdpMid,sdpMLineIndex:m.value.sdpMLineIndex}})
  }
  return
 }
}
export function attachRooms(server,opts){
 const rooms=new Map(),ips=new Map()
 const wss=new WebSocketServer({noServer:true,maxPayload:16384,perMessageDeflate:false})
 server.on('upgrade',(req,socket,head)=>{
  const host=opts.domain||req.headers.host
  const addr=socket.remoteAddress
  const prev=ips.get(addr)||{start:0,n:0,live:0}
  if(Date.now()-prev.start>60000){prev.start=Date.now();prev.n=0}
  const local=req.url===opts.prefix+'local-socket'&&req.headers.origin==='null'&&req.headers['sec-websocket-protocol']==='dvn-local-v1'
  if(!local||req.headers.host!==host||wss.clients.size>=72||prev.live>=16||prev.n>=40){
   socket.destroy();return
  }
  prev.n++;ips.set(addr,prev)
  wss.handleUpgrade(req,socket,head,ws=>{
   prev.live++
   ws.on('error',()=>ws.terminate())
   const p={ws,room:null,seat:0,signals:0,alive:true,since:Date.now(),n:0,window:Date.now(),actions:0}
   ws.on('pong',()=>{p.alive=true})
   ws.on('message',(data,binary)=>{
    if(Date.now()-p.window>1000){p.window=Date.now();p.n=0;p.actions=0}
    if(++p.n>225||!binary&&++p.actions>55||ws.bufferedAmount>262144){ws.close(1008,'limit');return}
    try{
     if(binary)return
     handle(p,JSON.parse(data.toString()),rooms,opts)
    }catch{ws.close(1007,'invalid')}
   })
   ws.on('close',()=>{
    prev.live--
    const r=p.room
    if(!r)return
    r.players[p.seat]=null;p.room=null
    const next=r.players[1-p.seat]
    if(!next){rooms.delete(r.code);return}
    if(p.seat===0){
     rooms.delete(r.code);next.room=null
     send(next,{t:'closed',msg:'房主已离开，房间已关闭。'});next.ws.close(1000);return
    }
    next.signals=0
    send(next,{t:'left'});overview(r)
   })
   ws.dvn=p
   send(p,{t:'hello',version:rulesVersion})
  })
 })
 const check=setInterval(()=>{
  const now=Date.now()
  for(const [k,v] of ips)if(!v.live&&now-v.start>60000)ips.delete(k)
  for(const ws of wss.clients){
   const p=ws.dvn
   // Only unseated connections have a deadline. A seated host can wait
   // indefinitely, and both seats stay open while heartbeats succeed.
   if(!p.alive||(!p.room&&now-p.since>30000)){ws.terminate();continue}
   p.alive=false;ws.ping()
  }
 },15000)
 check.unref()
 server.on('close',()=>{clearInterval(check);wss.close()})
 return {rooms,wss}
}
