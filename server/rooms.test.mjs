import test from 'node:test'
import assert from 'node:assert/strict'
import {createServer} from 'node:http'
import {once,on} from 'node:events'
import {randomBytes} from 'node:crypto'
import {WebSocket} from 'ws'
import {attachRooms} from './rooms.mjs'

test('invite, version rejection, TURN credentials, offer and teardown', {timeout:5000},async t=>{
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
  return {ws,read,send:m=>ws.send(JSON.stringify({version,build:'000000000003',...m}))}
 }
 const a=await connect(),b=await connect()
 a.send({t:'create'})
 const {code}=await a.read()
 assert.match(code,/^[A-HJ-NP-Z2-9]{6}$/)
 b.send({t:'join',code,build:'000000000004'})
 assert.equal((await b.read()).t,'error')
 b.send({t:'join',code})
 for(const side of [a,b]){
  assert.equal((await side.read()).paired,true)
  const peer=await side.read()
  assert.equal(peer.relay,true)
  assert.ok(peer.ice[0].credential)
 }
 const offer={type:'offer',sdp:'session description'}
 a.send({t:'signal',value:offer})
 assert.deepEqual((await b.read()).value,offer)
 a.ws.close()
 assert.equal((await b.read()).t,'closed')
})
