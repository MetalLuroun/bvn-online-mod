import {createServer} from 'node:https'
import {readFileSync} from 'node:fs'
import {attachRooms} from './rooms.mjs'

const {DVN_DOMAIN:domain,DVN_PATH:path,DVN_SECRET:secret,CREDENTIALS_DIRECTORY:credentials}=process.env
const key=credentials?credentials+'/key.pem':process.env.TLS_KEY
const cert=credentials?credentials+'/cert.pem':process.env.TLS_CERT
const port=Number(process.env.DVN_TURN_PORT || 3478)
if(!domain || !/^[a-f0-9]{36}$/.test(path || '') || !secret || !key || !cert ||
   !Number.isInteger(port) || port<1 || port>65535) throw Error('Missing or invalid relay configuration')
const tls=()=>({key:readFileSync(key),cert:readFileSync(cert),minVersion:'TLSv1.2'})
const server=createServer(tls(),(_,res)=>{res.writeHead(404);res.end()})
server.maxConnections=320
server.requestTimeout=12000
server.headersTimeout=10000
attachRooms(server,{domain,prefix:'/'+path+'/',secret,port})
process.on('SIGHUP',()=>server.setSecureContext(tls()))
server.listen(Number(process.env.PORT || 443),process.env.DVN_BIND || '0.0.0.0')
