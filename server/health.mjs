// Exercise a real TLS handshake, WebSocket upgrade and room creation. For
// hosts behind 1:1 NAT, connect locally and verify the public certificate.
import {readFileSync} from 'node:fs'
import {checkServerIdentity} from 'node:tls'
import {createHash} from 'node:crypto'
import WebSocket from 'ws'

const [file, local] = process.argv.slice(2)
const line = readFileSync(file, 'utf8').trim()
const [,invite,,cert] = line.split('|')
const {hostname, pathname} = new URL(invite)
const tag = createHash('sha256').update(line).digest('hex').slice(0, 8).toUpperCase()
const ws = new WebSocket('wss://'+local+pathname+'local-socket', 'dvn-local-v1', {
  headers: {Host:hostname, Origin:'null'},
  ca:'-----BEGIN CERTIFICATE-----\n'+cert+'\n-----END CERTIFICATE-----',
  checkServerIdentity: (_,peer)=>checkServerIdentity(hostname,peer),
  handshakeTimeout:4000,
  perMessageDeflate:false
})
const stop=setTimeout(()=>{ws.terminate(); process.exit(1)},6000)
ws.on('error',()=>{clearTimeout(stop);process.exitCode=1})
ws.on('message',payload=>{
  const data=JSON.parse(payload)
  if(data.t==='hello'&&data.version==='dvn-02'){
    ws.send(JSON.stringify({t:'create',version:data.version,build:'000000000000'}))
  }else if(data.t==='room'&&data.seat===0&&data.code?.length===6){
    console.log('服务器编号 '+tag+'   WSS 证书、房间协议和建房均正常')
    clearTimeout(stop)
    ws.close()
  }else{
    clearTimeout(stop)
    process.exitCode=1
    ws.terminate()
  }
})
