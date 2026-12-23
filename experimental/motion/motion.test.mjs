import assert from 'node:assert/strict'
import test from 'node:test'
import {buildAtlas} from './bake.mjs'
function fixture(name='站立') {
 const w=24,h=32,px=new Uint32Array(w*h).fill(0xff252525)
 const row=x=>[0,0,0,x,0,1,0,0,1,1,1,0,0,0,0,0,'normal']
 const actor={id:'demo',type:'TestClip',name:'demo',length:3,marks:[[1,name]],children:[],
              rows:[[row(0)],[row(4)],[row(8)]],images:[{w,h,px}]}
 return {actor,clips:{[name]:{frames:[{n:1},{n:2},{n:3}]}}}
}

test('encode local planes deterministically without changing the source',()=>{
 const entry=fixture(), saved=structuredClone(entry)
 const {bytes,stats}=buildAtlas([entry])
 assert.equal(bytes.toString('ascii',0,4),'PC62')
 assert.equal(bytes.readUInt16BE(4),1)
 let cursor=6
 for(const key of ['type','id']){
    const size=bytes.readUInt16BE(cursor)
    assert.equal(bytes.toString('utf8',cursor+2,cursor+2+size),entry.actor[key])
    cursor+=size+2
 }
 assert.equal(bytes.readUInt16BE(cursor),entry.actor.length)
 assert.equal(bytes.readUInt32BE(cursor+2),bytes.length-cursor-6)
 assert.equal(stats[0].trueExtra,2)
 assert.equal(stats[0].unique,1)
 assert.deepEqual(buildAtlas([entry]).bytes,bytes)
 assert.deepEqual(entry,saved)
})

test('preserve dashes, hit transitions, invulnerable crossing and spawns',()=>{
 const dash=fixture('瞬步')
 const hit=fixture(), safe=fixture(), birth=fixture()
 hit.clips['站立'].frames[1].hits=[1]
 for(const f of safe.clips['站立'].frames)f.safe=f.cross=true
 birth.clips['站立'].objects=[{at:1}]
 for(const entry of [dash,hit,safe,birth,{...fixture(),rejects:[0]}]){
    assert.equal(buildAtlas([entry]).stats[0].unique,0)
 }
})

test('reject duplicate forms, missing action traces and malformed planes',()=>{
 const entry=fixture()
 assert.throws(()=>buildAtlas([entry,entry]),/Duplicate form/)
 assert.throws(()=>buildAtlas([{...entry,clips:{}}]),/traces/)
 entry.actor.images[0].w++
 assert.throws(()=>buildAtlas([entry]),/ARGB/)
})
