import test from 'node:test'
import assert from 'node:assert/strict'
import {createServer} from 'node:http'
import {once,on} from 'node:events'
import {randomBytes} from 'node:crypto'
import {WebSocket} from 'ws'
import {attachRooms} from './rooms.mjs'

test('invite, version rejection, TURN credentials, preference exchange, offer and teardown', {timeout:5000},async t=>{
 let clock=Date.now()
 t.mock.method(Date,'now',()=>clock)
 t.mock.timers.enable({apis:['setInterval']})
 const server=createServer()
 const {wss}=attachRooms(server,{prefix:'/test/',secret:randomBytes(32),port:3478})
 server.listen(0,'127.0.0.1')
 await once(server,'listening')
 t.after(()=>{for(const ws of wss.clients)ws.terminate();server.close()})
 async function connect(){
  const ws=new WebSocket('ws://127.0.0.1:'+server.address().port+'/test/local-socket','dvn-local-v1',{origin:'null'})
  const events=on(ws,'message')
  const read=async()=>JSON.parse((await events.next()).value[0])
  const {version}=await read()
  return {ws,read,send:m=>ws.send(JSON.stringify({version,build:'000000000004',...m}))}
 }
 async function heartbeatAfterDay(){
  clock+=86400000
  const clients=[...wss.clients]
  const replies=clients.map(ws=>once(ws,'pong'))
  t.mock.timers.tick(15000)
  for(const ws of clients)assert.equal(ws.readyState,WebSocket.OPEN,'a responsive room must not expire')
  await Promise.all(replies)
 }
 const a=await connect()
 a.send({t:'create'})
 const {code}=await a.read()
 assert.match(code,/^[A-HJ-NP-Z2-9]{6}$/)
 await heartbeatAfterDay()
 const b=await connect()
 b.send({t:'join',code,build:'000000000003'})
 const rejected=await b.read()
 assert.equal(rejected.t,'error')
 assert.match(rejected.msg,/版本不同.*原版.*Mod/)
 b.send({t:'join',code})
 for(const side of [a,b]){
  assert.equal((await side.read()).paired,true)
  const peer=await side.read()
  assert.equal(peer.relay,true)
  assert.ok(peer.ice[0].credential)
  assert.equal(Number(peer.ice[0].username.split(':')[0]),Math.floor(clock/1000)+3600)
 }
 await heartbeatAfterDay()
 for(const [from,to,type,choice] of [[a,b,'offer','p2p'],[b,a,'answer','relay']]){
  const marker={type,sdp:'dvn-route/1 '+choice}
  from.send({t:'signal',value:{...marker,unrelated:'must be discarded'}})
  assert.deepEqual((await to.read()).value,marker)
 }
 const offer={type:'offer',sdp:'session description'}
 a.send({t:'signal',value:offer})
 assert.deepEqual((await b.read()).value,offer)
 a.ws.close()
 assert.equal((await b.read()).t,'closed')
})
